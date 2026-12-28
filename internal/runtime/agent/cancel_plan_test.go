package agent

import (
	"context"
	"encoding/json"
	"slices"
	"strings"
	"testing"

	"reasonix/internal/contract/event"
	"reasonix/internal/contract/provider"
	"reasonix/internal/contract/tool"
	"reasonix/internal/safety/evidence"
	"reasonix/internal/state/sessionstore"
)

type cancelEventSink struct{ events []event.Event }

func (s *cancelEventSink) Emit(e event.Event) { s.events = append(s.events, e) }

func (s *cancelEventSink) saw(pred func(event.Event) bool) bool {
	return slices.ContainsFunc(s.events, pred)
}

func newCancelPlanAgent(t *testing.T, sink event.Sink) *Agent {
	t.Helper()
	reg := tool.NewRegistry()
	reg.Add(mustBuiltinTool(t, "todo_write"))
	reg.Add(mustBuiltinTool(t, "cancel_plan"))
	sess := sessionstore.NewSession("")
	sess.Add(provider.Message{Role: provider.RoleAssistant, ToolCalls: []provider.ToolCall{{
		ID: "t1", Name: "todo_write",
		Arguments: `{"todos":[{"content":"Implement parser","status":"in_progress"},{"content":"Run tests","status":"pending"}]}`,
	}}})
	sess.Add(provider.Message{Role: provider.RoleTool, ToolCallID: "t1", Name: "todo_write", Content: "Todos updated"})
	sess.Add(provider.Message{Role: provider.RoleUser, Content: "please stop the task now", RawContent: "please stop the task now"})
	a := New(nil, reg, sess, Options{}, sink)
	a.SeedTodoState([]evidence.TodoItem{
		{Content: "Implement parser", Status: "in_progress", StepID: "plan_step_01"},
		{Content: "Run tests", Status: "pending", StepID: "plan_step_02"},
	})
	return a
}

func TestCancelPlanClearsTheListAndKeepsProgressCountersStill(t *testing.T) {
	sink := &cancelEventSink{}
	a := newCancelPlanAgent(t, sink)
	before := a.task.todoRevs
	out := a.executeOne(context.Background(), &a.turn, provider.ToolCall{
		ID: "stop-1", Name: "cancel_plan",
		Arguments: `{"cause":"user_abort","reason":"User asked to stop","quote":"stop the task"}`,
	})
	if out.errMsg != "" {
		t.Fatalf("cancel_plan was refused: %+v", out)
	}
	if !strings.Contains(out.output, "Plan cancelled (user_abort): User asked to stop") {
		t.Fatalf("output = %q", out.output)
	}
	if got := a.CanonicalTodoState(); len(got) != 0 {
		t.Fatalf("canonical todo state = %+v, want empty", got)
	}
	if todos, ok := a.task.ledger.LatestTodos(); !ok || len(todos) != 0 {
		t.Fatalf("ledger LatestTodos = %+v (present %v), want the empty list", todos, ok)
	}
	if a.task.todoRevs.progress != before.progress {
		t.Fatalf("todo revisions = %+v before %+v, a cancellation is not progress", a.task.todoRevs, before)
	}
	if a.task.todoRevs.plan != before.plan+1 {
		t.Fatalf("todo revisions = %+v before %+v, want one replan", a.task.todoRevs, before)
	}
	if a.hasActiveCanonicalTodo() || a.hasIncompleteCanonicalCriteria() {
		t.Fatal("a cancelled plan still counts as active work")
	}
	if !a.task.planCancelled {
		t.Fatal("cancellation was not marked for the next plan review")
	}
	if !sink.saw(func(e event.Event) bool {
		return e.Kind == event.ToolResult && e.Tool.Name == "todo_write" && strings.Contains(e.Tool.Args, `"todos":[]`)
	}) {
		t.Fatal("no synthetic empty todo_write reached the surfaces that mirror the task list")
	}
	if !sink.saw(func(e event.Event) bool {
		return e.Kind == event.TodoProgressEvent && e.TodoProgress != nil && e.TodoProgress.Steps == 0
	}) {
		t.Fatal("no empty todo_progress was emitted for the task panel")
	}
}

func TestTodoWriteAfterCancelStartsCleanAndClearsTheCancellationMark(t *testing.T) {
	a := newCancelPlanAgent(t, event.Discard)
	out := a.executeOne(context.Background(), &a.turn, provider.ToolCall{
		ID: "stop-1", Name: "cancel_plan",
		Arguments: `{"cause":"task_changed","reason":"The goal changed","quote":"stop the task"}`,
	})
	if out.errMsg != "" {
		t.Fatalf("cancel_plan was refused: %+v", out)
	}
	next := a.executeOne(context.Background(), &a.turn, provider.ToolCall{
		ID: "plan-2", Name: "todo_write",
		Arguments: `{"todos":[{"content":"New work","status":"in_progress","level":0}]}`,
	})
	if next.errMsg != "" {
		t.Fatalf("a new plan after a cancellation was refused: %+v", next)
	}
	if a.task.planCancelled {
		t.Fatal("a successful todo_write left the cancellation marked")
	}
	if got := a.CanonicalTodoState(); len(got) != 1 || got[0].Content != "New work" {
		t.Fatalf("canonical todo state = %+v, want the new plan", got)
	}
}

func TestCancelCanonicalTodoRecordsNoProgress(t *testing.T) {
	a := &Agent{svc: agentServices{sink: event.Discard}}
	a.task.ledger = evidence.NewLedger()
	a.sess.todoState = []evidence.TodoItem{
		{Content: "Implement parser", Status: "in_progress"},
		{Content: "Run tests", Status: "pending"},
	}
	a.cancelCanonicalTodo()
	if got := a.CanonicalTodoState(); len(got) != 0 {
		t.Fatalf("canonical todo state = %+v, want empty", got)
	}
	if todos, ok := a.task.ledger.LatestTodos(); !ok || len(todos) != 0 {
		t.Fatalf("ledger LatestTodos = %+v (present %v), want the empty list", todos, ok)
	}
	if a.task.todoRevs.plan != 1 || a.task.todoRevs.progress != 0 {
		t.Fatalf("todo revisions = %+v, want a replan and no progress", a.task.todoRevs)
	}
}

func TestRebuildTodoStateClearsAfterASuccessfulCancelPlan(t *testing.T) {
	msgs := []provider.Message{
		{Role: provider.RoleAssistant, ToolCalls: []provider.ToolCall{{ID: "t1", Name: "todo_write", Arguments: `{"todos":[{"content":"a","status":"in_progress"},{"content":"b","status":"pending"}]}`}}},
		{Role: provider.RoleTool, ToolCallID: "t1", Name: "todo_write", Content: "Todos updated"},
		{Role: provider.RoleAssistant, ToolCalls: []provider.ToolCall{{ID: "c1", Name: "cancel_plan", Arguments: `{"cause":"user_abort","reason":"stop","quote":"stop the task"}`}}},
		{Role: provider.RoleTool, ToolCallID: "c1", Name: "cancel_plan", Content: "Plan cancelled (user_abort): stop"},
	}
	a := &Agent{}
	a.rebuildTodoState(msgs)
	if got := a.CanonicalTodoState(); len(got) != 0 {
		t.Fatalf("a cancelled plan came back after reload: %+v", got)
	}

	failed := append([]provider.Message(nil), msgs...)
	failed[len(failed)-1].Content = "error: no unfinished plan to cancel"
	a.rebuildTodoState(failed)
	if got := a.CanonicalTodoState(); len(got) != 2 {
		t.Fatalf("a failed cancel_plan must not clear the list: %+v", got)
	}

	replanned := append(append([]provider.Message(nil), msgs...),
		provider.Message{Role: provider.RoleAssistant, ToolCalls: []provider.ToolCall{{ID: "t2", Name: "todo_write", Arguments: `{"todos":[{"content":"New work","status":"in_progress"}]}`}}},
		provider.Message{Role: provider.RoleTool, ToolCallID: "t2", Name: "todo_write", Content: "Todos updated"},
	)
	a.rebuildTodoState(replanned)
	got := a.CanonicalTodoState()
	if len(got) != 1 || got[0].Content != "New work" || got[0].Status != "in_progress" {
		t.Fatalf("rebuilt list after a cancelled plan = %+v, want the new plan", got)
	}
}

func TestPlanWrittenAfterCancellationIsStillReviewed(t *testing.T) {
	a := &Agent{svc: agentServices{sink: event.Discard}}
	a.sess.todoState = []evidence.TodoItem{{Content: "Old work", Status: "in_progress"}}
	a.cancelCanonicalTodo()
	next := json.RawMessage(`{"todos":[{"content":"New work","status":"in_progress"}]}`)
	changed, before, after, _ := a.recoveryPlanTransition("todo_write", next)
	if !changed {
		t.Fatal("the first plan after a cancellation skipped the plan reviewer")
	}
	if before != "" || !strings.Contains(after, "New work") {
		t.Fatalf("plan evidence before=%q after=%q", before, after)
	}
	plain := &Agent{}
	plain.sess.todoState = nil
	if changed, _, _, _ := plain.recoveryPlanTransition("todo_write", next); changed {
		t.Fatal("an initial plan without a cancellation must stay on the fast path")
	}
}

func TestRebuildTodoStateRestoresAPendingCancellation(t *testing.T) {
	cancelled := []provider.Message{
		{Role: provider.RoleAssistant, ToolCalls: []provider.ToolCall{{ID: "t1", Name: "todo_write", Arguments: `{"todos":[{"content":"a","status":"in_progress"}]}`}}},
		{Role: provider.RoleTool, ToolCallID: "t1", Name: "todo_write", Content: "Todos updated"},
		{Role: provider.RoleAssistant, ToolCalls: []provider.ToolCall{{ID: "c1", Name: "cancel_plan", Arguments: `{"cause":"user_abort","reason":"stop","quote":"stop the task"}`}}},
		{Role: provider.RoleTool, ToolCallID: "c1", Name: "cancel_plan", Content: "Plan cancelled (user_abort): stop"},
	}
	a := &Agent{}
	a.rebuildTodoState(cancelled)
	if len(a.CanonicalTodoState()) != 0 || !a.task.planCancelled {
		t.Fatalf("resumed cancelled session: todos=%v planCancelled=%v, want empty and marked", a.CanonicalTodoState(), a.task.planCancelled)
	}
	replanned := append(append([]provider.Message(nil), cancelled...),
		provider.Message{Role: provider.RoleAssistant, ToolCalls: []provider.ToolCall{{ID: "t2", Name: "todo_write", Arguments: `{"todos":[{"content":"New work","status":"in_progress"}]}`}}},
		provider.Message{Role: provider.RoleTool, ToolCallID: "t2", Name: "todo_write", Content: "Todos updated"},
	)
	a.rebuildTodoState(replanned)
	if a.task.planCancelled {
		t.Fatal("a rebuilt plan after a cancellation left the cancellation marked")
	}
}

func TestSkippedCancelPlanDoesNotClearTheRebuiltList(t *testing.T) {
	msgs := []provider.Message{
		{Role: provider.RoleAssistant, ToolCalls: []provider.ToolCall{{ID: "t1", Name: "todo_write", Arguments: `{"todos":[{"content":"a","status":"in_progress"}]}`}}},
		{Role: provider.RoleTool, ToolCallID: "t1", Name: "todo_write", Content: "Todos updated"},
		{Role: provider.RoleAssistant, ToolCalls: []provider.ToolCall{{ID: "c1", Name: "cancel_plan", Arguments: `{"cause":"user_abort","reason":"stop","quote":"stop the task"}`}}},
		{Role: provider.RoleTool, ToolCallID: "c1", Name: "cancel_plan", Content: "cancelled: context cancelled before execution", ToolFailure: &provider.ToolFailure{Blocked: true}},
	}
	a := &Agent{}
	a.rebuildTodoState(msgs)
	if got := a.CanonicalTodoState(); len(got) != 1 {
		t.Fatalf("a skipped cancel_plan cleared the list on reload: %+v", got)
	}
}

func TestCancellationSurvivesAnUnscopedRunReset(t *testing.T) {
	a := &Agent{task: newTaskRuntime(TaskBudget{})}
	a.task.planCancelled = true
	a.task.restartLedger()
	if !a.task.planCancelled {
		t.Fatal("an unscoped Run reset dropped the pending cancellation review")
	}
}

func TestTodoWriteThenCancelInTheSameTurnIsRefused(t *testing.T) {
	a := newCancelPlanAgent(t, event.Discard)
	first := a.executeOne(context.Background(), &a.turn, provider.ToolCall{
		ID: "plan-2", Name: "todo_write",
		Arguments: `{"todos":[{"content":"Implement parser","status":"in_progress","step_id":"plan_step_01"},{"content":"Run tests","status":"pending","step_id":"plan_step_02"},{"content":"Extra work","status":"pending"}]}`,
	})
	if first.errMsg != "" {
		t.Fatalf("todo_write was refused: %+v", first)
	}
	if !a.turn.planUpdated {
		t.Fatal("a successful todo_write did not mark the turn's plan as updated")
	}
	out := a.executeOne(context.Background(), &a.turn, provider.ToolCall{
		ID: "stop-1", Name: "cancel_plan",
		Arguments: `{"cause":"user_abort","reason":"User asked to stop","quote":"stop the task"}`,
	})
	if out.errMsg == "" || !strings.Contains(out.output, "changed after the user's latest message") {
		t.Fatalf("a cancellation after this turn's todo_write was accepted: %+v", out)
	}
	if got := a.CanonicalTodoState(); len(got) != 3 || got[2].Content != "Extra work" {
		t.Fatalf("canonical todo state = %+v, want the updated plan kept", got)
	}
}
