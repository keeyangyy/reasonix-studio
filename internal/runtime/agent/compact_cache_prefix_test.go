package agent

import (
	"context"
	"fmt"
	"reflect"
	"strings"
	"testing"

	"reasonix/internal/base/testenv"
	"reasonix/internal/contract/event"
	"reasonix/internal/contract/provider"
	"reasonix/internal/contract/tool"
	"reasonix/internal/state/sessionstore"
)

// The summary request must carry the same request surface as the sampling
// request: same messages prefix (byte-for-byte, session-context snapshot
// included), same tools, format, mode and effort, with Summary set so the
// provider keeps the prefix cache reusable. The instruction is the only
// trailing difference.
func TestSummaryRequestPrefixMatchesSamplingRequest(t *testing.T) {
	for _, strict := range []bool{false, true} {
		t.Run(fmt.Sprintf("strictAlternatingRoles=%v", strict), func(t *testing.T) {
			sess := &sessionstore.Session{Messages: []provider.Message{
				{Role: provider.RoleSystem, Content: "sys prompt"},
				{Role: provider.RoleUser, Content: "<session-context>\nworkspace: D:/project\n</session-context>"},
				{Role: provider.RoleUser, Content: "please fix the bug"},
				{Role: provider.RoleAssistant, Content: "I will look"},
				{Role: provider.RoleUser, Content: "continue"},
				{Role: provider.RoleAssistant, Content: "done"},
			}}
			a := New(&fakeProvider{}, tool.NewRegistry(), sess, Options{
				ContextWindow:          100000,
				CompactRatio:           0.9,
				ArchiveDir:             testenv.TempDir(t),
				StrictAlternatingRoles: strict,
			}, event.Discard)
			a.SetRequestMode("plan")
			a.sess.effort.set("high")
			ctx := context.Background()
			normal, err := a.buildSamplingRequest(a.withAgentContext(ctx), CompactionTriggerPressure)
			if err != nil {
				t.Fatalf("buildSamplingRequest: %v", err)
			}
			fold := a.window().modelVisibleMessages()
			summary, err := a.window().summaryRequest(ctx, fold, "keep the public API")
			if err != nil {
				t.Fatalf("summaryRequest: %v", err)
			}
			if len(summary.Messages) < 2 {
				t.Fatalf("summary request messages = %d, want a prefix plus the instruction", len(summary.Messages))
			}
			prefix := summary.Messages[:len(summary.Messages)-1]
			if len(normal.req.Messages) < len(prefix) {
				t.Fatalf("sampling messages (%d) shorter than summary prefix (%d)", len(normal.req.Messages), len(prefix))
			}
			if !reflect.DeepEqual(normal.req.Messages[:len(prefix)], prefix) {
				t.Fatalf("summary prefix differs from the sampling request prefix:\nnormal=%v\nsummary=%v",
					normal.req.Messages[:len(prefix)], prefix)
			}
			var joined strings.Builder
			for _, m := range prefix {
				joined.WriteString(m.Content)
			}
			if !strings.Contains(joined.String(), "<session-context>") {
				t.Fatal("the session-context snapshot is missing from the summary prefix")
			}
			if !strings.Contains(summary.Messages[len(summary.Messages)-1].Content, "Compact the preceding conversation prefix") {
				t.Fatal("the summary instruction is not the final message")
			}
			if !reflect.DeepEqual(summary.Tools, normal.req.Tools) {
				t.Fatalf("summary tools differ from the sampling tools:\nsummary=%v\nnormal=%v", summary.Tools, normal.req.Tools)
			}
			if summary.Mode != normal.req.Mode || summary.EffortOverride != normal.req.EffortOverride {
				t.Fatalf("summary mode/effort = %q/%q, want %q/%q", summary.Mode, summary.EffortOverride, normal.req.Mode, normal.req.EffortOverride)
			}
			if summary.Mode != "plan" || summary.EffortOverride != "high" {
				t.Fatalf("summary request lost the session mode/effort: %q/%q", summary.Mode, summary.EffortOverride)
			}
			if !reflect.DeepEqual(summary.ResponseFormat, normal.req.ResponseFormat) {
				t.Fatalf("summary response format = %v, want %v", summary.ResponseFormat, normal.req.ResponseFormat)
			}
			if !summary.Summary {
				t.Fatal("summary request lost the host Summary marker")
			}
		})
	}
}
