package agent

import (
	"context"
	"path/filepath"
	"reflect"
	"strings"
	"testing"

	"reasonix/internal/base/testenv"
	"reasonix/internal/contract/event"
	"reasonix/internal/contract/provider"
	"reasonix/internal/contract/tool"
	"reasonix/internal/state/sessionstore"
)

// summaryRecordingProvider captures every model request the agent sends and
// answers each with a fixed digest. onStream runs while the request is being
// answered, so a test can observe what exists at that moment.
type summaryRecordingProvider struct {
	reply    string
	got      []provider.Request
	onStream func(provider.Request)
	shared   bool
}

func (p *summaryRecordingProvider) Name() string { return "summary-recording" }

func (p *summaryRecordingProvider) SharesContextWindow() bool { return p.shared }

func (p *summaryRecordingProvider) Stream(_ context.Context, req provider.Request) (<-chan provider.Chunk, error) {
	p.got = append(p.got, req)
	if p.onStream != nil {
		p.onStream(req)
	}
	text := p.reply
	if text == "" {
		text = "## Goal\n- digest"
	}
	ch := make(chan provider.Chunk, 2)
	ch <- provider.Chunk{Type: provider.ChunkText, Text: text}
	ch <- provider.Chunk{Type: provider.ChunkDone, FinishReason: "stop"}
	close(ch)
	return ch, nil
}

// summaryPrefixSession is a history whose sampling request carries request-time
// additions: six tool images, three of which the request path detaches as aged.
func summaryPrefixSession() *sessionstore.Session {
	msgs := []provider.Message{
		{Role: provider.RoleSystem, Content: "sys prompt"},
		{Role: provider.RoleUser, Content: "look at the screenshots"},
	}
	for i := range 2 {
		id := "shot-" + string(rune('a'+i))
		msgs = append(msgs,
			provider.Message{
				Role: provider.RoleAssistant, Content: strings.Repeat("word ", 160),
				ToolCalls: []provider.ToolCall{{ID: id, Name: "shot", Arguments: "{}"}},
			},
			provider.Message{
				Role: provider.RoleTool, ToolCallID: id, Name: "shot", Content: "shot",
				Images: []string{"img-1", "img-2", "img-3"},
			},
		)
	}
	msgs = append(msgs, provider.Message{Role: provider.RoleAssistant, Content: "done"})
	return &sessionstore.Session{Messages: msgs}
}

func summaryPrefixAgent(t *testing.T, prov provider.Provider, sess *sessionstore.Session) *Agent {
	t.Helper()
	return New(prov, tool.NewRegistry(), sess, Options{
		ContextWindow: 1_000_000, CompactRatio: 0.85,
		SessionPath: filepath.Join(testenv.TempDir(t), "session.jsonl"),
		WorkspaceID: "ws", ModelRef: "p/m",
		ArchiveDir: testenv.TempDir(t),
	}, event.Discard)
}

// The summary is the model's normal answer to a normal conversation: the
// request is the sampling request (byte-identical messages, tools, format, mode
// and effort) plus the compaction instruction as the trailing user message, so
// the provider's prefix cache still applies.
func TestCompactionSummaryRequestIsTheSamplingRequestPlusInstruction(t *testing.T) {
	prov := &summaryRecordingProvider{}
	a := summaryPrefixAgent(t, prov, summaryPrefixSession())
	a.SetHostContext(fixedHostContext{"<host-context>a run stopped</host-context>"})
	a.SetRequestMode("plan")
	a.sess.effort.set("high")
	ctx := context.Background()

	normal, err := a.buildSamplingRequest(a.withAgentContext(ctx), CompactionTriggerPressure)
	if err != nil {
		t.Fatalf("buildSamplingRequest: %v", err)
	}
	verdict, err := a.CompactNow(ctx, CompactRequest{})
	if err != nil || !verdict.Compacted() {
		t.Fatalf("CompactNow = %+v, %v; want a fold", verdict, err)
	}
	if len(prov.got) != 1 {
		t.Fatalf("summary requests = %d, want exactly one", len(prov.got))
	}
	summary := prov.got[0]
	if len(summary.Messages) != len(normal.req.Messages)+1 {
		t.Fatalf("summary messages = %d, want sampling %d + instruction", len(summary.Messages), len(normal.req.Messages))
	}
	prefix := summary.Messages[:len(normal.req.Messages)]
	if !reflect.DeepEqual(prefix, normal.req.Messages) {
		t.Fatalf("summary prefix differs from the sampling request:\nnormal=%+v\nsummary=%+v", normal.req.Messages, prefix)
	}
	last := summary.Messages[len(summary.Messages)-1]
	if last.Role != provider.RoleUser || !strings.Contains(last.Content, "Compact the preceding conversation prefix") {
		t.Fatalf("summary request does not end with the compaction instruction: %+v", last)
	}
	if !reflect.DeepEqual(summary.Tools, normal.req.Tools) {
		t.Fatalf("summary tools differ from sampling tools:\nsummary=%+v\nnormal=%+v", summary.Tools, normal.req.Tools)
	}
	if summary.Mode != normal.req.Mode || summary.EffortOverride != normal.req.EffortOverride {
		t.Fatalf("summary mode/effort = %q/%q, want %q/%q", summary.Mode, summary.EffortOverride, normal.req.Mode, normal.req.EffortOverride)
	}
	if !reflect.DeepEqual(summary.ResponseFormat, normal.req.ResponseFormat) {
		t.Fatalf("summary response format = %v, want %v", summary.ResponseFormat, normal.req.ResponseFormat)
	}
	if summary.Temperature != nil || normal.req.Temperature != nil {
		if !reflect.DeepEqual(summary.Temperature, normal.req.Temperature) {
			t.Fatalf("summary temperature = %v, want %v", summary.Temperature, normal.req.Temperature)
		}
	}
}

// The instruction is asked of the context that is being compacted, before that
// context is archived: a summary request must never find the messages it has
// to summarise already removed from the conversation.
func TestCompactionSummarizesBeforeWritingTheArchive(t *testing.T) {
	var a *Agent
	prov := &summaryRecordingProvider{}
	prov.onStream = func(provider.Request) {
		if n := archivedFolds(a); n != 0 {
			t.Errorf("archive files = %d while the summary request was in flight, want 0 (summarize before archiving)", n)
		}
	}
	a = summaryPrefixAgent(t, prov, foldableSessionOverForce(10))
	verdict, err := a.CompactNow(context.Background(), CompactRequest{})
	if err != nil || !verdict.Compacted() {
		t.Fatalf("CompactNow = %+v, %v; want a fold", verdict, err)
	}
	if len(prov.got) != 1 {
		t.Fatalf("summary requests = %d, want exactly one", len(prov.got))
	}
	if archivedFolds(a) != 1 {
		t.Fatalf("archive files = %d, want one after the summary finished", archivedFolds(a))
	}
}

// On the second fold the summary is again the sampling request plus the
// instruction: the request is built over the live projection (the previous
// digest plus new messages), not over a rebuilt transcript of the fold.
func TestSecondCompactionSummaryRequestIsTheSamplingRequestPlusInstruction(t *testing.T) {
	prov := &summaryRecordingProvider{}
	sess := foldableSessionOverForce(40)
	a := New(prov, tool.NewRegistry(), sess, Options{
		ContextWindow: 200_000, CompactRatio: 0.8,
		SessionPath: filepath.Join(testenv.TempDir(t), "session.jsonl"),
		WorkspaceID: "ws", ModelRef: "p/m",
		ArchiveDir: testenv.TempDir(t),
	}, event.Discard)
	a.SetHostContext(fixedHostContext{"<host-context>a run stopped</host-context>"})
	ctx := context.Background()
	if verdict, err := a.CompactNow(ctx, CompactRequest{}); err != nil || !verdict.Compacted() {
		t.Fatalf("first CompactNow = %+v, %v; want a fold", verdict, err)
	}
	prov.got = nil
	for range 3 {
		a.sess.conversation.Add(provider.Message{Role: provider.RoleAssistant, Content: strings.Repeat("word ", 120)})
		a.sess.conversation.Add(provider.Message{Role: provider.RoleUser, Content: "continue"})
	}
	normal, err := a.buildSamplingRequest(a.withAgentContext(ctx), CompactionTriggerPressure)
	if err != nil {
		t.Fatalf("buildSamplingRequest: %v", err)
	}
	verdict, err := a.CompactNow(ctx, CompactRequest{})
	if err != nil || !verdict.Compacted() {
		t.Fatalf("second CompactNow = %+v, %v; want a fold", verdict, err)
	}
	if len(prov.got) != 1 {
		t.Fatalf("summary requests = %d, want exactly one", len(prov.got))
	}
	summary := prov.got[0]
	if len(summary.Messages) != len(normal.req.Messages)+1 {
		t.Fatalf("summary messages = %d, want sampling %d + instruction", len(summary.Messages), len(normal.req.Messages))
	}
	if prefix := summary.Messages[:len(normal.req.Messages)]; !reflect.DeepEqual(prefix, normal.req.Messages) {
		t.Fatalf("second summary prefix differs from the sampling request:\nnormal=%+v\nsummary=%+v", normal.req.Messages, prefix)
	}
	carried := false
	for _, m := range summary.Messages[:len(normal.req.Messages)] {
		if isCompactionSummary(m) {
			carried = true
		}
	}
	if !carried {
		t.Fatal("the second summary request does not carry the previous digest in its prefix")
	}
}
