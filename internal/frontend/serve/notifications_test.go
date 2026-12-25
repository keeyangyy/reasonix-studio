package serve

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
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

func (s *sentLog) count() int {
	s.mu.Lock()
	defer s.mu.Unlock()
	return len(s.sent)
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
