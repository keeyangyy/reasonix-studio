package control

import (
	"path/filepath"
	"strings"
	"testing"

	"reasonix/internal/base/testenv"
	"reasonix/internal/contract/event"
	"reasonix/internal/contract/provider"
	"reasonix/internal/runtime/agent"
	"reasonix/internal/state/sessionstore"
)

// AdoptHistoryFrom reuses the outgoing controller's in-memory baseline, and a
// compatible leading-system rewrite after it must still persist without a
// conflict recovery branch.
func TestAdoptHistoryFromPreservesRewriteBaselineFromOutgoingSession(t *testing.T) {
	dir := testenv.TempDir(t)
	path := filepath.Join(dir, "session.jsonl")

	s := sessionstore.NewSession("old sys")
	s.Add(provider.Message{Role: provider.RoleUser, Content: "first"})
	s.Add(provider.Message{Role: provider.RoleAssistant, ToolCalls: []provider.ToolCall{{ID: "tool-1", Name: "read_file", Arguments: "{}"}}})
	s.Add(provider.Message{Role: provider.RoleTool, ToolCallID: "tool-1", Name: "read_file", Content: strings.Repeat("detail ", 100)})
	s.Add(provider.Message{Role: provider.RoleAssistant, Content: "done"})
	if err := s.Save(path); err != nil {
		t.Fatalf("Save base: %v", err)
	}

	loaded, err := sessionstore.LoadSession(path)
	if err != nil {
		t.Fatalf("LoadSession: %v", err)
	}
	oldExec := agent.New(nil, nil, loaded, agent.Options{}, event.Discard)
	old := New(Options{Executor: oldExec, SessionDir: dir, SessionPath: path, Label: "old"})
	if got := old.SessionPath(); got != path {
		t.Fatalf("old.SessionPath() = %q, want %q", got, path)
	}

	msgs := loaded.Snapshot()
	msgs[0].Content = "new sys"
	exec := agent.New(nil, nil, sessionstore.NewSession("new sys"), agent.Options{}, event.Discard)
	c := New(Options{Executor: exec, SessionDir: dir, Label: "test"})
	c.AdoptHistoryFrom(old, msgs, path)
	if got := c.SessionPath(); got != path {
		t.Fatalf("SessionPath = %q, want %q", got, path)
	}
	got := exec.Session().Snapshot()
	if len(got) != len(msgs) || got[0].Content != "new sys" || got[1].Content != "first" {
		t.Fatalf("adopted history = %+v", got)
	}

	rewrite := exec.Session().Snapshot()
	rewrite[3].Content = "[elided tool result]"
	exec.Session().Replace(rewrite)
	if err := c.SnapshotRewrite(); err != nil {
		t.Fatalf("SnapshotRewrite adopted history: %v", err)
	}
	reloaded, err := sessionstore.LoadSession(path)
	if err != nil {
		t.Fatalf("LoadSession rewritten: %v", err)
	}
	if got := reloaded.Messages[0].Content; got != "new sys" {
		t.Fatalf("system prompt after rewrite = %q, want new sys", got)
	}
	if got := reloaded.Messages[3].Content; got != "[elided tool result]" {
		t.Fatalf("tool result after rewrite = %q, want elided", got)
	}
	if matches, err := filepath.Glob(filepath.Join(dir, "*-recovery-*.jsonl")); err != nil || len(matches) != 0 {
		t.Fatalf("recovery branches after adopted rewrite = %v err=%v, want none", matches, err)
	}
}

// The shortcut needs a live outgoing controller bound to the same transcript
// with a session that can take the carried history. Every other shape falls
// back to AdoptHistory, which still adopts the conversation.
func TestAdoptHistoryFromFallsBackWhenOutgoingControllerCannotBeReused(t *testing.T) {
	dir := testenv.TempDir(t)
	path := filepath.Join(dir, "session.jsonl")

	saved := sessionstore.NewSession("sys")
	saved.Add(provider.Message{Role: provider.RoleUser, Content: "disk question"})
	saved.Add(provider.Message{Role: provider.RoleAssistant, Content: "disk answer"})
	if err := saved.Save(path); err != nil {
		t.Fatalf("Save: %v", err)
	}
	carried := []provider.Message{
		{Role: provider.RoleSystem, Content: "sys"},
		{Role: provider.RoleUser, Content: "disk question"},
		{Role: provider.RoleAssistant, Content: "disk answer"},
	}

	adopt := func(name string, old *Controller) {
		t.Run(name, func(t *testing.T) {
			exec := agent.New(nil, nil, sessionstore.NewSession("sys"), agent.Options{}, event.Discard)
			c := New(Options{Executor: exec, SessionDir: dir, Label: name})
			c.AdoptHistoryFrom(old, carried, path)
			if got := c.SessionPath(); got != path {
				t.Fatalf("SessionPath = %q, want %q", got, path)
			}
			if got := exec.Session().Snapshot(); len(got) != 3 || got[1].Content != "disk question" {
				t.Fatalf("adopted history = %+v", got)
			}
		})
	}

	// No outgoing controller at all.
	adopt("nil outgoing controller", nil)

	// Outgoing controller without an executor (pure runners).
	adopt("outgoing controller without an executor", New(Options{SessionDir: dir, SessionPath: path, Label: "no-exec"}))

	// Bound to another transcript: its baseline does not describe this path.
	otherPath := filepath.Join(dir, "other.jsonl")
	otherExec := agent.New(nil, nil, sessionstore.NewSession("sys"), agent.Options{}, event.Discard)
	adopt("outgoing controller bound elsewhere", New(Options{Executor: otherExec, SessionDir: dir, SessionPath: otherPath, Label: "other"}))

	// Same path, but the outgoing session holds a different conversation.
	divergedExec := agent.New(nil, nil, sessionstore.NewSession("sys"), agent.Options{}, event.Discard)
	diverged := New(Options{Executor: divergedExec, SessionDir: dir, SessionPath: path, Label: "diverged"})
	divergedExec.Session().Add(provider.Message{Role: provider.RoleUser, Content: "a different question"})
	adopt("outgoing session diverged", diverged)
}
