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
	s.retireWG.Add(1)
	go func() {
		defer s.retireWG.Done()
		defer func() {
			if r := recover(); r != nil {
				slog.Error("serve: closing the replaced controller panicked", "panic", r)
			}
		}()
		c.Close()
	}()
}

// waitRetired blocks until every replaced controller finished closing.
func (s *Server) waitRetired() { s.retireWG.Wait() }
