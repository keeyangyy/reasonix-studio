package serve

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync"
	"testing"

	"reasonix/internal/base/testenv"
	"reasonix/internal/contract/config"
	"reasonix/internal/platform/notify"
)

type sentLog struct {
	mu   sync.Mutex
	sent []notify.Message
}

func (s *sentLog) Send(m notify.Message) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.sent = append(s.sent, m)
	return nil
}

func notifyServer(t *testing.T, sender notify.Sender) (*httptest.Server, *Hub) {
	t.Helper()
	t.Setenv("REASONIX_HOME", testenv.TempDir(t))
	h := NewHub(HubOptions{Notifications: notify.NewSettings(config.NotificationsConfig{}), NotifySender: sender})
	srv := httptest.NewServer(operatorHandler(h))
	t.Cleanup(srv.Close)
	return srv, h
}

func TestSoundIsOffByDefaultAndRoundTripsIndependentlyOfTheToast(t *testing.T) {
	_, h := notifyServer(t, &sentLog{})
	if h.NotifyPrefs().Sound {
		t.Fatal("an install that never wrote the key must not make a sound")
	}
	got, err := h.SetNotifyPrefs(NotifyPrefs{Sound: true, TurnDone: true})
	if err != nil || !got.Sound || got.Enabled {
		t.Fatalf("set sound only: %+v %v", got, err)
	}
	if again := h.NotifyPrefs(); !again.Sound || again.Enabled {
		t.Fatalf("durable read: %+v", again)
	}
}

// Saving the switches rewrites the whole notifications table, so a switch the
// prefs do not carry would be reset to off by the first save from any window.
func TestDiskLowPrefsRoundTripAndDefaultOn(t *testing.T) {
	srv, h := notifyServer(t, &sentLog{})
	if !h.NotifyPrefs().DiskLow {
		t.Error("an install that never wrote the key should default to on")
	}
	got, err := h.SetNotifyPrefs(NotifyPrefs{Enabled: true, TurnDone: true, DiskLow: true})
	if err != nil || !got.DiskLow {
		t.Fatalf("keep on across a save that changed something else: %+v %v", got, err)
	}
	got, err = h.SetNotifyPrefs(NotifyPrefs{Enabled: true})
	if err != nil || got.DiskLow {
		t.Fatalf("set off: %+v %v", got, err)
	}
	resp, err := http.Get(srv.URL + "/notifications")
	if err != nil {
		t.Fatal(err)
	}
	defer resp.Body.Close()
	var read NotifyPrefs
	if err := json.NewDecoder(resp.Body).Decode(&read); err != nil || read.DiskLow || !read.Enabled {
		t.Errorf("read %+v %v", read, err)
	}
}

type chimeLog struct {
	sentLog
	mu     sync.Mutex
	styles []string
}

func (s *chimeLog) Chime(style string) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.styles = append(s.styles, style)
	return nil
}

func TestSoundStyleRoundTripsAndDefaultsToSystem(t *testing.T) {
	_, h := notifyServer(t, &chimeLog{})
	if got := h.NotifyPrefs().SoundStyle; got != "system" {
		t.Fatalf("default sound style = %q, want system", got)
	}
	got, err := h.SetNotifyPrefs(NotifyPrefs{Sound: true, SoundStyle: "positive"})
	if err != nil || got.SoundStyle != "positive" {
		t.Fatalf("set sound style: %+v %v", got, err)
	}
	if again := h.NotifyPrefs(); again.SoundStyle != "positive" {
		t.Fatalf("durable sound style = %q, want positive", again.SoundStyle)
	}
	got, err = h.SetNotifyPrefs(NotifyPrefs{Sound: true, SoundStyle: "nonsense"})
	if err != nil || got.SoundStyle != "system" {
		t.Fatalf("unknown sound style should fall back to system: %+v %v", got, err)
	}
}

func TestPreviewPlaysTheRequestedChime(t *testing.T) {
	sender := &chimeLog{}
	srv, _ := notifyServer(t, sender)
	post := func(body string) int {
		t.Helper()
		resp, err := http.Post(srv.URL+"/notifications/preview", "application/json", strings.NewReader(body))
		if err != nil {
			t.Fatal(err)
		}
		defer resp.Body.Close()
		return resp.StatusCode
	}
	if status := post(`{"style":"correct"}`); status != http.StatusOK {
		t.Fatalf("preview status = %d, want 200", status)
	}
	if status := post(`{"style":"unknown"}`); status != http.StatusOK {
		t.Fatalf("unknown preview status = %d, want 200", status)
	}
	if len(sender.styles) != 2 || sender.styles[0] != "correct" || sender.styles[1] != "system" {
		t.Fatalf("preview styles = %v, want [correct system]", sender.styles)
	}
}
