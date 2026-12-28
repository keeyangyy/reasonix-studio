package serve

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"slices"
	"testing"

	"reasonix/internal/base/testenv"
	"reasonix/internal/contract/config"
	"reasonix/internal/session/control"
)

const providerAccessConfig = `default_model = "axon/model-a"

[[providers]]
name = "axon"
kind = "openai"
base_url = "https://axon.invalid/v1"
models = ["model-a"]
default = "model-a"
api_key_env = "AXON_API_KEY"

[[providers]]
name = "axon-vision"
kind = "openai"
base_url = "https://axon-vision.invalid/v1"
models = ["model-v"]
default = "model-v"
api_key_env = "AXON_VISION_API_KEY"

[[providers]]
name = "ollama"
kind = "ollama"
base_url = "http://127.0.0.1:11434"
models = ["llama3"]
default = "llama3"
api_key_env = "OLLAMA_API_KEY"
`

// newProviderAccessServer is a kernel with three configured providers whose
// conversation runs on modelRef, plus the given desktop access declaration.
func newProviderAccessServer(t *testing.T, modelRef, label, access string) *Server {
	t.Helper()
	t.Setenv("REASONIX_HOME", testenv.TempDir(t))
	t.Setenv("REASONIX_CREDENTIALS_STORE", "file")
	path := config.UserConfigPath()
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(path, []byte(providerAccessConfig+access), 0o600); err != nil {
		t.Fatal(err)
	}
	bc := NewBroadcaster()
	ctrl := control.New(control.Options{Sink: bc, Label: label, ModelRef: modelRef, SessionDir: testenv.TempDir(t)})
	t.Cleanup(ctrl.Close)
	closeSharedCatalogsOnCleanup(t)
	s := New(ctrl, bc, config.ServeConfig{})
	s.AllowProviderEdit()
	return s
}

func servedProviders(t *testing.T, base, path string) []providerView {
	t.Helper()
	return readJSON[[]providerView](t, base, path)
}

func TestProvidersListFollowsProviderAccess(t *testing.T) {
	listed := "[desktop]\nprovider_access = [\"axon\"]\n"
	both := "[desktop]\nprovider_access = [\"axon\", \"axon-vision\"]\n"
	empty := "[desktop]\nprovider_access = []\n"
	cases := []struct {
		name     string
		modelRef string
		label    string
		access   string
		inUse    string
		want     []string
	}{
		{"no list declared", "axon/model-a", "model-a", "", "axon", []string{"axon", "axon-vision", "ollama"}},
		{"listed", "axon/model-a", "model-a", listed, "axon", []string{"axon"}},
		{"listed plus another", "axon/model-a", "model-a", both, "axon", []string{"axon", "axon-vision"}},
		{"current outside the list stays", "ollama/llama3", "llama3", listed, "ollama", []string{"axon", "ollama"}},
		{"explicit empty keeps current", "ollama/llama3", "llama3", empty, "ollama", []string{"ollama"}},
		{"explicit empty without current", "unconfigured", "", empty, "", []string{}},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			srv := httptest.NewServer(operatorHandler(newProviderAccessServer(t, tc.modelRef, tc.label, tc.access)))
			defer srv.Close()
			got := servedProviders(t, srv.URL, "/providers")
			names := make([]string, 0, len(got))
			for _, p := range got {
				names = append(names, p.Name)
				if p.InUse != (tc.inUse != "" && p.Name == tc.inUse) {
					t.Errorf("%s: inUse = %v, want only %q marked", p.Name, p.InUse, tc.inUse)
				}
			}
			if !slices.Equal(names, tc.want) {
				t.Fatalf("GET /providers = %v, want %v", names, tc.want)
			}
		})
	}
}

func TestProvidersScopeAllListsEveryConfiguredSource(t *testing.T) {
	srv := httptest.NewServer(operatorHandler(newProviderAccessServer(t, "axon/model-a", "model-a", "[desktop]\nprovider_access = [\"axon\"]\n")))
	defer srv.Close()
	got := servedProviders(t, srv.URL, "/providers?scope=all")
	names := make([]string, 0, len(got))
	for _, p := range got {
		names = append(names, p.Name)
	}
	if !slices.Equal(names, []string{"axon", "axon-vision", "ollama"}) {
		t.Fatalf("GET /providers?scope=all = %v, want every configured source", names)
	}
}

func TestSavingAProviderJoinsTheDeclaredAccessList(t *testing.T) {
	srv := httptest.NewServer(operatorHandler(newProviderAccessServer(t, "axon/model-a", "model-a", "[desktop]\nprovider_access = [\"axon\"]\n")))
	defer srv.Close()
	resp := postProvider(t, srv.URL, "/providers", `{"name":"relay","kind":"openai","baseUrl":"https://relay.invalid/v1","apiKey":"sk-fixture","models":["m1"],"default":"m1","authHeader":false,"noProxy":false,"effort":"","vision":[]}`)
	body, _ := readAllString(resp)
	resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		t.Fatalf("POST /providers = %d: %s", resp.StatusCode, body)
	}
	var listed bool
	for _, p := range servedProviders(t, srv.URL, "/providers") {
		if p.Name == "relay" {
			listed = true
		}
	}
	if !listed {
		t.Fatal("a saved provider is missing from the list it was saved into")
	}
	cfg, err := config.Load()
	if err != nil {
		t.Fatal(err)
	}
	if !slices.Contains(cfg.Desktop.ProviderAccess, "axon") || !slices.Contains(cfg.Desktop.ProviderAccess, "relay") {
		t.Fatalf("provider_access = %v, want axon and relay", cfg.Desktop.ProviderAccess)
	}
}

func TestInstallingAPresetJoinsTheDeclaredAccessList(t *testing.T) {
	presetID := ""
	for _, preset := range config.CuratedProviderPresets() {
		if len(preset.Entries) == 1 {
			presetID = preset.ID
			break
		}
	}
	if presetID == "" {
		t.Fatal("no single-entry curated preset to install")
	}
	srv := httptest.NewServer(operatorHandler(newProviderAccessServer(t, "axon/model-a", "model-a", "[desktop]\nprovider_access = [\"axon\"]\n")))
	defer srv.Close()
	resp := postProvider(t, srv.URL, "/providers/presets/install", `{"presetId":"`+presetID+`","apiKey":"sk-fixture"}`)
	body, _ := readAllString(resp)
	resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		t.Fatalf("install %s = %d: %s", presetID, resp.StatusCode, body)
	}
	var answer struct {
		Names []string `json:"names"`
	}
	if err := json.Unmarshal([]byte(body), &answer); err != nil || len(answer.Names) != 1 {
		t.Fatalf("install answer = %s, want one created name", body)
	}
	cfg, err := config.Load()
	if err != nil {
		t.Fatal(err)
	}
	if !slices.Contains(cfg.Desktop.ProviderAccess, answer.Names[0]) {
		t.Fatalf("provider_access = %v, want the installed %s", cfg.Desktop.ProviderAccess, answer.Names[0])
	}
}
