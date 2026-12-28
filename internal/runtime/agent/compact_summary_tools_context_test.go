package agent

import (
	"context"
	"encoding/json"
	"path/filepath"
	"reflect"
	"testing"

	"reasonix/internal/base/testenv"
	"reasonix/internal/contract/event"
	"reasonix/internal/contract/planmode"
	"reasonix/internal/contract/tool"
	"reasonix/internal/tools/jobs"
)

// jobsContextProbe stands in for a built-in ContextualTool (bash_output /
// kill_shell / wait): it is provider-visible only where the request context
// carries a background job manager.
type jobsContextProbe struct{}

func (jobsContextProbe) Name() string            { return "jobs_probe" }
func (jobsContextProbe) Description() string     { return "probe requiring a background job manager" }
func (jobsContextProbe) Schema() json.RawMessage { return json.RawMessage(`{"type":"object"}`) }
func (jobsContextProbe) ReadOnly() bool          { return true }
func (jobsContextProbe) Execute(context.Context, json.RawMessage) (string, error) {
	return "", nil
}
func (jobsContextProbe) ProviderVisible(ctx context.Context) bool {
	_, ok := jobs.FromContext(ctx)
	return ok
}
func (jobsContextProbe) Unavailable(context.Context) tool.Refusal {
	return tool.Refusal{Code: "jobs.unavailable", Message: "no background job manager in this context"}
}

// Manual compaction (CompactNow) arrives with a plain caller context, while the
// sampling request is built over the run loop's agent context (jobs manager,
// memory queue, plan mode). The summary request must see the same contextual
// tools as that sampling request, or the provider prefix cache misses at the
// tools tail and every message after it.
func TestCompactionSummaryToolsMatchSamplingToolsContextual(t *testing.T) {
	for _, withJobs := range []bool{true, false} {
		name := "withoutJobs"
		if withJobs {
			name = "withJobs"
		}
		t.Run(name, func(t *testing.T) {
			prov := &summaryRecordingProvider{}
			reg := tool.NewRegistry()
			reg.Add(jobsContextProbe{})
			opts := Options{
				ContextWindow: 1_000_000, CompactRatio: 0.85,
				SessionPath: filepath.Join(testenv.TempDir(t), "session.jsonl"),
				WorkspaceID: "ws", ModelRef: "p/m",
				ArchiveDir: testenv.TempDir(t),
			}
			if withJobs {
				opts.Jobs = jobs.NewManager(event.Discard)
			}
			a := New(prov, reg, summaryPrefixSession(), opts, event.Discard)

			normal, err := a.buildSamplingRequest(a.withAgentContext(context.Background()), CompactionTriggerPressure)
			if err != nil {
				t.Fatalf("buildSamplingRequest: %v", err)
			}
			verdict, err := a.CompactNow(context.Background(), CompactRequest{})
			if err != nil || !verdict.Compacted() {
				t.Fatalf("CompactNow = %+v, %v; want a fold", verdict, err)
			}
			if len(prov.got) != 1 {
				t.Fatalf("summary requests = %d, want exactly one", len(prov.got))
			}
			summary := prov.got[0]
			if !reflect.DeepEqual(summary.Tools, normal.req.Tools) {
				t.Fatalf("summary tools differ from sampling tools:\nsummary=%+v\nnormal=%+v", summary.Tools, normal.req.Tools)
			}
			found := false
			for _, schema := range summary.Tools {
				if schema.Name == "jobs_probe" {
					found = true
				}
			}
			if found != withJobs {
				t.Fatalf("jobs_probe present = %v, want %v (tools=%+v)", found, withJobs, summary.Tools)
			}
		})
	}
}

func TestWithAgentContextIsIdempotentForToolSchemas(t *testing.T) {
	prov := &summaryRecordingProvider{}
	reg := tool.NewRegistry()
	reg.Add(jobsContextProbe{})
	a := New(prov, reg, summaryPrefixSession(), Options{
		ContextWindow: 1_000_000, CompactRatio: 0.85,
		SessionPath: filepath.Join(testenv.TempDir(t), "session.jsonl"),
		WorkspaceID: "ws", ModelRef: "p/m",
		ArchiveDir: testenv.TempDir(t),
		Jobs:       jobs.NewManager(event.Discard),
	}, event.Discard)
	once := a.withAgentContext(context.Background())
	twice := a.withAgentContext(once)
	if !reflect.DeepEqual(a.svc.tools.ProviderSchemas(once), a.svc.tools.ProviderSchemas(twice)) {
		t.Fatal("wrapping the agent context twice changed the provider tool schemas")
	}
}

// A sampling turn captures its plan-mode value at runToolLoop entry. Wrapping
// the context again for a summary request must keep that snapshot rather than
// reading a live phase that may have changed mid-turn.
func TestWithAgentContextPreservesStampedPlanMode(t *testing.T) {
	a := summaryPrefixAgent(t, &summaryRecordingProvider{}, summaryPrefixSession())
	stamped := planmode.WithActive(context.Background(), true)
	if !planmode.Active(a.withAgentContext(stamped)) {
		t.Fatal("withAgentContext overwrote the stamped plan-mode value")
	}
	fresh := planmode.WithActive(context.Background(), false)
	if planmode.Active(a.withAgentContext(fresh)) {
		t.Fatal("withAgentContext overwrote an explicit false plan-mode stamp")
	}
}
