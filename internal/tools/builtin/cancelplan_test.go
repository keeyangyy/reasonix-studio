package builtin

import (
	"context"
	"encoding/json"
	"strings"
	"testing"

	"reasonix/internal/contract/provider"
	"reasonix/internal/contract/tool"
	"reasonix/internal/safety/evidence"
)

type cancelTranscript []provider.Message

func (t cancelTranscript) Transcript() []provider.Message { return t }

var cancelActiveTodos = []evidence.TodoItem{
	{Content: "Implement parser", Status: "in_progress", StepID: "plan_step_01"},
	{Content: "Run tests", Status: "pending", StepID: "plan_step_02"},
}

func cancelArgs(t *testing.T, cause, reason, quote string) json.RawMessage {
	t.Helper()
	raw, err := json.Marshal(map[string]string{"cause": cause, "reason": reason, "quote": quote})
	if err != nil {
		t.Fatal(err)
	}
	return raw
}

func cancelContext(todos []evidence.TodoItem, msgs []provider.Message) context.Context {
	ctx := context.Background()
	if msgs != nil {
		ctx = tool.WithTranscriptReader(ctx, cancelTranscript(msgs))
	}
	return evidence.WithTodoState(ctx, todos)
}

func TestCancelPlanRefusesWithoutAnUnfinishedPlan(t *testing.T) {
	msgs := []provider.Message{{Role: provider.RoleUser, Content: "please stop the task now"}}
	for name, ctx := range map[string]context.Context{
		"no list":         cancelContext(nil, msgs),
		"all completed":   cancelContext([]evidence.TodoItem{{Content: "Done", Status: "completed"}}, msgs),
		"no host context": context.Background(),
	} {
		_, err := (cancelPlan{}).Execute(ctx, cancelArgs(t, "user_abort", "user asked to stop", "stop the task"))
		if err == nil || !strings.Contains(err.Error(), "no unfinished plan") {
			t.Errorf("%s: err = %v, want the refusal to name the missing plan", name, err)
		}
	}
}

func TestCancelPlanRequiresTheUsersLatestWords(t *testing.T) {
	base := cancelArgs(t, "user_abort", "user asked to stop", "stop the task")
	cases := []struct {
		name string
		ctx  context.Context
		want string
	}{
		{"quote not in the message", cancelContext(cancelActiveTodos, []provider.Message{{Role: provider.RoleUser, Content: "please delete every file"}}), "quote is not in the user's latest message"},
		{"no user message", cancelContext(cancelActiveTodos, []provider.Message{{Role: provider.RoleAssistant, Content: "working"}}), "no user message"},
		{"no transcript", cancelContext(cancelActiveTodos, nil), "cannot verify the user's latest message"},
		{"plan changed after the user's message", cancelContext(cancelActiveTodos, []provider.Message{
			{Role: provider.RoleUser, Content: "please stop the task now"},
			{Role: provider.RoleAssistant, ToolCalls: []provider.ToolCall{{ID: "t1", Name: "todo_write", Arguments: `{"todos":[{"content":"x","status":"in_progress"}]}`}}},
			{Role: provider.RoleTool, ToolCallID: "t1", Name: "todo_write", Content: "Todos updated"},
		}), "changed after the user's latest message"},
		{"quote only in rendered context", cancelContext(cancelActiveTodos, []provider.Message{
			{Role: provider.RoleUser, Content: "Referenced context: stop the task\n\ncontinue", RawContent: "continue"},
		}), "quote is not in the user's latest message"},
	}
	for _, tc := range cases {
		_, err := (cancelPlan{}).Execute(tc.ctx, base)
		if err == nil || !strings.Contains(err.Error(), tc.want) {
			t.Errorf("%s: err = %v, want %q", tc.name, err, tc.want)
		}
	}
	short := cancelArgs(t, "user_abort", "user asked to stop", "stop")
	if _, err := (cancelPlan{}).Execute(cancelContext(cancelActiveTodos, []provider.Message{{Role: provider.RoleUser, Content: "please stop the task now"}}), short); err == nil || !strings.Contains(err.Error(), "at least 8 characters") {
		t.Errorf("short quote: err = %v, want the minimum-length refusal", err)
	}
	bad := cancelArgs(t, "user_abort", "", "stop the task")
	if _, err := (cancelPlan{}).Execute(cancelContext(cancelActiveTodos, []provider.Message{{Role: provider.RoleUser, Content: "please stop the task now"}}), bad); err == nil || !strings.Contains(err.Error(), "reason is required") {
		t.Errorf("empty reason: err = %v", err)
	}
}

func TestCancelPlanAcceptsAUserAbortOrATaskChange(t *testing.T) {
	ctx := cancelContext(cancelActiveTodos, []provider.Message{{Role: provider.RoleUser, Content: "please   stop\nthe task now"}})
	out, err := (cancelPlan{}).Execute(ctx, cancelArgs(t, "user_abort", "用户要求停止当前任务", "please stop the task"))
	if err != nil {
		t.Fatalf("user_abort: %v", err)
	}
	if !strings.HasPrefix(out, "Plan cancelled (user_abort): 用户要求停止当前任务") {
		t.Fatalf("output = %q", out)
	}
	if strings.HasPrefix(out, "error:") || strings.HasPrefix(out, "blocked:") {
		t.Fatalf("a successful cancellation reads as a failure: %q", out)
	}
	out, err = (cancelPlan{}).Execute(ctx, cancelArgs(t, "task_changed", "需求已变化", "stop the task"))
	if err != nil || !strings.HasPrefix(out, "Plan cancelled (task_changed): 需求已变化") {
		t.Fatalf("task_changed: output %q err %v", out, err)
	}
}

func TestCancelPlanIgnoresAFailedPlanUpdateAfterTheUserMessage(t *testing.T) {
	msgs := []provider.Message{
		{Role: provider.RoleUser, Content: "please stop the task now"},
		{Role: provider.RoleAssistant, ToolCalls: []provider.ToolCall{{ID: "t1", Name: "todo_write", Arguments: `{"todos":[{"content":"x","status":"in_progress"}]}`}}},
		{Role: provider.RoleTool, ToolCallID: "t1", Name: "todo_write", Content: "error: invalid todo"},
	}
	if _, err := (cancelPlan{}).Execute(cancelContext(cancelActiveTodos, msgs), cancelArgs(t, "user_abort", "user asked to stop", "stop the task")); err != nil {
		t.Fatalf("a failed todo_write after the user message must not block the cancellation: %v", err)
	}
}

func TestCancelPlanReplaysThePlanWhilePlanning(t *testing.T) {
	msgs := []provider.Message{
		{Role: provider.RoleAssistant, ToolCalls: []provider.ToolCall{{ID: "t1", Name: "todo_write", Arguments: `{"todos":[{"content":"Plan step","status":"in_progress"}]}`}}},
		{Role: provider.RoleTool, ToolCallID: "t1", Name: "todo_write", Content: "Todos updated"},
		{Role: provider.RoleUser, Content: "please stop this plan"},
	}
	ctx := tool.WithTranscriptReader(context.Background(), cancelTranscript(msgs))
	if out, err := (cancelPlan{}).Execute(ctx, cancelArgs(t, "user_abort", "user asked to stop", "stop this plan")); err != nil || !strings.HasPrefix(out, "Plan cancelled (user_abort)") {
		t.Fatalf("plan-mode cancellation: output %q err %v", out, err)
	}
	cancelled := append(msgs,
		provider.Message{Role: provider.RoleAssistant, ToolCalls: []provider.ToolCall{{ID: "c1", Name: "cancel_plan", Arguments: `{"cause":"user_abort","reason":"stop","quote":"stop this plan"}`}}},
		provider.Message{Role: provider.RoleTool, ToolCallID: "c1", Name: "cancel_plan", Content: "Plan cancelled (user_abort): stop"},
	)
	ctx = tool.WithTranscriptReader(context.Background(), cancelTranscript(cancelled))
	if _, err := (cancelPlan{}).Execute(ctx, cancelArgs(t, "user_abort", "user asked to stop", "stop this plan")); err == nil || !strings.Contains(err.Error(), "no unfinished plan") {
		t.Fatalf("a cancelled plan must not be cancellable again: %v", err)
	}
}

func TestCancelPlanRefusesAPlanUpdatedInTheSameTurn(t *testing.T) {
	ctx := evidence.WithPlanUpdatedInTurn(cancelContext(cancelActiveTodos, []provider.Message{{Role: provider.RoleUser, Content: "please stop the task now"}}))
	if _, err := (cancelPlan{}).Execute(ctx, cancelArgs(t, "user_abort", "user asked to stop", "stop the task")); err == nil || !strings.Contains(err.Error(), "changed after the user's latest message") {
		t.Fatalf("err = %v, want the same-turn plan update to block cancellation", err)
	}
}

func TestCancelPlanIgnoresHostAuthoredUserMessages(t *testing.T) {
	msgs := []provider.Message{
		{Role: provider.RoleUser, Content: "please stop the task now"},
		{Role: provider.RoleUser, Content: "tools are unavailable", HostAuthored: true},
	}
	if _, err := (cancelPlan{}).Execute(cancelContext(cancelActiveTodos, msgs), cancelArgs(t, "user_abort", "user asked to stop", "tools are unavailable")); err == nil || !strings.Contains(err.Error(), "quote is not in the user's latest message") {
		t.Fatalf("err = %v, a host-authored instruction must not authorize cancellation", err)
	}
}

func TestCancelPlanIgnoresSkippedPlanUpdates(t *testing.T) {
	msgs := []provider.Message{
		{Role: provider.RoleUser, Content: "please stop the task now"},
		{Role: provider.RoleAssistant, ToolCalls: []provider.ToolCall{{ID: "t1", Name: "todo_write", Arguments: `{"todos":[{"content":"x","status":"in_progress"}]}`}}},
		{Role: provider.RoleTool, ToolCallID: "t1", Name: "todo_write", Content: "cancelled: context cancelled before execution", ToolFailure: &provider.ToolFailure{Blocked: true}},
	}
	if _, err := (cancelPlan{}).Execute(cancelContext(cancelActiveTodos, msgs), cancelArgs(t, "user_abort", "user asked to stop", "stop the task")); err != nil {
		t.Fatalf("a skipped todo_write must not block the cancellation: %v", err)
	}
}
