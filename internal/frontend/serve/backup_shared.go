package serve

import (
	"encoding/json"
	"errors"
	"net/http"
	"strings"

	"reasonix/internal/ext/configbackup"
	"reasonix/internal/platform/account"
)

// One planner per process: the machine being restored is one machine, however
// many panes are looking at it.
var backupPlanner = configbackup.NewPlanner()

// applyBackupPlan writes what the person chose. Consent is checked by the
// kernel against the machine as it is now; this handler only carries the answer.
func (s *Server) applyBackupPlan(w http.ResponseWriter, r *http.Request) {
	var req configbackup.ApplyRequest
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		badBody(w)
		return
	}
	if strings.TrimSpace(req.PlanID) == "" {
		missingField(w, "planId")
		return
	}
	res, err := backupPlanner.Apply(req)
	if err != nil {
		refuseBackup(w, err)
		return
	}
	out := map[string]any{"applied": res.Applied, "plugins": res.Plugins, "failed": res.Failed}
	if len(res.Applied) > 0 {
		if err := s.reloadExtensions(r.Context()); err != nil {
			out["reloadError"] = err.Error()
		}
	}
	writeJSON(w, out)
}

// refuseBackup projects the class the kernel and the account client already
// decided. Anything neither names is the accounts service failing, which is a
// dependency answer, never a claim that the request was wrong.
func refuseBackup(w http.ResponseWriter, err error) {
	var consent *configbackup.ConsentError
	switch {
	case errors.As(err, &consent):
		refuse(w, http.StatusConflict, "backup.consent_required", err.Error(), map[string]any{"ids": consent.IDs})
	case errors.Is(err, account.ErrUnauthorized):
		refuse(w, http.StatusUnauthorized, "backup.signed_out", "sign in to use backups", nil)
	case errors.Is(err, configbackup.ErrWeakPassphrase):
		refuse(w, http.StatusBadRequest, "backup.weak_passphrase", err.Error(),
			map[string]any{"min": configbackup.MinPassphraseRunes})
	case errors.Is(err, configbackup.ErrNoCategories), errors.Is(err, configbackup.ErrUnknownCategory):
		refuse(w, http.StatusBadRequest, "backup.bad_categories", err.Error(), nil)
	case errors.Is(err, configbackup.ErrCannotDecrypt):
		refuse(w, http.StatusUnprocessableEntity, "backup.cannot_decrypt", err.Error(), nil)
	case errors.Is(err, configbackup.ErrUnsupportedFormat):
		refuse(w, http.StatusUnprocessableEntity, "backup.unsupported_format", err.Error(), nil)
	case errors.Is(err, configbackup.ErrMalformed):
		refuse(w, http.StatusUnprocessableEntity, "backup.malformed", err.Error(), nil)
	case errors.Is(err, configbackup.ErrTooLarge), errors.Is(err, account.ErrBackupTooLarge):
		refuse(w, http.StatusRequestEntityTooLarge, "backup.too_large", err.Error(), nil)
	case errors.Is(err, configbackup.ErrPlanExpired):
		refuse(w, http.StatusGone, "backup.plan_expired", err.Error(), nil)
	case errors.Is(err, configbackup.ErrUnknownItem):
		refuse(w, http.StatusBadRequest, "backup.unknown_item", err.Error(), nil)
	case errors.Is(err, account.ErrBackupNotFound):
		refuse(w, http.StatusNotFound, "backup.not_found", err.Error(), nil)
	case errors.Is(err, account.ErrBackupLimit):
		refuse(w, http.StatusConflict, "backup.limit_reached", err.Error(), nil)
	default:
		refuse(w, http.StatusBadGateway, "backup.cloud_unavailable", err.Error(), map[string]any{"detail": err.Error()})
	}
}
