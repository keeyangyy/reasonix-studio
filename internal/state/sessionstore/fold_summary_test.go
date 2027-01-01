package sessionstore

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"reasonix/internal/base/testenv"
	"reasonix/internal/contract/provider"
	"reasonix/internal/state/store"
)

func TestFoldSummaryLivesBesideItsArchive(t *testing.T) {
	archive := filepath.Join("s", "session.outputs", "fold-abc123.md")
	want := filepath.Join("s", "session.outputs", "fold-abc123.summary.json")
	if got := FoldSummaryPath(archive); got != want {
		t.Fatalf("FoldSummaryPath = %q, want %q", got, want)
	}
	if got := FoldSummaryPath("  "); got != "" {
		t.Fatalf("empty archive path -> %q", got)
	}
}

func TestFoldSummaryRoundTripsBesideTheArchive(t *testing.T) {
	archive := filepath.Join(testenv.TempDir(t), "fold-abc123.md")
	if rec, err := ReadFoldSummary(archive); err != nil || rec != nil {
		t.Fatalf("a missing record = %v, %v", rec, err)
	}
	now := time.Now().UTC().Truncate(time.Second)
	in := FoldSummary{
		MD: "fold-abc123.md", Trigger: "manual", CreatedAt: now,
		Messages: []provider.Message{
			{Role: provider.RoleUser, Content: "<summary>old digest</summary>"},
			{Role: provider.RoleUser, Content: "kept turn"},
		},
		CoveredCount: 12, CoveredPrefixHash: "hash12", SummaryHash: "sh", SummaryInputCount: 12,
		ProjectionVersion: 2, Generation: 3,
	}
	if err := WriteFoldSummary(archive, in); err != nil {
		t.Fatalf("WriteFoldSummary: %v", err)
	}
	out, err := ReadFoldSummary(archive)
	if err != nil || out == nil {
		t.Fatalf("ReadFoldSummary = %v, %v", out, err)
	}
	if len(out.Messages) != 2 || out.Messages[1].Content != "kept turn" ||
		out.CoveredCount != 12 || out.CoveredPrefixHash != "hash12" || out.SummaryHash != "sh" ||
		out.SummaryInputCount != 12 ||
		out.ProjectionVersion != 2 || out.Generation != 3 || out.MD != in.MD ||
		out.Trigger != "manual" || !out.CreatedAt.Equal(now) {
		t.Fatalf("round trip lost fields: %+v", out)
	}
}

func TestRebuildCompactionStateFromFoldArchivesPicksTheNewestMatchingRecord(t *testing.T) {
	dir := testenv.TempDir(t)
	source := filepath.Join(dir, "s.src.jsonl")
	target := filepath.Join(dir, "s.child.jsonl")
	msgs := []provider.Message{
		{Role: provider.RoleSystem, Content: "current system prompt"},
		{Role: provider.RoleUser, Content: "u1"},
		{Role: provider.RoleAssistant, Content: "a1"},
		{Role: provider.RoleUser, Content: "u2"},
		{Role: provider.RoleAssistant, Content: "a2"},
	}
	branch := msgs[:4]
	outputs := store.SessionOutputsDir(source)
	t0 := time.Date(2027, 1, 1, 10, 0, 0, 0, time.UTC)
	write := func(name string, rec FoldSummary) {
		t.Helper()
		if err := WriteFoldSummary(filepath.Join(outputs, name+".md"), rec); err != nil {
			t.Fatalf("WriteFoldSummary %s: %v", name, err)
		}
	}
	write("fold-older", FoldSummary{MD: "fold-older.md", CoveredCount: 2,
		CoveredPrefixHash: CoveredPrefixHash(branch, 2), SummaryInputCount: 2, CreatedAt: t0,
		Messages: []provider.Message{{Role: provider.RoleUser, Content: "older digest"}}})
	write("fold-newer", FoldSummary{MD: "fold-newer.md", CoveredCount: 4,
		CoveredPrefixHash: CoveredPrefixHash(branch, 4), SummaryHash: "sh4", SummaryInputCount: 4,
		ProjectionVersion: 4, Generation: 2, CreatedAt: t0.Add(time.Hour),
		Messages: []provider.Message{{Role: provider.RoleUser, Content: "newer digest"}, {Role: provider.RoleUser, Content: "kept at fork"}}})
	write("fold-beyond", FoldSummary{MD: "fold-beyond.md", CoveredCount: 5,
		CoveredPrefixHash: CoveredPrefixHash(msgs, 5), CreatedAt: t0.Add(9 * time.Hour),
		Messages: []provider.Message{{Role: provider.RoleUser, Content: "beyond the fork"}}})
	write("fold-stale", FoldSummary{MD: "fold-stale.md", CoveredCount: 3,
		CoveredPrefixHash: "stale", CreatedAt: t0.Add(8 * time.Hour),
		Messages: []provider.Message{{Role: provider.RoleUser, Content: "stale digest"}}})
	write("fold-empty", FoldSummary{MD: "fold-empty.md", CoveredCount: 0, CreatedAt: t0.Add(10 * time.Hour)})

	if !RebuildCompactionStateFromFoldArchives(source, target, branch) {
		t.Fatal("no projection was rebuilt")
	}
	st, ok, err := LoadCompactionState(target)
	if err != nil || !ok {
		t.Fatalf("rebuilt sidecar ok=%v err=%v", ok, err)
	}
	proj := st.Projection
	if proj.CoveredCount != 4 || proj.ProjectionVersion != 4 || st.Generation != 2 || proj.SummaryHash != "sh4" || proj.SummaryInputCount != 4 {
		t.Fatalf("rebuilt projection = %+v (generation %d)", proj, st.Generation)
	}
	if proj.CoveredPrefixHash != CoveredPrefixHash(branch, 4) {
		t.Fatalf("rebuilt covered hash = %q, want the branch prefix hash", proj.CoveredPrefixHash)
	}
	want := []provider.Message{
		{Role: provider.RoleSystem, Content: "current system prompt"},
		{Role: provider.RoleUser, Content: "newer digest"},
		{Role: provider.RoleUser, Content: "kept at fork"},
	}
	if len(proj.Messages) != len(want) {
		t.Fatalf("rebuilt body = %d message(s), want %d", len(proj.Messages), len(want))
	}
	for i := range want {
		if proj.Messages[i].Role != want[i].Role || proj.Messages[i].Content != want[i].Content {
			t.Fatalf("rebuilt body[%d] = %+v, want %+v", i, proj.Messages[i], want[i])
		}
	}
}

func TestRebuildCompactionStateMigratesALegacyCoveredHash(t *testing.T) {
	dir := testenv.TempDir(t)
	source := filepath.Join(dir, "s.src.jsonl")
	target := filepath.Join(dir, "s.child.jsonl")
	msgs := []provider.Message{
		{Role: provider.RoleSystem, Content: "sys"},
		{Role: provider.RoleUser, Content: "u1"},
		{Role: provider.RoleAssistant, Content: "a1"},
	}
	branch := msgs[:2]
	legacy := LegacyCoveredPrefixHash(branch, 2)
	if legacy == CoveredPrefixHash(branch, 2) {
		t.Fatal("fixture needs a system prompt so the legacy hash differs")
	}
	if err := WriteFoldSummary(filepath.Join(store.SessionOutputsDir(source), "fold-legacy.md"), FoldSummary{
		MD: "fold-legacy.md", CoveredCount: 2, CoveredPrefixHash: legacy, SummaryInputCount: 2,
		Messages: []provider.Message{{Role: provider.RoleUser, Content: "legacy digest"}},
	}); err != nil {
		t.Fatal(err)
	}
	if !RebuildCompactionStateFromFoldArchives(source, target, branch) {
		t.Fatal("legacy record was not rebuilt")
	}
	st, ok, err := LoadCompactionState(target)
	if err != nil || !ok {
		t.Fatalf("rebuilt sidecar ok=%v err=%v", ok, err)
	}
	if st.Projection.CoveredPrefixHash != CoveredPrefixHash(branch, 2) {
		t.Fatalf("legacy hash was not migrated: %q", st.Projection.CoveredPrefixHash)
	}
}

func TestRebuildCompactionStateLeavesAnExistingSidecarAndFailsQuietly(t *testing.T) {
	dir := testenv.TempDir(t)
	source := filepath.Join(dir, "s.src.jsonl")
	target := filepath.Join(dir, "s.child.jsonl")
	msgs := []provider.Message{
		{Role: provider.RoleUser, Content: "u1"},
		{Role: provider.RoleAssistant, Content: "a1"},
	}
	if RebuildCompactionStateFromFoldArchives(source, target, msgs) {
		t.Fatal("rebuilt without any archive")
	}
	if _, ok, err := LoadCompactionState(target); err != nil || ok {
		t.Fatalf("target sidecar ok=%v err=%v, want none", ok, err)
	}
	existing := CompactionState{Projection: ContextProjection{
		Messages:     []provider.Message{{Role: provider.RoleUser, Content: "kept"}},
		CoveredCount: 1, CoveredPrefixHash: CoveredPrefixHash(msgs, 1),
	}}
	if err := SaveCompactionState(target, existing); err != nil {
		t.Fatal(err)
	}
	if err := WriteFoldSummary(filepath.Join(store.SessionOutputsDir(source), "fold-x.md"), FoldSummary{
		MD: "fold-x.md", CoveredCount: 1, CoveredPrefixHash: CoveredPrefixHash(msgs, 1), SummaryInputCount: 1,
		Messages: []provider.Message{{Role: provider.RoleUser, Content: "archived"}},
	}); err != nil {
		t.Fatal(err)
	}
	if !RebuildCompactionStateFromFoldArchives(source, target, msgs) {
		t.Fatal("existing sidecar should count as present")
	}
	st, _, _ := LoadCompactionState(target)
	if st.Projection.Messages[0].Content != "kept" {
		t.Fatalf("existing sidecar was overwritten: %+v", st.Projection.Messages)
	}
}

// A record whose summary input reached past the fork would hand the branch
// content it never contained: both an over-reaching and an unrecorded input
// count are refused.
func TestRebuildCompactionStateRejectsASummaryInputPastTheFork(t *testing.T) {
	dir := testenv.TempDir(t)
	source := filepath.Join(dir, "s.src.jsonl")
	target := filepath.Join(dir, "s.child.jsonl")
	msgs := []provider.Message{
		{Role: provider.RoleSystem, Content: "sys"},
		{Role: provider.RoleUser, Content: "u1"},
		{Role: provider.RoleAssistant, Content: "a1"},
		{Role: provider.RoleUser, Content: "u2"},
		{Role: provider.RoleAssistant, Content: "a2"},
	}
	branch := msgs[:4]
	outputs := store.SessionOutputsDir(source)
	for _, tc := range []struct {
		name     string
		inputEnd int
	}{
		{name: "fold-past", inputEnd: 5},
		{name: "fold-unknown", inputEnd: 0},
	} {
		if err := WriteFoldSummary(filepath.Join(outputs, tc.name+".md"), FoldSummary{
			MD: tc.name + ".md", CoveredCount: 2, CoveredPrefixHash: CoveredPrefixHash(branch, 2),
			SummaryInputCount: tc.inputEnd,
			Messages:          []provider.Message{{Role: provider.RoleUser, Content: "digest"}},
		}); err != nil {
			t.Fatal(err)
		}
	}
	if RebuildCompactionStateFromFoldArchives(source, target, branch) {
		t.Fatal("a summary that saw past the fork was installed")
	}
	if _, ok, err := LoadCompactionState(target); err != nil || ok {
		t.Fatalf("target sidecar ok=%v err=%v, want none", ok, err)
	}
}

// A repeated span reuses the archive's content-hash name; the differing
// projection snapshot is kept under an occurrence name instead of replacing it.
func TestWriteFoldSummaryKeepsDistinctSnapshotsWhenTheSpanRepeats(t *testing.T) {
	dir := testenv.TempDir(t)
	source := filepath.Join(dir, "s.src.jsonl")
	target := filepath.Join(dir, "s.child.jsonl")
	msgs := []provider.Message{
		{Role: provider.RoleSystem, Content: "sys"},
		{Role: provider.RoleUser, Content: "u1"},
		{Role: provider.RoleAssistant, Content: "a1"},
		{Role: provider.RoleUser, Content: "u2"},
		{Role: provider.RoleAssistant, Content: "a2"},
		{Role: provider.RoleUser, Content: "u3"},
		{Role: provider.RoleAssistant, Content: "a3"},
		{Role: provider.RoleUser, Content: "u4"},
		{Role: provider.RoleAssistant, Content: "a4"},
	}
	branch := msgs[:8]
	archive := filepath.Join(store.SessionOutputsDir(source), "fold-abc123.md")
	t0 := time.Date(2027, 1, 1, 10, 0, 0, 0, time.UTC)
	early := FoldSummary{MD: "fold-abc123.md", CoveredCount: 6, CoveredPrefixHash: CoveredPrefixHash(branch, 6),
		Messages: []provider.Message{{Role: provider.RoleUser, Content: "covered six"}}, SummaryInputCount: 6, CreatedAt: t0}
	late := FoldSummary{MD: "fold-abc123.md", CoveredCount: 8, CoveredPrefixHash: CoveredPrefixHash(branch, 8),
		Messages: []provider.Message{{Role: provider.RoleUser, Content: "covered eight"}}, SummaryInputCount: 8, CreatedAt: t0.Add(time.Hour)}
	if err := WriteFoldSummary(archive, early); err != nil {
		t.Fatal(err)
	}
	if err := WriteFoldSummary(archive, late); err != nil {
		t.Fatal(err)
	}
	entries, err := os.ReadDir(store.SessionOutputsDir(source))
	if err != nil {
		t.Fatal(err)
	}
	records := 0
	for _, e := range entries {
		if strings.HasSuffix(e.Name(), ".summary.json") {
			records++
		}
	}
	if records != 2 {
		t.Fatalf("summary records = %d, want 2 (a repeated span must not replace the earlier snapshot)", records)
	}
	primary, err := ReadFoldSummary(archive)
	if err != nil || primary == nil || primary.CoveredCount != 6 {
		t.Fatalf("primary record = %v, %v, want the first snapshot kept", primary, err)
	}
	if !RebuildCompactionStateFromFoldArchives(source, target, branch) {
		t.Fatal("no projection rebuilt from the occurrence records")
	}
	st, ok, err := LoadCompactionState(target)
	if err != nil || !ok {
		t.Fatalf("rebuilt sidecar ok=%v err=%v", ok, err)
	}
	if st.Projection.CoveredCount != 8 {
		t.Fatalf("rebuilt from covered %d, want the newest usable record (8)", st.Projection.CoveredCount)
	}
}
