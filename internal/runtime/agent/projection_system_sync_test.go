package agent

import (
	"bytes"
	"os"
	"path/filepath"
	"testing"
	"time"

	"reasonix/internal/base/testenv"
	"reasonix/internal/contract/event"
	"reasonix/internal/contract/provider"
	"reasonix/internal/state/sessionstore"
)

func TestSyncProjectionSystemPrompt(t *testing.T) {
	sys := func(s string) provider.Message { return provider.Message{Role: provider.RoleSystem, Content: s} }
	user := provider.Message{Role: provider.RoleUser, Content: "u"}
	cases := []struct {
		name     string
		proj     []provider.Message
		canon    []provider.Message
		wantSkip bool
		wantMsgs []provider.Message
	}{
		{
			name:     "canonical system replaces the frozen one",
			proj:     []provider.Message{sys("old"), user},
			canon:    []provider.Message{sys("new"), user},
			wantMsgs: []provider.Message{sys("new"), user},
		},
		{
			name:     "same system leaves the projection alone",
			proj:     []provider.Message{sys("same"), user},
			canon:    []provider.Message{sys("same"), user},
			wantSkip: true,
			wantMsgs: []provider.Message{sys("same"), user},
		},
		{
			name:     "canonical without a system drops the frozen one",
			proj:     []provider.Message{sys("old"), user},
			canon:    []provider.Message{user},
			wantMsgs: []provider.Message{user},
		},
		{
			name:     "canonical without a system leaves a systemless projection alone",
			proj:     []provider.Message{user},
			canon:    []provider.Message{user},
			wantSkip: true,
			wantMsgs: []provider.Message{user},
		},
		{
			name:     "projection without a system stays as it was",
			proj:     []provider.Message{user},
			canon:    []provider.Message{sys("new"), user},
			wantSkip: true,
			wantMsgs: []provider.Message{user},
		},
		{
			name:     "empty projection is untouched",
			proj:     nil,
			canon:    []provider.Message{sys("new"), user},
			wantSkip: true,
			wantMsgs: nil,
		},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			proj := sessionstore.ContextProjection{Messages: append([]provider.Message(nil), tc.proj...)}
			changed := syncProjectionSystemPrompt(&proj, tc.canon)
			if changed == tc.wantSkip {
				t.Fatalf("changed = %v, want %v", changed, !tc.wantSkip)
			}
			if len(proj.Messages) != len(tc.wantMsgs) {
				t.Fatalf("messages = %+v, want %+v", proj.Messages, tc.wantMsgs)
			}
			for i := range tc.wantMsgs {
				if proj.Messages[i].Role != tc.wantMsgs[i].Role || proj.Messages[i].Content != tc.wantMsgs[i].Content {
					t.Fatalf("message %d = %+v, want %+v", i, proj.Messages[i], tc.wantMsgs[i])
				}
			}
		})
	}
}

func TestLoadProjectionSidecarMigratesLegacyHashOnce(t *testing.T) {
	dir := testenv.TempDir(t)
	path := filepath.Join(dir, "s.jsonl")
	canonical := []provider.Message{
		{Role: provider.RoleSystem, Content: "sys new"},
		{Role: provider.RoleUser, Content: "task"},
	}
	legacy := sessionstore.LegacyCoveredPrefixHash(canonical, 2)
	current := sessionstore.CoveredPrefixHash(canonical, 2)
	if legacy == current {
		t.Fatal("fixture does not distinguish the legacy hash from the current one")
	}
	if err := sessionstore.SaveCompactionState(path, sessionstore.CompactionState{
		SchemaVersion:  sessionstore.CompactionStateSchemaV1,
		PromptCacheKey: promptCacheKey("ws", sessionstore.BranchID(path), "m"),
		Projection: sessionstore.ContextProjection{
			Messages: []provider.Message{
				{Role: provider.RoleSystem, Content: "sys old"},
				{Role: provider.RoleUser, Content: "sum"},
			},
			CoveredCount:      2,
			CoveredPrefixHash: legacy,
		},
	}); err != nil {
		t.Fatal(err)
	}
	build := func() *Agent {
		sess := sessionstore.NewSession("sys new")
		sess.Add(provider.Message{Role: provider.RoleUser, Content: "task"})
		return New(nil, nil, sess, Options{SessionPath: path, WorkspaceID: "ws", ModelRef: "m"}, event.Discard)
	}
	a := build()
	if a.ProjectionDropped() != ProjectionDropNone {
		t.Fatalf("ProjectionDropped = %q, want none", a.ProjectionDropped())
	}
	st := a.sess.win.compactionState
	if st.Projection.CoveredPrefixHash != current {
		t.Fatalf("covered hash = %q, want the migrated %q", st.Projection.CoveredPrefixHash, current)
	}
	if len(st.Projection.Messages) != 2 || st.Projection.Messages[0].Content != "sys new" || st.Projection.Messages[1].Content != "sum" {
		t.Fatalf("projection messages = %+v, want the rebuilt system prompt over the kept fold", st.Projection.Messages)
	}
	first, err := os.ReadFile(sessionstore.ContextStatePath(path))
	if err != nil {
		t.Fatal(err)
	}
	disk, ok, err := sessionstore.LoadCompactionState(path)
	if err != nil || !ok {
		t.Fatalf("load migrated sidecar: ok=%v err=%v", ok, err)
	}
	if disk.Projection.CoveredPrefixHash != current || len(disk.Projection.Messages) == 0 || disk.Projection.Messages[0].Content != "sys new" {
		t.Fatalf("migrated sidecar = %+v, want the current hash and system prompt", disk.Projection)
	}

	// A second load already matches: it must not rewrite the sidecar again.
	// Equal bytes prove nothing on their own, so pin the mtime first: a rewrite
	// would replace the file and move it.
	statePath := sessionstore.ContextStatePath(path)
	past := time.Now().Add(-2 * time.Hour).Truncate(time.Second)
	if err := os.Chtimes(statePath, past, past); err != nil {
		t.Fatal(err)
	}
	_ = build()
	info, err := os.Stat(statePath)
	if err != nil {
		t.Fatal(err)
	}
	if !info.ModTime().Equal(past) {
		t.Fatal("a load of an already-migrated sidecar rewrote it")
	}
	second, err := os.ReadFile(statePath)
	if err != nil {
		t.Fatal(err)
	}
	if !bytes.Equal(first, second) {
		t.Fatal("a load of an already-migrated sidecar changed its contents")
	}
}
