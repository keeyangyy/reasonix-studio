package serve

import (
	"encoding/json"
	"errors"
	"net/http"
	"net/http/httptest"
	"testing"

	"reasonix/internal/contract/config"
	"reasonix/internal/session/control"
)

func conflictCodeOf(t *testing.T, resp *http.Response) string {
	t.Helper()
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusConflict {
		t.Fatalf("status = %d, want 409", resp.StatusCode)
	}
	var got struct {
		Code string `json:"code"`
	}
	if err := json.NewDecoder(resp.Body).Decode(&got); err != nil {
		t.Fatal(err)
	}
	return got.Code
}

// The write is on disk by the time the rebuild is refused, so a runtime that
// still has work is a save that applies later, not a malfunction: every route
// that saves then rebuilds must answer with that identity.
func TestSavesWhileBusyReportSavedNotFailed(t *testing.T) {
	for _, tc := range []struct{ name, path, body string }{
		{"shell", "/shell", `{"prefer":"","path":""}`},
		{"roles", "/roles", `{"role":"planner","ref":""}`},
	} {
		t.Run(tc.name, func(t *testing.T) {
			srv := newRichProviderServerAs(t, func(c control.SessionAPI) control.SessionAPI { return midTurn{c} })
			if got := conflictCodeOf(t, postProvider(t, srv.URL, tc.path, tc.body)); got != "runtime.saved_while_running" {
				t.Fatalf("code = %q, want runtime.saved_while_running", got)
			}
		})
	}
}

func TestRebuildFailedKeepsGenuineFailuresDistinct(t *testing.T) {
	rec := httptest.NewRecorder()
	rebuildFailed(rec, errors.New("boom"))
	if got := conflictCodeOf(t, rec.Result()); got != "runtime.rebuild_failed" {
		t.Fatalf("code = %q, want runtime.rebuild_failed", got)
	}
}

func TestSaveCompactionRatioPersistsAndAnswersWithFreshBounds(t *testing.T) {
	srv := newRichProviderServer(t)

	resp := postProvider(t, srv.URL, "/compaction", `{"ratio":0.7}`)
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		b, _ := readAllString(resp)
		t.Fatalf("POST /compaction = %d: %s", resp.StatusCode, b)
	}
	var got control.CompactionSettings
	if err := json.NewDecoder(resp.Body).Decode(&got); err != nil {
		t.Fatal(err)
	}
	if got.Ratio != 0.7 {
		t.Fatalf("ratio = %v, want 0.7", got.Ratio)
	}
	if v := config.LoadForEdit(config.UserConfigPath()).Agent.CompactRatio; v != 0.7 {
		t.Fatalf("stored compact_ratio = %v, want 0.7", v)
	}
}

func TestSaveCompactionRatioRefusesOutOfRange(t *testing.T) {
	srv := newRichProviderServer(t)

	for _, body := range []string{`{"ratio":0.2}`, `{"ratio":0.95}`, `{}`} {
		resp := postProvider(t, srv.URL, "/compaction", body)
		resp.Body.Close()
		if resp.StatusCode != http.StatusBadRequest {
			t.Fatalf("POST /compaction %s = %d, want 400", body, resp.StatusCode)
		}
	}
}

func TestSaveCompactionRatioMidTurnSaysItAppliesAfterTheTurn(t *testing.T) {
	srv := newRichProviderServerAs(t, func(c control.SessionAPI) control.SessionAPI { return midTurn{c} })

	resp := postProvider(t, srv.URL, "/compaction", `{"ratio":0.7}`)
	if got := conflictCodeOf(t, resp); got != "compaction.ratio_after_this_turn" {
		t.Fatalf("code = %q, want compaction.ratio_after_this_turn", got)
	}
	if v := config.LoadForEdit(config.UserConfigPath()).Agent.CompactRatio; v != 0.7 {
		t.Fatalf("stored compact_ratio = %v, want 0.7", v)
	}
}
