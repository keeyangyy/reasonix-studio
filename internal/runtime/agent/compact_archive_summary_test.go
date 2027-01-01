package agent

import (
	"context"
	"path/filepath"
	"testing"

	"reasonix/internal/base/testenv"
	"reasonix/internal/contract/event"
	"reasonix/internal/contract/provider"
	"reasonix/internal/state/sessionstore"
)

// The first fold has no projection in service, so its companion record only
// names the archive it belongs to.
func TestAFirstFoldArchiveRecordsNoServingProjection(t *testing.T) {
	sess := foldableSessionOverForce(60)
	a, _, dir := archiveAgent(t, sess, event.Discard)
	if _, err := a.CompactNow(context.Background(), CompactRequest{}); err != nil {
		t.Fatalf("CompactNow: %v", err)
	}
	mds, err := filepath.Glob(filepath.Join(dir, "session.outputs", "fold-*.md"))
	if err != nil || len(mds) != 1 {
		t.Fatalf("archives = %v (%v), want one", mds, err)
	}
	rec, err := sessionstore.ReadFoldSummary(mds[0])
	if err != nil || rec == nil {
		t.Fatalf("ReadFoldSummary = %v, %v", rec, err)
	}
	if rec.MD != filepath.Base(mds[0]) || rec.Trigger != CompactionTriggerManual || rec.CreatedAt.IsZero() {
		t.Fatalf("companion record = %+v", rec)
	}
	if len(rec.Messages) != 0 || rec.CoveredCount != 0 || rec.CoveredPrefixHash != "" {
		t.Fatalf("a first fold had no projection in service; got %+v", rec)
	}
}

// A later fold keeps the projection that was serving when its archive was
// written: the whole body without the system prompt (the reader brings its own).
func TestALaterFoldArchiveKeepsTheServingProjectionWithoutItsSystemPrompt(t *testing.T) {
	archive := filepath.Join(testenv.TempDir(t), "fold-abc123.md")
	state := sessionstore.CompactionState{
		Generation: 5,
		Projection: sessionstore.ContextProjection{
			Messages: []provider.Message{
				{Role: provider.RoleSystem, Content: "frozen prompt"},
				{Role: provider.RoleUser, Content: "<summary>old digest</summary>"},
				{Role: provider.RoleUser, Content: "kept turn"},
				{Role: provider.RoleAssistant, Content: "kept answer"},
			},
			ProjectionVersion: 2,
			CoveredCount:      12,
			CoveredPrefixHash: "hash12",
			SummaryHash:       "sh",
			SummaryInputCount: 12,
		},
	}
	(&contextWindow{}).archiveFoldSummary(archive, CompactionTriggerManual, state, true)

	rec, err := sessionstore.ReadFoldSummary(archive)
	if err != nil || rec == nil {
		t.Fatalf("ReadFoldSummary = %v, %v", rec, err)
	}
	if rec.MD != "fold-abc123.md" || rec.Trigger != CompactionTriggerManual || rec.CreatedAt.IsZero() {
		t.Fatalf("companion record = %+v", rec)
	}
	if rec.CoveredCount != 12 || rec.CoveredPrefixHash != "hash12" || rec.SummaryHash != "sh" ||
		rec.SummaryInputCount != 12 || rec.ProjectionVersion != 2 || rec.Generation != 5 {
		t.Fatalf("companion record lost the serving projection's identity: %+v", rec)
	}
	if len(rec.Messages) != 3 {
		t.Fatalf("recorded body = %d message(s), want the 3 without the system prompt", len(rec.Messages))
	}
	for _, m := range rec.Messages {
		if m.Role == provider.RoleSystem {
			t.Fatalf("the system prompt leaked into the companion record: %+v", rec.Messages)
		}
	}
	if rec.Messages[0].Content != "<summary>old digest</summary>" || rec.Messages[1].Content != "kept turn" || rec.Messages[2].Content != "kept answer" {
		t.Fatalf("recorded body = %+v", rec.Messages)
	}
}
