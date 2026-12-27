package agent

import (
	"context"
	"encoding/json"
	"strings"
	"testing"

	"reasonix/internal/contract/event"
	"reasonix/internal/contract/provider"
	"reasonix/internal/contract/tool"
	"reasonix/internal/ext/extension"
	"reasonix/internal/ext/extension/dispatch"
	"reasonix/internal/ext/extension/protocol"
	"reasonix/internal/state/sessionstore"
)

// A compression started from inside an active turn sees the running tool call
// without its result. The summary view stops at the last closed boundary, so
// the provider's tool-pairing repair never reports that live call as
// interrupted.
func TestSummaryViewOmitsAnUnfinishedToolTransaction(t *testing.T) {
	a := New(&fakeProvider{}, tool.NewRegistry(), sessionstore.NewSession("sys"), Options{ContextWindow: 100_000}, event.Discard)
	pending := []provider.Message{
		{Role: provider.RoleSystem, Content: "sys"},
		{Role: provider.RoleUser, Content: "go"},
		{Role: provider.RoleAssistant, Content: "running", ToolCalls: []provider.ToolCall{{ID: "call-1", Name: "compress", Arguments: "{}"}}},
	}
	view := a.window().summaryVisible(pending)
	if len(view) != 2 || view[1].Role != provider.RoleUser || view[1].Content != "go" {
		t.Fatalf("summary view kept an unfinished tool call: %+v", view)
	}
	req, err := a.window().summaryRequest(context.Background(), view, "")
	if err != nil {
		t.Fatalf("summaryRequest: %v", err)
	}
	for _, m := range req.Messages {
		if len(m.ToolCalls) > 0 {
			t.Fatalf("summary request carries the pending tool call: %+v", m)
		}
	}
	completed := append(append([]provider.Message(nil), pending...), provider.Message{
		Role: provider.RoleTool, ToolCallID: "call-1", Name: "compress", Content: "done",
	})
	if got := a.window().summaryVisible(completed); len(got) != len(completed) {
		t.Fatalf("a finished tool transaction was dropped: %d of %d messages kept", len(got), len(completed))
	}
}

// The shared-window fit guard judges the output budget actually left after
// clipping, not the nominal summary budget that clipping lowers.
func TestSummaryInputFitUsesClippedOutputBudget(t *testing.T) {
	prov := &summaryRecordingProvider{shared: true}
	sess := sessionstore.NewSession("sys")
	sess.Add(provider.Message{Role: provider.RoleUser, Content: strings.Repeat("word ", 80_000)})
	a := New(prov, tool.NewRegistry(), sess, Options{ContextWindow: 128_000}, event.Discard)
	summary, _, _, err := a.window().summarizeFold(context.Background(), a.window().modelVisibleMessages(), "")
	if err != nil {
		t.Fatalf("summarizeFold rejected a summary whose output clips into the shared window: %v", err)
	}
	if !strings.Contains(summary, "digest") {
		t.Fatalf("summary = %q", summary)
	}
	if len(prov.got) != 1 {
		t.Fatalf("summary requests = %d, want exactly one", len(prov.got))
	}
	budget := a.window().summaryOutputBudget()
	if got := prov.got[0].MaxTokens; got <= 0 || got >= budget {
		t.Fatalf("summary MaxTokens = %d, want the clipped budget below %d", got, budget)
	}
}

// A compaction.prepare hook that replaces the fold's messages drives the
// summary request too: the archive and the summarizer see the same input.
func TestCompactionHookReplacementReachesTheSummaryRequest(t *testing.T) {
	client := &fakeDispatchClient{interceptFn: func(ev protocol.InterceptEvent, payload json.RawMessage) (protocol.InterceptResult, error) {
		if ev != protocol.EventCompactionPrepare {
			return protocol.InterceptResult{Decision: protocol.DecisionContinue}, nil
		}
		var in dispatch.CompactionPreparePayload
		if err := json.Unmarshal(payload, &in); err != nil {
			return protocol.InterceptResult{}, err
		}
		in.Messages = []protocol.ProviderMessage{{Role: protocol.ProviderRoleUser, Content: "HOOK_REPLACED_FACT"}}
		return replaceWith(t, in), nil
	}}
	d := newExtDispatcher(client, false, nil, extension.PointCompactionPrepare)
	mp, a := newCompactionAgent(t, d)
	if _, err := a.CompactNow(context.Background(), CompactRequest{}); err != nil {
		t.Fatalf("CompactNow: %v", err)
	}
	if len(mp.requests) != 1 {
		t.Fatalf("summary requests = %d, want exactly one", len(mp.requests))
	}
	found := false
	for _, m := range mp.requests[0].Messages {
		if strings.Contains(m.Content, "HOOK_REPLACED_FACT") {
			found = true
		}
	}
	if !found {
		t.Fatalf("summary request omitted the hook-replaced messages: %+v", mp.requests[0].Messages)
	}
}
