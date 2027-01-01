package sessionstore

import (
	"encoding/json"
	"errors"
	"os"
	"path/filepath"
	"testing"
	"time"

	"reasonix/internal/base/testenv"
)

func readContextDropFile(t *testing.T, sessionPath string) *ContextDropRecord {
	t.Helper()
	b, err := os.ReadFile(ContextDropPath(sessionPath))
	if errors.Is(err, os.ErrNotExist) {
		return nil
	}
	if err != nil {
		t.Fatalf("read context drop: %v", err)
	}
	var rec ContextDropRecord
	if err := json.Unmarshal(b, &rec); err != nil {
		t.Fatalf("decode context drop: %v", err)
	}
	return &rec
}

func TestContextDropRoundTripsBesideTheCheckpoints(t *testing.T) {
	dir := testenv.TempDir(t)
	path := filepath.Join(dir, "s.jsonl")
	if got := ContextDropPath(""); got != "" {
		t.Fatalf("empty session path -> %q", got)
	}
	if rec := readContextDropFile(t, path); rec != nil {
		t.Fatalf("missing record = %v", rec)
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
	out := readContextDropFile(t, path)
	if out == nil {
		t.Fatal("record missing after write")
	}
	if out.Stage != "load" || out.Reason != "dropped_history" || !out.At.Equal(now) ||
		out.ProjectionVersion != 3 || out.CoveredCount != 10 || out.CoveredPrefixHash != "h10" ||
		out.SummaryHash != "sh" || out.CanonicalCount != 20 ||
		out.LineageStored != "key" || out.LineageCurrent != "key" || !out.LineageOK {
		t.Fatalf("round trip lost fields: %+v", out)
	}
}
