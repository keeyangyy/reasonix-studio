package agent

import (
	"context"
	"path/filepath"
	"strings"
	"sync"
	"testing"

	"reasonix/internal/base/testenv"
	"reasonix/internal/contract/event"
	"reasonix/internal/contract/provider"
	"reasonix/internal/contract/tool"
	"reasonix/internal/state/sessionstore"
)

// reasoningSummaryProvider scripts a summarizer reply: reasoning-only first
// (thinking models may answer with reasoning_content alone), or a per-call
// plan that can fail one call with a size failure and succeed afterwards.
type reasoningSummaryProvider struct {
	mu        sync.Mutex
	calls     int
	reasoning string
	text      string
	finish    string
	onCall    func(call int) (text, reasoning, finish string)
}

func (p *reasoningSummaryProvider) Name() string { return "reasoning-summary" }

func (p *reasoningSummaryProvider) Stream(_ context.Context, _ provider.Request) (<-chan provider.Chunk, error) {
	p.mu.Lock()
	p.calls++
	call := p.calls
	p.mu.Unlock()
	text, reasoning, finish := p.text, p.reasoning, p.finish
	if p.onCall != nil {
		text, reasoning, finish = p.onCall(call)
	}
	ch := make(chan provider.Chunk, 4)
	if reasoning != "" {
		ch <- provider.Chunk{Type: provider.ChunkReasoning, Text: reasoning}
	}
	if text != "" {
		ch <- provider.Chunk{Type: provider.ChunkText, Text: text}
	}
	ch <- provider.Chunk{Type: provider.ChunkDone, FinishReason: finish}
	close(ch)
	return ch, nil
}

func summaryTestAgent(t *testing.T, prov provider.Provider, sink event.Sink) *Agent {
	t.Helper()
	dir := testenv.TempDir(t)
	return New(prov, tool.NewRegistry(), foldableSessionOverForce(10), Options{
		ContextWindow: 20000, CompactRatio: 0.8,
		SessionPath: filepath.Join(dir, "session.jsonl"), WorkspaceID: "ws", ModelRef: "p/m",
		ArchiveDir: testenv.TempDir(t),
	}, sink)
}

// A thinking model that answers with reasoning only still yields a digest
// instead of falling back to the archive pointer.
func TestSummaryReasoningOnlyReplyIsSurfaced(t *testing.T) {
	prov := &reasoningSummaryProvider{reasoning: "## Goal\n- recovered from thinking"}
	a := summaryTestAgent(t, prov, event.Discard)
	if _, err := a.CompactNow(context.Background(), CompactRequest{}); err != nil {
		t.Fatalf("CompactNow: %v", err)
	}
	digest := latestDigest(visibleContext(a))
	if strings.Contains(digest, noSummaryNotice) {
		t.Fatalf("a reasoning-only reply was dropped:\n%s", digest)
	}
	if !strings.Contains(digest, "recovered from thinking") {
		t.Fatalf("reasoning-only reply missing from the digest:\n%s", digest)
	}
}

func TestSummaryReasoningOnlyReplyIsClamped(t *testing.T) {
	prov := &reasoningSummaryProvider{reasoning: strings.Repeat("x", summaryReasoningMaxBytes+4096)}
	dir := testenv.TempDir(t)
	a := New(prov, tool.NewRegistry(), foldableSessionOverForce(25), Options{
		ContextWindow: 40000, CompactRatio: 0.8,
		SessionPath: filepath.Join(dir, "session.jsonl"), WorkspaceID: "ws", ModelRef: "p/m",
		ArchiveDir: testenv.TempDir(t),
	}, event.Discard)
	if _, err := a.CompactNow(context.Background(), CompactRequest{}); err != nil {
		t.Fatalf("CompactNow: %v", err)
	}
	digest := latestDigest(visibleContext(a))
	if strings.Contains(digest, strings.Repeat("x", summaryReasoningMaxBytes+1)) {
		t.Fatal("a reasoning-only digest was not clamped to summaryReasoningMaxBytes")
	}
}

// The digest streams to the compaction card as CompactionProgress events
// between CompactionStarted and CompactionDone.
func TestSummaryProgressIsStreamed(t *testing.T) {
	var mu sync.Mutex
	var progress []string
	sink := event.FuncSink(func(e event.Event) {
		if e.Kind == event.CompactionProgress {
			mu.Lock()
			progress = append(progress, e.Text)
			mu.Unlock()
		}
	})
	prov := &reasoningSummaryProvider{text: "## Goal\n- streamed digest"}
	a := summaryTestAgent(t, prov, sink)
	if _, err := a.CompactNow(context.Background(), CompactRequest{}); err != nil {
		t.Fatalf("CompactNow: %v", err)
	}
	mu.Lock()
	got := strings.Join(progress, "")
	mu.Unlock()
	if !strings.Contains(got, "streamed digest") {
		t.Fatalf("CompactionProgress text = %q, want the streamed digest", got)
	}
}

// A single summary reply truncated at the output limit splits the fold into
// fragments; the fragment briefings are merged into the final digest.
func TestSummaryChunkedFallbackRecoversFromTruncation(t *testing.T) {
	prov := &reasoningSummaryProvider{onCall: func(call int) (string, string, string) {
		if call == 1 {
			return "## Standing facts", "", "length"
		}
		return "## Goal\n- chunk digest", "", "stop"
	}}
	a := summaryTestAgent(t, prov, event.Discard)
	if _, err := a.CompactNow(context.Background(), CompactRequest{}); err != nil {
		t.Fatalf("CompactNow: %v", err)
	}
	digest := latestDigest(visibleContext(a))
	if strings.Contains(digest, noSummaryNotice) {
		t.Fatalf("chunked fallback did not recover the digest:\n%s", digest)
	}
	if !strings.Contains(digest, "chunk digest") {
		t.Fatalf("merged chunk digest missing:\n%s", digest)
	}
	if prov.calls < 3 {
		t.Fatalf("summary calls = %d, want the failed attempt plus fragments and merge", prov.calls)
	}
}

// A completion total that includes reasoning tokens must not make a short
// digest look overlong; the body is what the budget bounds.
func TestSummaryOutputExceedsJudgesTheDigestBody(t *testing.T) {
	a := New(&fakeProvider{}, tool.NewRegistry(), sessionstore.NewSession("sys"), Options{ContextWindow: 20000}, event.Discard)
	w := a.window()
	if summaryOutputExceeds(w, "short digest", &provider.Usage{CompletionTokens: 100000}, 1024) {
		t.Fatal("reasoning-heavy completion must not flag a short digest as overlong")
	}
	if !summaryOutputExceeds(w, strings.Repeat("x", 20000), nil, 1024) {
		t.Fatal("a digest above the budget must be flagged")
	}
}

// The finished fold is recorded beside the session so a reopened transcript
// can rebuild its compression card.
func TestCompactionRecordsLatestCompactionSidecar(t *testing.T) {
	dir := testenv.TempDir(t)
	sessionPath := filepath.Join(dir, "session.jsonl")
	prov := &reasoningSummaryProvider{text: "## Goal\n- recorded digest"}
	a := New(prov, tool.NewRegistry(), foldableSessionOverForce(10), Options{
		ContextWindow: 20000, CompactRatio: 0.8,
		SessionPath: sessionPath, WorkspaceID: "ws", ModelRef: "p/m",
		ArchiveDir: testenv.TempDir(t),
	}, event.Discard)
	if _, err := a.CompactNow(context.Background(), CompactRequest{}); err != nil {
		t.Fatalf("CompactNow: %v", err)
	}
	rec, err := sessionstore.ReadLatestCompaction(sessionPath)
	if err != nil {
		t.Fatalf("ReadLatestCompaction: %v", err)
	}
	if rec == nil {
		t.Fatal("latest compaction record was not written")
	}
	if !strings.Contains(rec.Summary, "recorded digest") {
		t.Fatalf("latest compaction summary = %q", rec.Summary)
	}
	if rec.Messages == 0 || rec.AnchorMsgIndex < 0 {
		t.Fatalf("latest compaction record = %+v, want messages and a non-negative anchor", rec)
	}
	if rec.CoveredCount <= 0 || rec.CoveredPrefixHash == "" {
		t.Fatalf("latest compaction record = %+v, want the covered prefix identity", rec)
	}
}

type cappedOutputProvider struct {
	fakeProvider
	budget int
}

func (p *cappedOutputProvider) OutputBudget() int { return p.budget }

// When Options.MaxOutputTokens is zero the provider's configured output budget
// still caps the digest, as it caps the provider's own replies.
func TestSummaryOutputBudgetHonorsProviderOutputBudget(t *testing.T) {
	a := New(&cappedOutputProvider{budget: 8192}, tool.NewRegistry(), sessionstore.NewSession("sys"), Options{ContextWindow: 100000}, event.Discard)
	if got := a.window().summaryOutputBudget(); got != 8192 {
		t.Fatalf("summaryOutputBudget = %d, want the provider output budget 8192", got)
	}
}

// The receipt records every billed summarizer call of a recovery, not one.
func TestCompactionUsageKeepsBilledCalls(t *testing.T) {
	got := compactionUsageOf(foldSummary{Calls: 4, Usage: &provider.Usage{PromptTokens: 10, CompletionTokens: 5, TotalTokens: 15}})
	if got.Calls != 4 || got.RequestAttempts != 1 {
		t.Fatalf("usage = %+v, want 4 billed calls and 1 request attempt", got)
	}
}

// A zero RequestCount means one request, so two merged records count as two.
func TestMergeSummaryUsageCountsZeroAsOne(t *testing.T) {
	merged := mergeSummaryUsage(&provider.Usage{TotalTokens: 1}, &provider.Usage{TotalTokens: 2, RequestCount: 3})
	if merged.TotalTokens != 3 || merged.RequestCount != 4 {
		t.Fatalf("merged usage = %+v, want total 3 and 4 request attempts", merged)
	}
}
