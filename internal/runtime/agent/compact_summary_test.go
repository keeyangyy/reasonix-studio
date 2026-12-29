package agent

import (
	"context"
	"errors"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"reasonix/internal/base/testenv"
	"reasonix/internal/contract/event"
	"reasonix/internal/contract/provider"
	"reasonix/internal/contract/tool"
	"reasonix/internal/state/sessionstore"
)

type summaryScriptProvider struct {
	calls      int
	text       string
	usage      *provider.Usage
	doneFinish string
	err        error
}

func (p *summaryScriptProvider) Name() string { return "summary-script" }

func (p *summaryScriptProvider) Stream(_ context.Context, _ provider.Request) (<-chan provider.Chunk, error) {
	p.calls++
	if p.err != nil {
		return nil, p.err
	}
	ch := make(chan provider.Chunk, 5)
	if p.text != "" {
		ch <- provider.Chunk{Type: provider.ChunkText, Text: p.text}
	}
	if p.usage != nil {
		ch <- provider.Chunk{Type: provider.ChunkUsage, Usage: p.usage}
	}
	ch <- provider.Chunk{Type: provider.ChunkDone, FinishReason: p.doneFinish}
	close(ch)
	return ch, nil
}

type sharedWindowStub struct{ fakeProvider }

func (p *sharedWindowStub) SharesContextWindow() bool { return true }

// A summary that errors, is truncated, is empty or is overlong is not retried
// as one more replay: a size failure may split into fragments, and when that
// fails too the fold still commits from the verbatim archive, preceded by the
// notice.
func TestASummaryFailureFallsBackToTheArchivePointerOnly(t *testing.T) {
	cases := []struct {
		name string
		prov *summaryScriptProvider
	}{
		{"stream error", &summaryScriptProvider{err: errors.New("summary endpoint down")}},
		{"truncated output", &summaryScriptProvider{text: "## Standing facts & constraints", usage: &provider.Usage{FinishReason: "length"}}},
		{"truncated finish reason without usage", &summaryScriptProvider{text: "## Standing facts & constraints", doneFinish: "length"}},
		{"empty output", &summaryScriptProvider{}},
		{"overlong output", &summaryScriptProvider{text: "## Standing facts & constraints\n" + strings.Repeat("x", 200000)}},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			dir := testenv.TempDir(t)
			a := New(tc.prov, tool.NewRegistry(), foldableSessionOverForce(10), Options{
				ContextWindow: 20000, CompactRatio: 0.8,
				SessionPath: filepath.Join(dir, "session.jsonl"), WorkspaceID: "ws", ModelRef: "p/m",
				ArchiveDir: testenv.TempDir(t),
			}, event.Discard)

			verdict, err := a.CompactNow(context.Background(), CompactRequest{})
			if err != nil {
				t.Fatalf("CompactNow: %v", err)
			}
			if !verdict.Compacted() {
				t.Fatalf("verdict = %+v, want a fold", verdict)
			}
			if tc.prov.calls != 1 {
				t.Fatalf("summary requests = %d, want exactly one attempt", tc.prov.calls)
			}
			digest := latestDigest(visibleContext(a))
			if !strings.Contains(digest, noSummaryNotice) {
				t.Fatalf("the fallback digest has no no-summary notice:\n%s", digest)
			}
			if !strings.Contains(digest, "archived, not summarized") || !strings.Contains(digest, "read_file") {
				t.Fatalf("the fallback digest dropped the archive pointer:\n%s", digest)
			}
			if ptr, note := strings.Index(digest, "earlier original message(s) were moved out"), strings.Index(digest, noSummaryNotice); ptr < 0 || note < 0 || ptr > note {
				t.Fatalf("the archive pointer must come before the no-summary notice:\n%s", digest)
			}
			if strings.Contains(digest, strings.Repeat("x", 500)) {
				t.Fatal("a failed summary's output reached the context")
			}
			if tc.prov.usage == nil {
				if got := a.ContextReport().LastMode; got != CompactionModeArchived {
					t.Fatalf("LastMode = %q, want archived", got)
				}
			}
			files, _ := filepath.Glob(filepath.Join(dir, "session.outputs", "fold-*.md"))
			if len(files) != 1 {
				t.Fatalf("archive files = %v, want exactly one", files)
			}
			body, err := os.ReadFile(files[0])
			if err != nil || !strings.Contains(string(body), "word word") {
				t.Fatalf("archive does not hold the folded work verbatim (%v)", err)
			}
		})
	}
}

// A fold whose prompt cannot fit the window even after fragmenting sends no
// summary request at all and keeps the archive pointer.
func TestAnOverLimitSummaryRequestFallsBackToTheArchivePointerOnly(t *testing.T) {
	prov := &summaryScriptProvider{text: "## Standing facts & constraints\n- summary"}
	dir := testenv.TempDir(t)
	a := New(prov, tool.NewRegistry(), foldableSessionOverForce(10), Options{
		ContextWindow: 300, CompactRatio: 0.8,
		SessionPath: filepath.Join(dir, "session.jsonl"), WorkspaceID: "ws", ModelRef: "p/m",
		ArchiveDir: testenv.TempDir(t),
	}, event.Discard)

	verdict, err := a.CompactNow(context.Background(), CompactRequest{})
	if err != nil {
		t.Fatalf("CompactNow: %v", err)
	}
	if !verdict.Compacted() {
		t.Fatalf("verdict = %+v, want a fold", verdict)
	}
	if prov.calls != 0 {
		t.Fatalf("summary request was sent even though its input exceeded the window (%d calls)", prov.calls)
	}
	digest := latestDigest(visibleContext(a))
	if !strings.Contains(digest, noSummaryNotice) || !strings.Contains(digest, "archived, not summarized") {
		t.Fatalf("the over-limit fallback digest is wrong:\n%s", digest)
	}
	files, _ := filepath.Glob(filepath.Join(dir, "session.outputs", "fold-*.md"))
	if len(files) != 1 {
		t.Fatalf("archive files = %v, want exactly one", files)
	}
}

// The digest output budget is 32768 on independent completion windows, and at
// most a quarter of a shared/unknown window, floored at 512.
func TestSummaryOutputBudgetScalesWithSharedWindow(t *testing.T) {
	cases := []struct {
		name   string
		prov   provider.Provider
		window int
		want   int
	}{
		{"independent completion window keeps the full cap", &fakeProvider{}, 1000, 32768},
		{"shared large window takes its quarter", &sharedWindowStub{}, 100000, 25000},
		{"shared small window gets a quarter", &sharedWindowStub{}, 8000, 2000},
		{"shared tiny window floors at 512", &sharedWindowStub{}, 1000, 512},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			a := New(tc.prov, tool.NewRegistry(), sessionstore.NewSession("sys"), Options{ContextWindow: tc.window}, event.Discard)
			if got := a.window().summaryOutputBudget(); got != tc.want {
				t.Fatalf("summaryOutputBudget = %d, want %d", got, tc.want)
			}
		})
	}
}

func TestASummaryCallEmitsCompactionUsage(t *testing.T) {
	prov := &summaryScriptProvider{
		text:  "## Standing facts & constraints\n- summary",
		usage: &provider.Usage{PromptTokens: 100, CompletionTokens: 20, TotalTokens: 120, FinishReason: "stop"},
	}
	dir := testenv.TempDir(t)
	var usageEvents []event.Event
	a := New(prov, tool.NewRegistry(), foldableSessionOverForce(10), Options{
		ContextWindow: 20000, CompactRatio: 0.8,
		SessionPath: filepath.Join(dir, "session.jsonl"), WorkspaceID: "ws", ModelRef: "p/m",
		ArchiveDir: testenv.TempDir(t),
	}, event.FuncSink(func(e event.Event) {
		if e.Kind == event.Usage && e.UsageSource == event.UsageSourceCompaction {
			usageEvents = append(usageEvents, e)
		}
	}))

	if _, err := a.CompactNow(context.Background(), CompactRequest{}); err != nil {
		t.Fatalf("CompactNow: %v", err)
	}
	if len(usageEvents) != 1 {
		t.Fatalf("compaction usage events = %d, want 1", len(usageEvents))
	}
	if got := usageEvents[0]; got.ModelRef != "p/m" || got.Usage == nil || got.Usage.TotalTokens != 120 {
		t.Fatalf("compaction usage event = %+v", got)
	}
	if a.sess.output.lastUsage.Load() != nil {
		t.Fatal("summary usage leaked into the main request's context calibration")
	}
}

func TestSummaryInstructionUsesTheWailsBriefingAndSimplifiedChinese(t *testing.T) {
	instr := summaryInstruction("keep the public API")
	for _, want := range []string{
		"Compact the preceding conversation prefix into a durable resume briefing.",
		"## Standing facts & constraints",
		"## Decisions & rationale",
		"## Pending & next step",
		"Write the summary body in Simplified Chinese.",
		"Additional focus for this compaction (prioritize keeping this):\nkeep the public API",
	} {
		if !strings.Contains(instr, want) {
			t.Errorf("summary instruction missing %q", want)
		}
	}
}
