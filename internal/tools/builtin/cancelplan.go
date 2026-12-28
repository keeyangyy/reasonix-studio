package builtin

import (
	"context"
	"encoding/json"
	"fmt"
	"slices"
	"strings"
	"unicode/utf8"

	"reasonix/internal/contract/provider"
	"reasonix/internal/contract/tool"
	"reasonix/internal/safety/evidence"
)

func init() { tool.RegisterBuiltin(cancelPlan{}) }

// cancelPlan is the declared way out of a task list the user stopped or that
// no longer matches the work. todo_write may not drop an in_progress item, so
// without this tool an abandoned plan could only be finished, not cancelled.
type cancelPlan struct{}

type cancelPlanArgs struct {
	Cause  string `json:"cause"`
	Reason string `json:"reason"`
	Quote  string `json:"quote"`
}

const (
	cancelCauseUserAbort   = "user_abort"
	cancelCauseTaskChanged = "task_changed"
	cancelReasonMax        = 300
	cancelQuoteMin         = 8
)

func (cancelPlan) Name() string { return "cancel_plan" }

func (cancelPlan) Description() string {
	return "Cancel the current task list when the user explicitly stops the task or the task changes so the plan no longer applies. Call it only on the user's latest message: quote their exact words in `quote`, state why in `reason`, and name the `cause`. The host refuses the call without a new user message that contains the quote. Cancelling clears the list; start a new plan with todo_write if work remains. Never use it to mark work done — sign steps off with complete_step."
}

func (cancelPlan) Schema() json.RawMessage {
	return json.RawMessage(`{
"type":"object",
"properties":{
  "cause":{"type":"string","enum":["user_abort","task_changed"],"description":"Why the plan is cancelled: user_abort = the user explicitly stopped or abandoned the task; task_changed = the goal or scope changed so the old plan no longer applies."},
  "reason":{"type":"string","maxLength":300,"description":"One sentence shown to the user stating why the plan is cancelled."},
  "quote":{"type":"string","minLength":8,"description":"Verbatim words from the user's latest message that justify the cancellation (at least 8 characters)."}
},
"required":["cause","reason","quote"]
}`)
}

func (cancelPlan) ReadOnly() bool { return true }

// Sequential is true even though ReadOnly is: cancelling clears the list the
// next call in the same reply reads.
func (cancelPlan) Sequential(context.Context, json.RawMessage) bool { return true }

// ProviderVisible is always true: whether a plan exists is host state the
// provider schema does not carry, and Execute refuses a call with nothing to
// cancel.
func (cancelPlan) ProviderVisible(context.Context) bool { return true }

var planCancelUnavailable = tool.Refusal{
	Code:    "plan.cancel_unavailable",
	Message: "blocked: cancel_plan needs an active task list and the user's latest instruction; continue the plan or ask the user first.",
}

func (cancelPlan) Unavailable(context.Context) tool.Refusal { return planCancelUnavailable }

func (cancelPlan) HostRequiredBy() string { return tool.FeaturePlanSteps }

func (cancelPlan) Execute(ctx context.Context, args json.RawMessage) (string, error) {
	var p cancelPlanArgs
	if err := json.Unmarshal(args, &p); err != nil {
		return "", fmt.Errorf("invalid args: %w", err)
	}
	cause := strings.TrimSpace(p.Cause)
	if cause != cancelCauseUserAbort && cause != cancelCauseTaskChanged {
		return "", fmt.Errorf("cause must be %q or %q", cancelCauseUserAbort, cancelCauseTaskChanged)
	}
	reason := strings.TrimSpace(p.Reason)
	if reason == "" {
		return "", fmt.Errorf("reason is required — state in one sentence why the plan is cancelled")
	}
	if utf8.RuneCountInString(reason) > cancelReasonMax {
		return "", fmt.Errorf("reason is too long (%d characters, max %d)", utf8.RuneCountInString(reason), cancelReasonMax)
	}
	quote := normalizeCancelText(p.Quote)
	if utf8.RuneCountInString(quote) < cancelQuoteMin {
		return "", fmt.Errorf("quote must be at least %d characters from the user's latest message", cancelQuoteMin)
	}
	if err := verifyCancelableTodos(ctx); err != nil {
		return "", err
	}
	if err := verifyCancelBasis(ctx, quote); err != nil {
		return "", err
	}
	return fmt.Sprintf("Plan cancelled (%s): %s The task list is empty; start a new plan with todo_write if work remains.", cause, reason), nil
}

// verifyCancelableTodos refuses a plan that is empty or already complete.
// Outside plan mode the host attaches the canonical list; while planning it is
// absent, so the list is replayed from the transcript as a reload rebuilds it.
func verifyCancelableTodos(ctx context.Context) error {
	if todos, ok := evidence.TodoStateFromContext(ctx); ok {
		if len(todos) == 0 || len(evidence.IncompleteTodos(todos)) == 0 {
			return errNoActivePlan
		}
		return nil
	}
	reader, ok := tool.TranscriptReaderFrom(ctx)
	if !ok {
		return errNoActivePlan
	}
	todos := replayCancelTodos(reader.Transcript())
	if len(todos) == 0 || len(evidence.IncompleteTodos(todos)) == 0 {
		return errNoActivePlan
	}
	return nil
}

var errNoActivePlan = fmt.Errorf("there is no unfinished plan to cancel: the task list is empty or every item is completed")

// verifyCancelBasis checks that the cancellation cites the user's latest
// message and that no plan update came after it: the model may cancel only on
// a new instruction, never on its own initiative inside a turn.
func verifyCancelBasis(ctx context.Context, quote string) error {
	if evidence.PlanUpdatedInTurn(ctx) {
		return errPlanMovedAfterUser
	}
	reader, ok := tool.TranscriptReaderFrom(ctx)
	if !ok {
		return fmt.Errorf("cannot verify the user's latest message in this call; continue the plan or ask the user")
	}
	msgs := reader.Transcript()
	userIdx := -1
	userText := ""
	for i, msg := range slices.Backward(msgs) {
		if msg.Role == provider.RoleUser && !msg.HostAuthored {
			userIdx = i
			userText = userMessageText(msg)
			break
		}
	}
	if userIdx < 0 {
		return fmt.Errorf("there is no user message to justify cancelling the plan; continue the plan or ask the user")
	}
	if lastPlanChangeIndex(msgs) > userIdx {
		return errPlanMovedAfterUser
	}
	if !strings.Contains(normalizeCancelText(userText), quote) {
		return fmt.Errorf("quote is not in the user's latest message; cite their exact words or continue the plan")
	}
	return nil
}

var errPlanMovedAfterUser = fmt.Errorf("the task list changed after the user's latest message; ask the user before cancelling the plan")

// userMessageText is what the user actually typed: the raw input when the
// message carries rendered context alongside it.
func userMessageText(m provider.Message) string {
	if strings.TrimSpace(m.RawContent) != "" {
		return m.RawContent
	}
	return m.Content
}

func normalizeCancelText(s string) string { return strings.Join(strings.Fields(s), " ") }

// lastPlanChangeIndex is the last message that created or advanced the plan.
func lastPlanChangeIndex(msgs []provider.Message) int {
	successful := successfulTranscriptToolCalls(msgs)
	last := -1
	for i, msg := range msgs {
		for _, tc := range msg.ToolCalls {
			if !successful[tc.ID] || (tc.Name != "todo_write" && tc.Name != "complete_step") {
				continue
			}
			last = i
		}
	}
	return last
}

// replayCancelTodos rebuilds the task list from the transcript the way an
// agent reload does: the latest successful todo_write is the base, then
// complete_step advances it and a successful cancel_plan clears it.
func replayCancelTodos(msgs []provider.Message) []evidence.TodoItem {
	successful := successfulTranscriptToolCalls(msgs)
	var todos []evidence.TodoItem
	baseIdx := -1
	for i, msg := range msgs {
		for _, tc := range msg.ToolCalls {
			if !successful[tc.ID] {
				continue
			}
			if tc.Name == "cancel_plan" {
				todos = nil
				baseIdx = i
				continue
			}
			if tc.Name != "todo_write" {
				continue
			}
			rec := evidence.ReceiptFromToolCall(tc.Name, json.RawMessage(tc.ExecutionArguments()), true, evidence.ToolFacts{ReadOnly: true})
			todos = evidence.NormalizeSerialTodos(rec.Todos)
			baseIdx = i
		}
	}
	if baseIdx < 0 {
		return nil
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
	return todos
}

func successfulTranscriptToolCalls(msgs []provider.Message) map[string]bool {
	successful := map[string]bool{}
	for _, msg := range msgs {
		if msg.Role != provider.RoleTool || msg.ToolCallID == "" || msg.ToolFailure != nil {
			continue
		}
		if !transcriptToolFailed(msg.Content) {
			successful[msg.ToolCallID] = true
		}
	}
	return successful
}

func transcriptToolFailed(content string) bool {
	content = strings.TrimSpace(content)
	return strings.HasPrefix(content, "error:") ||
		strings.HasPrefix(content, "blocked:") ||
		strings.HasPrefix(content, "Error:") ||
		strings.HasPrefix(content, "[error")
}
