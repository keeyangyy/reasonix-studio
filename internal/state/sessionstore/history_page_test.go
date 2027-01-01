package sessionstore

import (
	"errors"
	"sync"
	"testing"

	"reasonix/internal/contract/provider"
	"reasonix/internal/contract/surfacespec"
)

func TestHistoryPageKeepsAbsoluteRangeAndCrossPageToolContext(t *testing.T) {
	s := NewSession("system")
	s.Add(provider.Message{Role: provider.RoleUser, Content: "question", CreatedAt: 123})
	s.Add(provider.Message{Role: provider.RoleAssistant, ToolCalls: []provider.ToolCall{{ID: "call", Name: "read_file", Arguments: `{"path":"a"}`}}})
	s.Add(provider.Message{Role: provider.RoleTool, ToolCallID: "call", Name: "read_file", Content: "answer"})
	page, err := s.ReadHistoryPage(HistoryPageRequest{Limit: 1})
	if err != nil {
		t.Fatal(err)
	}
	if page.Start != 3 || page.End != 4 || page.Total != 4 || len(page.Messages) != 1 || len(page.ToolContext) != 1 || page.ToolContext[0].MessageIndex != 2 || page.TurnStartedAt != 123 {
		t.Fatalf("page=%+v", page)
	}
	s.Add(provider.Message{Role: provider.RoleAssistant, Content: "done"})
	previous, err := s.ReadHistoryPage(HistoryPageRequest{Identity: page.Identity, Anchor: page.Total, Before: page.Start, Limit: 1})
	// The raw boundary (2, an assistant call) steps back to the turn start (1):
	// a page never begins inside a turn when the align budget reaches its start.
	if err != nil || previous.Start != 1 || previous.End != 3 || previous.Total != 4 || len(previous.Messages) != 2 {
		t.Fatalf("previous=%+v err=%v", previous, err)
	}
	s.Replace([]provider.Message{{Role: provider.RoleUser, Content: "new binding"}})
	if _, err := s.ReadHistoryPage(HistoryPageRequest{Identity: page.Identity, Anchor: page.Total, Before: page.Start, Limit: 1}); !errors.Is(err, ErrHistorySnapshotChanged) {
		t.Fatalf("error=%v", err)
	}
}

func TestHistoryPageWorkDurationMatchesAnchoredTranscript(t *testing.T) {
	s := NewSession("")
	s.Add(provider.Message{Role: provider.RoleUser, Content: "question", CreatedAt: 12})
	s.Add(provider.Message{Role: provider.RoleAssistant, Content: "first", WorkDurationMs: 100})
	first, err := s.ReadHistoryPage(HistoryPageRequest{Limit: 2})
	if err != nil {
		t.Fatal(err)
	}
	s.Add(provider.Message{Role: provider.RoleUser, Content: "host follow-up", HostAuthored: true})
	s.Add(provider.Message{Role: provider.RoleAssistant, Content: "second", WorkDurationMs: 200})
	old, err := s.ReadHistoryPage(HistoryPageRequest{Identity: first.Identity, Anchor: first.Total, Before: first.Total, Limit: 2})
	if err != nil {
		t.Fatal(err)
	}
	if old.WorkMs[1] != 100 {
		t.Fatalf("old work=%v", old.WorkMs)
	}
	latest, err := s.ReadHistoryPage(HistoryPageRequest{Limit: 4})
	if err != nil {
		t.Fatal(err)
	}
	want := TurnWorkMs(s.Snapshot())
	for i := range want {
		if latest.WorkMs[i] != want[i] {
			t.Fatalf("work=%v want=%v", latest.WorkMs, want)
		}
	}
}

func TestHistoryPageDoesNotResurrectLocalOnlyToolRecords(t *testing.T) {
	s := NewSession("")
	s.Add(provider.Message{Role: provider.RoleAssistant, ToolCalls: []provider.ToolCall{{ID: "call", Name: "read_file"}}})
	s.Add(provider.Message{Role: provider.RoleTool, ToolCallID: "call", Content: "visible"})
	s.Add(provider.Message{Role: provider.RoleTool, Name: surfacespec.ActionMessageName, LocalOnly: true, ToolCallID: "call", Content: "local"})
	page, err := s.ReadHistoryPage(HistoryPageRequest{Limit: 1})
	if err != nil {
		t.Fatal(err)
	}
	if len(page.ToolContext) != 0 {
		t.Fatalf("context=%+v", page.ToolContext)
	}
	if output, ok := s.ReadHistoryToolOutput("call"); !ok || output != "visible" {
		t.Fatalf("output=%q known=%v", output, ok)
	}
	s.Add(provider.Message{Role: provider.RoleAssistant, Name: surfacespec.ActionMessageName, LocalOnly: true, ToolCalls: []provider.ToolCall{{ID: "hidden", Name: "read_file"}}})
	s.Add(provider.Message{Role: provider.RoleTool, ToolCallID: "hidden", Content: "result"})
	page, err = s.ReadHistoryPage(HistoryPageRequest{Limit: 1})
	if err != nil || len(page.ToolContext) != 0 {
		t.Fatalf("context=%+v err=%v", page.ToolContext, err)
	}
}

func TestHistoryPageCursorSurvivesConcurrentAppends(t *testing.T) {
	s := NewSession("system")
	s.Add(provider.Message{Role: provider.RoleUser, Content: "anchor"})
	page, err := s.ReadHistoryPage(HistoryPageRequest{Limit: 1})
	if err != nil {
		t.Fatal(err)
	}
	var workers sync.WaitGroup
	workers.Go(func() {
		for range 1000 {
			s.Add(provider.Message{Role: provider.RoleAssistant, Content: "appended"})
		}
	})
	for range 100 {
		read, err := s.ReadHistoryPage(HistoryPageRequest{Identity: page.Identity, Anchor: page.Total, Before: page.End, Limit: 1})
		if err != nil || read.Total != page.Total || read.Messages[0].Content != "anchor" {
			t.Fatalf("read=%+v err=%v", read, err)
		}
	}
	workers.Wait()
}

func TestHistoryPageAlignsStartToTurnStart(t *testing.T) {
	s := NewSession("")
	s.Add(provider.Message{Role: provider.RoleUser, Content: "q1"})       // 0 turn start
	s.Add(provider.Message{Role: provider.RoleAssistant, Content: "a1"})  // 1
	s.Add(provider.Message{Role: provider.RoleUser, Content: "q2"})       // 2 turn start
	s.Add(provider.Message{Role: provider.RoleAssistant, Content: "a2a"}) // 3
	s.Add(provider.Message{Role: provider.RoleAssistant, Content: "a2b"}) // 4
	s.Add(provider.Message{Role: provider.RoleAssistant, Content: "a2c"}) // 5
	// Raw start is 4 (inside the second turn); the align budget (limit=2) reaches its start at 2.
	page, err := s.ReadHistoryPage(HistoryPageRequest{Limit: 2})
	if err != nil {
		t.Fatal(err)
	}
	if page.Start != 2 || page.End != 6 || !page.StartsTurn || len(page.Messages) != 4 {
		t.Fatalf("page=%+v", page)
	}
}

func TestHistoryPageKeepsStartAlreadyAtTurnStart(t *testing.T) {
	s := NewSession("")
	s.Add(provider.Message{Role: provider.RoleUser, Content: "q1"})
	s.Add(provider.Message{Role: provider.RoleAssistant, Content: "a1"})
	s.Add(provider.Message{Role: provider.RoleAssistant, Content: "a2"})
	s.Add(provider.Message{Role: provider.RoleUser, Content: "q2"})
	s.Add(provider.Message{Role: provider.RoleAssistant, Content: "a3"})
	s.Add(provider.Message{Role: provider.RoleAssistant, Content: "a4"})
	s.Add(provider.Message{Role: provider.RoleAssistant, Content: "a5"})
	// limit=4 → raw start 3 is already a turn start, so it stays there.
	page, err := s.ReadHistoryPage(HistoryPageRequest{Limit: 4})
	if err != nil {
		t.Fatal(err)
	}
	if page.Start != 3 || page.End != 7 || !page.StartsTurn {
		t.Fatalf("page=%+v", page)
	}
}

func TestHistoryPageLeavesStartMidTurnBeyondBudget(t *testing.T) {
	s := NewSession("")
	s.Add(provider.Message{Role: provider.RoleUser, Content: "q1"})
	s.Add(provider.Message{Role: provider.RoleAssistant, Content: "a1"})
	s.Add(provider.Message{Role: provider.RoleAssistant, Content: "a2"})
	s.Add(provider.Message{Role: provider.RoleAssistant, Content: "a3"})
	s.Add(provider.Message{Role: provider.RoleAssistant, Content: "a4"})
	// limit=1 → raw start 4, budget 1 can only look back to 3: no turn start there, so it stays.
	page, err := s.ReadHistoryPage(HistoryPageRequest{Limit: 1})
	if err != nil {
		t.Fatal(err)
	}
	if page.Start != 4 || page.End != 5 || page.StartsTurn {
		t.Fatalf("page=%+v", page)
	}
}

func TestHistoryPageAlignsToZeroWithoutAnyTurnStart(t *testing.T) {
	s := NewSession("")
	s.Add(provider.Message{Role: provider.RoleAssistant, Content: "a0"})
	s.Add(provider.Message{Role: provider.RoleAssistant, Content: "a1"})
	// limit=1 → raw start 1, budget 1 → floor 0 and no turn start before it, so it goes to 0.
	page, err := s.ReadHistoryPage(HistoryPageRequest{Limit: 1})
	if err != nil {
		t.Fatal(err)
	}
	if page.Start != 0 || page.End != 2 || page.StartsTurn {
		t.Fatalf("page=%+v", page)
	}
}

func TestHistoryPageTurnStartIgnoresHostAuthoredUser(t *testing.T) {
	s := NewSession("")
	s.Add(provider.Message{Role: provider.RoleUser, Content: "q1"})
	s.Add(provider.Message{Role: provider.RoleUser, Content: "host follow-up", HostAuthored: true})
	s.Add(provider.Message{Role: provider.RoleAssistant, Content: "a1"})
	s.Add(provider.Message{Role: provider.RoleAssistant, Content: "a2"})
	// limit=2 → raw start 2, budget 2 → walks past the host-authored line and lands on the authored start 0.
	page, err := s.ReadHistoryPage(HistoryPageRequest{Limit: 2})
	if err != nil {
		t.Fatal(err)
	}
	if page.Start != 0 || !page.StartsTurn {
		t.Fatalf("page=%+v", page)
	}
	// With alignment off the raw boundary reports StartsTurn=false for that host-authored start.
	prev := historyAlignMax
	historyAlignMax = 0
	t.Cleanup(func() { historyAlignMax = prev })
	raw, err := s.ReadHistoryPage(HistoryPageRequest{Limit: 3})
	if err != nil {
		t.Fatal(err)
	}
	if raw.Start != 1 || raw.StartsTurn {
		t.Fatalf("raw=%+v", raw)
	}
}

func TestHistoryPageTurnStartIgnoresSyntheticContinuation(t *testing.T) {
	s := NewSession("")
	s.Add(provider.Message{Role: provider.RoleUser, Content: "q1"})
	s.Add(provider.Message{Role: provider.RoleAssistant, Content: "a1"})
	// An older record keeps the readiness continuation unflagged: ClassifyTurn
	// still reads it as synthetic, so it does not open a turn.
	s.Add(provider.Message{Role: provider.RoleUser, Content: "Host final-answer readiness check failed"})
	s.Add(provider.Message{Role: provider.RoleAssistant, Content: "a2"})
	// limit=2 → raw start 2 is the continuation, so alignment walks back to 0.
	page, err := s.ReadHistoryPage(HistoryPageRequest{Limit: 2})
	if err != nil {
		t.Fatal(err)
	}
	if page.Start != 0 || !page.StartsTurn {
		t.Fatalf("page=%+v", page)
	}
	// With alignment off the raw boundary at the continuation is not a turn start.
	prev := historyAlignMax
	historyAlignMax = 0
	t.Cleanup(func() { historyAlignMax = prev })
	raw, err := s.ReadHistoryPage(HistoryPageRequest{Limit: 2})
	if err != nil {
		t.Fatal(err)
	}
	if raw.Start != 2 || raw.StartsTurn {
		t.Fatalf("raw=%+v", raw)
	}
}
