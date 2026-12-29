// compaction_settings.go — the compaction trigger as HTTP: what it is set to,
// and what the session is actually running under.
package serve

import (
	"errors"
	"net/http"

	"reasonix/internal/session/control"
	"reasonix/internal/state/sessionstore"
)

func (s *Server) registerCompactionRoutes(mux *http.ServeMux) {
	mux.HandleFunc("GET /compaction", s.compactionSettings)
	mux.HandleFunc("POST /compaction", s.saveCompactionRatio)
	mux.HandleFunc("GET /compaction/latest", s.latestCompaction)
}

func (s *Server) compactionSettings(w http.ResponseWriter, _ *http.Request) {
	writeJSON(w, s.ctl().CompactionSettings())
}

// saveCompactionRatio persists the auto-compaction threshold and rebuilds the
// runtime so the running session picks it up. Mid-turn the write still lands:
// the ratio then applies once the running work finishes.
func (s *Server) saveCompactionRatio(w http.ResponseWriter, r *http.Request) {
	var body struct {
		Ratio float64 `json:"ratio"`
	}
	if !decodeBody(w, r, &body) {
		return
	}
	if err := s.ctl().SaveCompactRatio(body.Ratio); err != nil {
		if errors.Is(err, control.ErrCompactRatioRange) {
			refuse(w, http.StatusBadRequest, "compaction.ratio_out_of_range", err.Error(), nil)
			return
		}
		saveFailed(w, http.StatusInternalServerError, "compaction.save_failed", err)
		return
	}
	if err := s.rebuildInPlace(r.Context()); err != nil {
		if isSwitchBusy(err) {
			busy(w, "compaction.ratio_after_this_turn", "the ratio was saved; it applies once the running work finishes", nil)
			return
		}
		rebuildFailed(w, err)
		return
	}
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
