package agent

// The host's canonical task list: the state that outlives a turn because it
// never rides in the prompt, so a later turn still sees an unfinished plan.

import (
	"encoding/json"
	"fmt"
	"strings"

	"reasonix/internal/contract/event"
	"reasonix/internal/contract/provider"
	"reasonix/internal/safety/evidence"
)

// SeedTodoState initializes the canonical task list from a host-generated
// starter list, such as an approved plan. A new host seed replaces stale state
// from earlier work so complete_step matches the plan the UI just displayed.
func (a *Agent) SeedTodoState(todos []evidence.TodoItem) {
	if len(todos) == 0 {
		return
	}
	before := a.CanonicalTodoState()
	a.setTodoState(todos)
	a.observeTodoTransition(before, a.CanonicalTodoState())
}

// ReplaceTodoState mirrors a host-generated todo list into the canonical state.
// It is used when the host, rather than the model, owns the full state transition.
func (a *Agent) ReplaceTodoState(todos []evidence.TodoItem) {
	before := a.CanonicalTodoState()
	a.setTodoState(todos)
	a.recordTodoState(a.CanonicalTodoState())
	a.observeTodoTransition(before, a.CanonicalTodoState())
}

// CanonicalTodoState returns a copy of the host-reconstructed task list.
func (a *Agent) CanonicalTodoState() []evidence.TodoItem {
	a.sess.todoMu.Lock()
	defer a.sess.todoMu.Unlock()
	return append([]evidence.TodoItem(nil), a.sess.todoState...)
}

func (a *Agent) hasIncompleteCanonicalCriteria() bool {
	a.sess.todoMu.Lock()
	defer a.sess.todoMu.Unlock()
	return len(a.sess.todoState) > 0 && len(evidence.IncompleteTodos(a.sess.todoState)) > 0
}

func (a *Agent) advanceCanonicalTodo(step string) {
	a.sess.todoMu.Lock()
	if len(a.sess.todoState) == 0 {
		a.sess.todoMu.Unlock()
		return
	}
	before := append([]evidence.TodoItem(nil), a.sess.todoState...)
	m, ok := evidence.MatchStep(step, a.sess.todoState)
	if !ok {
		a.sess.todoMu.Unlock()
		return
	}
	if !evidence.AdvanceSerialTodo(a.sess.todoState, m.Index-1) {
		a.sess.todoMu.Unlock()
		// A sign-off the list did not move for is a renewal. Nothing about the
		// list records it, which is what made it read as an advance.
		a.observeTodoKind(evidence.TodoRenewal, before)
		return
	}
	snapshot := append([]evidence.TodoItem(nil), a.sess.todoState...)
	a.sess.todoMu.Unlock()
	a.recordTodoState(snapshot)
	a.emitTodoState(snapshot, m.Index)
	a.observeTodoTransition(before, snapshot)
}

// cancelCanonicalTodo drops the task list after a successful cancel_plan. The
// ledger's latest todo_write becomes the empty list, so the next todo_write
// starts from no baseline, and the transition is observed as a replan: a
// cancelled plan moved nothing forward.
func (a *Agent) cancelCanonicalTodo() {
	before := a.CanonicalTodoState()
	a.setTodoState(nil)
	a.recordTodoState([]evidence.TodoItem{})
	a.observeTodoTransition(before, nil)
	a.emitTodoCancel()
	a.task.planCancelled = true
}

// emitTodoCancel emits a synthetic empty todo_write so every surface that
// mirrors todo_write drops the cancelled plan: the desktop reads todo_progress
// (already sent by observeTodoTransition) and ACP mirrors todo_write calls.
func (a *Agent) emitTodoCancel() {
	args, err := json.Marshal(map[string]any{"todos": []evidence.TodoItem{}})
	if err != nil {
		return
	}
	id := fmt.Sprintf("host-cancel-%d", a.hostAdvanceSeq.Add(1))
	t := event.Tool{ID: id, Name: "todo_write", Args: string(args), ReadOnly: true, Issuer: event.IssuedByHost}
	a.svc.sink.Emit(event.Event{Kind: event.ToolDispatch, Tool: t})
	t.Output = "plan cancelled; the task list is now empty"
	a.svc.sink.Emit(event.Event{Kind: event.ToolResult, Tool: t})
}

// recordTodoState logs the host-advanced list as a synthetic todo_write receipt
// so the per-turn final gate (which reads the ledger's latest todo_write) sees
// the advance — the model no longer has to re-send a todo_write to mark the
// completion. It bypasses the todo_write tool, so the completion-transition
// guard never runs on it.
func (a *Agent) recordTodoState(todos []evidence.TodoItem) {
	if a.task.ledger == nil {
		return
	}
	args, err := json.Marshal(map[string]any{"todos": todos})
	if err != nil {
		return
	}
	a.task.ledger.Record(evidence.ReceiptFromToolCall("todo_write", json.RawMessage(args), true, evidence.ToolFacts{ReadOnly: true}))
}

func canonicalTodoStatus(s string) string {
	s = strings.TrimSpace(s)
	if s == "" {
		return "pending"
	}
	return s
}

// rebuildTodoState reconstructs the canonical task list from a transcript: the
// latest successful todo_write is the base, then every complete_step after it
// advances an item. Deterministic from persisted messages, so it survives a
// fresh load or a rewind (the truncated history yields the historical state).
// Empty after compaction drops the todo_write — no worse than no canonical list.
func (a *Agent) rebuildTodoState(msgs []provider.Message) {
	successful := successfulToolCallIDs(msgs)
	var todos []evidence.TodoItem
	baseIdx := -1
	cancelled := false
	for i, msg := range msgs {
		for _, tc := range msg.ToolCalls {
			if !successful[tc.ID] {
				continue
			}
			if tc.Name == "cancel_plan" {
				// A cancelled plan is gone; the next todo_write starts clean.
				todos = nil
				baseIdx = i
				cancelled = true
				continue
			}
			if tc.Name != "todo_write" {
				continue
			}
			rec := evidence.ReceiptFromToolCall(tc.Name, json.RawMessage(tc.ExecutionArguments()), true, evidence.ToolFacts{ReadOnly: true})
			// A successful empty todo_write is an explicit clear. Preserve it as the
			// latest base so history reloads do not resurrect an older non-empty list.
			todos = evidence.NormalizeSerialTodos(rec.Todos)
			baseIdx = i
			cancelled = false
		}
	}
	a.task.planCancelled = cancelled
	if baseIdx < 0 {
		a.setTodoState(nil)
		return
	}
	for i := baseIdx; i < len(msgs); i++ {
		for _, tc := range msgs[i].ToolCalls {
			if tc.Name != "complete_step" || !successful[tc.ID] {
				continue
			}
			rec := evidence.ReceiptFromToolCall(tc.Name, json.RawMessage(tc.ExecutionArguments()), true, evidence.ToolFacts{ReadOnly: true})
			if m, ok := evidence.MatchStep(rec.Step, todos); ok {
				evidence.AdvanceSerialTodo(todos, m.Index-1)
			}
		}
	}
	a.setTodoState(todos)
}

func successfulToolCallIDs(msgs []provider.Message) map[string]bool {
	successful := map[string]bool{}
	for _, msg := range msgs {
		if msg.Role != provider.RoleTool || msg.ToolCallID == "" || msg.ToolFailure != nil {
			continue
		}
		if !toolResultFailed(msg.Content) {
			successful[msg.ToolCallID] = true
		}
	}
	return successful
}

func toolResultFailed(content string) bool {
	content = strings.TrimSpace(content)
	return strings.HasPrefix(content, "error:") ||
		strings.HasPrefix(content, "blocked:") ||
		strings.HasPrefix(content, "Error:") ||
		strings.HasPrefix(content, "[error")
}
