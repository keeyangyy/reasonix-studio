package serve

import (
	"log/slog"

	"reasonix/internal/session/control"
)

// retireController tears down a replaced controller off the switch path: Close
// waits on background jobs (up to 15s) and fires SessionEnd, neither of which
// the conversation now being served waits on. Shutdown paths call waitRetired
// so process exit does not cut a teardown short.
func (s *Server) retireController(c control.SessionAPI) {
	if c == nil {
		return
	}
	s.retire(c.Close)
}

// retire runs one replaced controller's teardown in the background, tracked so
// waitRetired drains it.
func (s *Server) retire(fn func()) {
	if fn == nil {
		return
	}
	s.retireWG.Go(func() {
		defer func() {
			if r := recover(); r != nil {
				slog.Error("serve: retiring the replaced controller panicked", "panic", r)
			}
		}()
		fn()
	})
}

// sealController refuses new work on a replaced controller synchronously, so an
// in-flight save is turned away the moment the switch returns.
func sealController(c control.SessionAPI) {
	if sealer, ok := c.(interface{ Seal() }); ok {
		sealer.Seal()
	}
}

// waitRetired blocks until every replaced controller finished closing.
func (s *Server) waitRetired() { s.retireWG.Wait() }
