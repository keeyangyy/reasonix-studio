package agent

import (
	"path/filepath"
	"testing"

	"reasonix/internal/base/testenv"
	"reasonix/internal/contract/event"
	"reasonix/internal/contract/provider"
	"reasonix/internal/state/sessionstore"
)

// A saved fold dropped at session bind leaves why beside the checkpoints: the
// in-memory drop state does not outlive the process.
func TestDroppingASavedProjectionOnLoadLeavesItsReasonOnDisk(t *testing.T) {
	dir := testenv.TempDir(t)
	path := filepath.Join(dir, "s.jsonl")
	msgs := []provider.Message{
		{Role: provider.RoleUser, Content: "u1"},
		{Role: provider.RoleAssistant, Content: "a1"},
	}
	sess := &sessionstore.Session{Messages: msgs}
	a := New(nil, nil, sess, Options{SessionPath: path, WorkspaceID: "ws", ModelRef: "m", ContextWindow: 1_000_000}, event.Discard)
	st := sessionstore.CompactionState{
		SchemaVersion:  sessionstore.CompactionStateSchemaCurrent,
		PromptCacheKey: promptCacheKey("ws", sessionstore.BranchID(path), "m"),
		Projection: sessionstore.ContextProjection{
			Messages:          []provider.Message{{Role: provider.RoleUser, Content: "old digest"}},
			CoveredCount:      2,
			CoveredPrefixHash: "stale-hash",
			ProjectionVersion: 3,
			SummaryHash:       "old-summary-hash",
		},
	}
	if err := sessionstore.SaveCompactionState(path, st); err != nil {
		t.Fatal(err)
	}
	a.LoadProjectionSidecar(path)

	if got := a.window().projectionDropped(); got != ProjectionDropHistory {
		t.Fatalf("drop = %q, want %q", got, ProjectionDropHistory)
	}
	rec, err := sessionstore.ReadContextDrop(path)
	if err != nil || rec == nil {
		t.Fatalf("ReadContextDrop = %v, %v", rec, err)
	}
	if rec.Stage != "load" || rec.Reason != string(ProjectionDropHistory) || rec.At.IsZero() ||
		rec.CanonicalCount != 2 || rec.CoveredCount != 2 || rec.ProjectionVersion != 3 ||
		rec.CoveredPrefixHash != "stale-hash" || rec.SummaryHash != "old-summary-hash" || !rec.LineageOK {
		t.Fatalf("drop record = %+v", rec)
	}
}

// A fold written for another lineage that also no longer matches the history
// is dropped for the lineage reason, and the record carries both keys.
func TestDroppingAProjectionForAnotherLineageLeavesItsReasonOnDisk(t *testing.T) {
	dir := testenv.TempDir(t)
	path := filepath.Join(dir, "s.jsonl")
	msgs := []provider.Message{
		{Role: provider.RoleUser, Content: "u1"},
		{Role: provider.RoleAssistant, Content: "a1"},
	}
	sess := &sessionstore.Session{Messages: msgs}
	a := New(nil, nil, sess, Options{SessionPath: path, WorkspaceID: "ws", ModelRef: "m", ContextWindow: 1_000_000}, event.Discard)
	st := sessionstore.CompactionState{
		SchemaVersion:  sessionstore.CompactionStateSchemaCurrent,
		PromptCacheKey: "other-lineage",
		Projection: sessionstore.ContextProjection{
			Messages:          []provider.Message{{Role: provider.RoleUser, Content: "old digest"}},
			CoveredCount:      2,
			CoveredPrefixHash: "stale-hash",
			ProjectionVersion: 4,
		},
	}
	if err := sessionstore.SaveCompactionState(path, st); err != nil {
		t.Fatal(err)
	}
	a.LoadProjectionSidecar(path)

	if got := a.window().projectionDropped(); got != ProjectionDropLineage {
		t.Fatalf("drop = %q, want %q", got, ProjectionDropLineage)
	}
	rec, err := sessionstore.ReadContextDrop(path)
	if err != nil || rec == nil {
		t.Fatalf("ReadContextDrop = %v, %v", rec, err)
	}
	if rec.Stage != "load" || rec.Reason != string(ProjectionDropLineage) ||
		rec.LineageStored != "other-lineage" || rec.LineageOK ||
		rec.LineageCurrent != promptCacheKey("ws", sessionstore.BranchID(path), "m") ||
		rec.ProjectionVersion != 4 || rec.CoveredPrefixHash != "stale-hash" {
		t.Fatalf("drop record = %+v", rec)
	}
}

// A fold that stops matching while the session runs leaves the same record,
// marked as noticed mid-run.
func TestWideningTheViewMidRunLeavesTheDropReasonOnDisk(t *testing.T) {
	dir := testenv.TempDir(t)
	path := filepath.Join(dir, "s.jsonl")
	msgs := []provider.Message{
		{Role: provider.RoleUser, Content: "task"},
		{Role: provider.RoleAssistant, Content: "answer"},
	}
	sess := &sessionstore.Session{Messages: msgs}
	a := New(nil, nil, sess, Options{SessionPath: path, WorkspaceID: "ws", ModelRef: "m", ContextWindow: 1_000_000}, event.Discard)
	key := promptCacheKey("ws", sessionstore.BranchID(path), "m")
	a.sess.win.compactionMu.Lock()
	a.sess.win.compactionState = sessionstore.CompactionState{
		SchemaVersion:  sessionstore.CompactionStateSchemaCurrent,
		PromptCacheKey: key,
		Projection: sessionstore.ContextProjection{
			Messages:          []provider.Message{{Role: provider.RoleSystem, Content: "digest"}},
			CoveredCount:      2,
			CoveredPrefixHash: "stale",
			ProjectionVersion: 4,
		},
	}
	a.sess.win.compactionMu.Unlock()

	a.window().visibleByFullScan()

	rec, err := sessionstore.ReadContextDrop(path)
	if err != nil || rec == nil {
		t.Fatalf("ReadContextDrop = %v, %v", rec, err)
	}
	if rec.Stage != "runtime" || rec.Reason != string(ProjectionDropHistory) || rec.At.IsZero() ||
		rec.CanonicalCount != 2 || rec.ProjectionVersion != 4 || rec.CoveredCount != 2 ||
		rec.CoveredPrefixHash != "stale" || !rec.LineageOK {
		t.Fatalf("drop record = %+v", rec)
	}
}
