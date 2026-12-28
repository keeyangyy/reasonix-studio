package evidence

import "context"

type planUpdatedInTurnKey struct{}

// WithPlanUpdatedInTurn marks a tool call in a turn that already recorded a
// successful todo_write or complete_step after the user's latest message.
func WithPlanUpdatedInTurn(ctx context.Context) context.Context {
	return context.WithValue(ctx, planUpdatedInTurnKey{}, true)
}

// PlanUpdatedInTurn reports whether this turn already moved the task list.
func PlanUpdatedInTurn(ctx context.Context) bool {
	updated, _ := ctx.Value(planUpdatedInTurnKey{}).(bool)
	return updated
}
