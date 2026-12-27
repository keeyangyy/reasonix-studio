// compaction_settings.go — the compaction trigger as HTTP: what it is set to,
// and what the session is actually running under.
package serve

import (
	"net/http"

	"reasonix/internal/state/sessionstore"
)

func (s *Server) registerCompactionRoutes(mux *http.ServeMux) {
	mux.HandleFunc("GET /compaction", s.compactionSettings)
	mux.HandleFunc("GET /compaction/latest", s.latestCompaction)
}

func (s *Server) compactionSettings(w http.ResponseWriter, _ *http.Request) {
	writeJSON(w, s.ctl().CompactionSettings())
}

// latestCompaction answers the last completed fold recorded beside the session
// so a reopened transcript can rebuild its compression card. Null when the
// session has no recorded compaction yet or the covered prefix was rewritten.
func (s *Server) latestCompaction(w http.ResponseWriter, _ *http.Request) {
	ctrl := s.ctl()
	rec, err := sessionstore.ReadLatestCompaction(ctrl.SessionPath())
	if err != nil {
		refuse(w, http.StatusInternalServerError, "compaction.read_failed", "the latest compaction record could not be read", nil)
		return
	}
	if rec != nil && rec.CoveredCount > 0 && rec.CoveredPrefixHash != "" {
		history := ctrl.History()
		if len(history) < rec.CoveredCount || sessionstore.CoveredPrefixHash(history, rec.CoveredCount) != rec.CoveredPrefixHash {
			rec = nil
		}
	}
	writeJSON(w, rec)
}
