package control

import (
	"errors"
	"fmt"

	"reasonix/internal/contract/config"
)

// CompactionSettings is the compaction trigger as configured and as the
// session is actually running under it.
type CompactionSettings struct {
	Ratio float64 `json:"ratio"`
	// ContextWindow is the window in force, zero when nobody declared one —
	// which is also what turns automatic maintenance off entirely.
	ContextWindow int `json:"context_window"`
	// Trigger is the boundary this session folds at, read from the agent
	// rather than recomputed here: two implementations of one rule is how the
	// number a user reads stops matching the one that fires.
	Trigger int    `json:"trigger"`
	Path    string `json:"path"`
}

// CompactionSettings reports the fold bounds for this session.
func (c *Controller) CompactionSettings() CompactionSettings {
	path := config.UserConfigPath()
	out := CompactionSettings{
		Ratio: c.CompactRatio(),
		Path:  path,
	}
	if c.executor != nil {
		out.ContextWindow = c.executor.ContextWindow()
		out.Trigger = c.executor.CompactTrigger()
	}
	return out
}

// The settings surface offers these bounds for the auto-compaction threshold:
// 30% to 90% of the model window. The config setter accepts any fraction of
// the window; this is the range a person is asked to choose inside.
const (
	CompactRatioMin = 0.30
	CompactRatioMax = 0.90
)

var ErrCompactRatioRange = errors.New("compact ratio must be between 30% and 90% of the window")

// SaveCompactRatio stores the auto-compaction threshold in the user config.
// The ratio is bound into the agent at assembly, so the caller rebuilds the
// runtime for the running session to pick it up.
func (c *Controller) SaveCompactRatio(ratio float64) error {
	if !(ratio >= CompactRatioMin && ratio <= CompactRatioMax) {
		return fmt.Errorf("%w: %v", ErrCompactRatioRange, ratio)
	}
	unlock := config.LockUserConfigEdits()
	defer unlock()
	path := config.UserConfigPath()
	cfg := config.LoadForEdit(path)
	if err := cfg.SetCompactRatio(ratio); err != nil {
		return err
	}
	return cfg.SaveTo(path)
}
