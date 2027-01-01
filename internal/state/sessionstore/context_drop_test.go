package sessionstore

import (
	"path/filepath"
	"testing"
	"time"

	"reasonix/internal/base/testenv"
)

func TestContextDropRoundTripsBesideTheCheckpoints(t *testing.T) {
	dir := testenv.TempDir(t)
	path := filepath.Join(dir, "s.jsonl")
	if got := ContextDropPath(""); got != "" {
		t.Fatalf("empty session path -> %q", got)
	}
	if rec, err := ReadContextDrop(path); err != nil || rec != nil {
		t.Fatalf("missing record = %v, %v", rec, err)
	}
	now := time.Now().UTC().Truncate(time.Second)
	in := ContextDropRecord{
		Stage: "load", Reason: "dropped_history", At: now,
		ProjectionVersion: 3, CoveredCount: 10, CoveredPrefixHash: "h10",
		SummaryHash: "sh", CanonicalCount: 20,
		LineageStored: "key", LineageCurrent: "key", LineageOK: true,
	}
	if err := WriteContextDrop(path, in); err != nil {
		t.Fatalf("WriteContextDrop: %v", err)
	}
	out, err := ReadContextDrop(path)
	if err != nil || out == nil {
		t.Fatalf("ReadContextDrop = %v, %v", out, err)
	}
	if out.Stage != "load" || out.Reason != "dropped_history" || !out.At.Equal(now) ||
		out.ProjectionVersion != 3 || out.CoveredCount != 10 || out.CoveredPrefixHash != "h10" ||
		out.SummaryHash != "sh" || out.CanonicalCount != 20 ||
		out.LineageStored != "key" || out.LineageCurrent != "key" || !out.LineageOK {
		t.Fatalf("round trip lost fields: %+v", out)
	}
}
