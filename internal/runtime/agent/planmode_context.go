package agent

import (
	"context"

	"reasonix/internal/contract/planmode"
)

// preservePlanMode keeps a plan-mode value already stamped on ctx (the sampling
// snapshot) and reads the live phase only when none is present.
func preservePlanMode(ctx context.Context, active bool) context.Context {
	if _, ok := planmode.ActiveFrom(ctx); ok {
		return ctx
	}
	return planmode.WithActive(ctx, active)
}
