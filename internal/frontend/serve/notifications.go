package serve

import (
	"encoding/json"
	"net/http"

	"reasonix/internal/contract/config"
	"reasonix/internal/platform/notify"
)

// NotifyPrefs is what a window can be asked about the desktop notifications it
// sends on this machine's behalf. Enabled gates the system notification; Sound
// is a chime of its own and SoundStyle picks which chime. The others say which
// events either is for.
type NotifyPrefs struct {
	Enabled    bool   `json:"enabled"`
	TurnDone   bool   `json:"turnDone"`
	Approval   bool   `json:"approval"`
	Ask        bool   `json:"ask"`
	DiskLow    bool   `json:"diskLow"`
	Sound      bool   `json:"sound"`
	SoundStyle string `json:"soundStyle"`
}

const codeNotifyRejected = "notifications.rejected"

// registerNotifyRoutes is registered only where a window holds the sender. A
// kernel reached over the network would fire on its own machine rather than the
// watcher's, so it answers for no switch at all.
func (h *Hub) registerNotifyRoutes(mux *http.ServeMux) {
	if h.opts.Notifications == nil {
		return
	}
	mux.HandleFunc("GET /notifications", h.readNotifyPrefs)
	mux.HandleFunc("PUT /notifications", h.writeNotifyPrefs)
	mux.HandleFunc("POST /notifications/preview", h.previewNotificationSound)
}

func (h *Hub) readNotifyPrefs(w http.ResponseWriter, _ *http.Request) {
	writeJSON(w, h.NotifyPrefs())
}

// NotifyPrefs reads the durable answer rather than what the holder happens to
// carry: the file is what survives a launch, and the holder is a projection of
// it onto the sinks already running.
func (h *Hub) NotifyPrefs() NotifyPrefs {
	if h.opts.Notifications == nil {
		return NotifyPrefs{}
	}
	cfg := config.LoadForEdit(config.UserConfigPath()).Notifications
	return NotifyPrefs{Enabled: cfg.Enabled, TurnDone: cfg.TurnDone, Approval: cfg.ApprovalRequest, Ask: cfg.AskRequest, DiskLow: cfg.DiskLow, Sound: cfg.Sound, SoundStyle: config.NormalizeSoundStyle(cfg.SoundStyle)}
}

// SetNotifyPrefs persists the switches and hands the holder the same answer, so
// the runtimes already built deliver by them on their next event instead of at
// the next launch.
func (h *Hub) SetNotifyPrefs(next NotifyPrefs) (NotifyPrefs, error) {
	want := config.NotificationsConfig{
		Enabled:         next.Enabled,
		TurnDone:        next.TurnDone,
		ApprovalRequest: next.Approval,
		AskRequest:      next.Ask,
		DiskLow:         next.DiskLow,
		Sound:           next.Sound,
		SoundStyle:      config.NormalizeSoundStyle(next.SoundStyle),
	}
	path := config.UserConfigPath()
	edit := config.LoadForEdit(path)
	edit.Notifications = want
	if err := edit.SaveTo(path); err != nil {
		return NotifyPrefs{}, err
	}
	// The sinks already running act on it now rather than at the next launch:
	// that is what the switch says, so that is what it has to do.
	h.opts.Notifications.Store(want)
	return h.NotifyPrefs(), nil
}

func (h *Hub) writeNotifyPrefs(w http.ResponseWriter, r *http.Request) {
	var next NotifyPrefs
	if err := json.NewDecoder(r.Body).Decode(&next); err != nil {
		missingField(w, "enabled")
		return
	}
	got, err := h.SetNotifyPrefs(next)
	if err != nil {
		refuse(w, http.StatusInternalServerError, codeNotifyRejected, err.Error(), nil)
		return
	}
	writeJSON(w, got)
}

// previewNotificationSound plays the chosen chime once for the settings panel's
// preview button. It ignores the sound switch: a preview is an explicit ask.
func (h *Hub) previewNotificationSound(w http.ResponseWriter, r *http.Request) {
	var body struct {
		Style string `json:"style"`
	}
	if err := json.NewDecoder(http.MaxBytesReader(w, r.Body, 1<<10)).Decode(&body); err != nil {
		refuse(w, http.StatusBadRequest, "notifications.bad_body", "the request body could not be read", nil)
		return
	}
	if c, ok := h.opts.NotifySender.(notify.Chimer); ok {
		if err := c.Chime(config.NormalizeSoundStyle(body.Style)); err != nil {
			refuse(w, http.StatusInternalServerError, "notifications.preview_failed", "the preview sound could not play", nil)
			return
		}
	}
	writeJSON(w, map[string]bool{"ok": true})
}
