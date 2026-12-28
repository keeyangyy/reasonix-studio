package serve

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"net/url"
	"os"
	"path/filepath"
	"testing"

	"reasonix/internal/base/testenv"
	"reasonix/internal/contract/config"
)

type externalFileResp struct {
	Code            string `json:"code"`
	Path            string `json:"path"`
	Content         string `json:"content"`
	Revision        string `json:"revision"`
	ObservedVersion string `json:"observedVersion"`
	ReadOnly        bool   `json:"readOnly"`
	RealPath        string `json:"realPath"`
}

func getExternalFile(f *documentFixture, path string) (int, externalFileResp) {
	rec := httptest.NewRecorder()
	req := httptest.NewRequest(http.MethodGet, "/workspace/external-file?path="+url.QueryEscape(path), nil)
	f.srv.workspaceExternalFile(rec, req)
	var resp externalFileResp
	_ = json.Unmarshal(rec.Body.Bytes(), &resp)
	return rec.Code, resp
}

func writeTestFile(t *testing.T, path, content string) {
	t.Helper()
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(path, []byte(content), 0o600); err != nil {
		t.Fatal(err)
	}
}

func TestExternalFileRequiresLocalDesktopGrant(t *testing.T) {
	f := newDocumentFixture(t, false)
	code, resp := getExternalFile(f, filepath.Join(f.other, "notes", "guide.md"))
	if code != http.StatusForbidden || resp.Code != codeDocumentNoWindow {
		t.Fatalf("status %d code %q, want 403 %s", code, resp.Code, codeDocumentNoWindow)
	}
}

func TestExternalFileServesTextDocumentsReadOnly(t *testing.T) {
	f := newDocumentFixture(t, true)
	path := filepath.Join(f.other, "notes", "guide.md")
	code, resp := getExternalFile(f, path)
	if code != http.StatusOK || resp.Content != "x" || !resp.ReadOnly || resp.Path != path {
		t.Fatalf("status %d resp %+v, want 200 read-only guide.md", code, resp)
	}
	if resp.Revision == "" || resp.ObservedVersion == "" {
		t.Fatalf("resp missing revision/version: %+v", resp)
	}
	real, err := filepath.EvalSymlinks(path)
	if err != nil {
		t.Fatal(err)
	}
	if resp.RealPath != filepath.ToSlash(real) {
		t.Fatalf("realPath %q, want %q", resp.RealPath, filepath.ToSlash(real))
	}

	fakeHome := testenv.TempDir(t)
	writeTestFile(t, filepath.Join(fakeHome, "docs", "home.md"), "home note")
	t.Setenv("HOME", fakeHome)
	t.Setenv("USERPROFILE", fakeHome)
	code, resp = getExternalFile(f, "~/docs/home.md")
	if code != http.StatusOK || resp.Content != "home note" || !resp.ReadOnly || resp.Path != "~/docs/home.md" {
		t.Fatalf("~ path: status %d resp %+v", code, resp)
	}
	homeReal, err := filepath.EvalSymlinks(filepath.Join(fakeHome, "docs", "home.md"))
	if err != nil {
		t.Fatal(err)
	}
	if resp.RealPath != filepath.ToSlash(homeReal) {
		t.Fatalf("~ realPath %q, want %q", resp.RealPath, filepath.ToSlash(homeReal))
	}
}

func TestExternalFileRefusesInvalidOrProtectedPaths(t *testing.T) {
	f := newDocumentFixture(t, true)
	fakeHome := testenv.TempDir(t)
	t.Setenv("HOME", fakeHome)
	t.Setenv("USERPROFILE", fakeHome)
	writeTestFile(t, filepath.Join(fakeHome, ".ssh", "key.md"), "secret")
	writeTestFile(t, filepath.Join(f.other, "notes", "data.json"), "{}")
	writeTestFile(t, filepath.Join(f.other, "notes", "big.md"), string(make([]byte, maxWorkspaceFile+1)))
	if cfgHome := (config.Roots{}).Home(); cfgHome != "" && cfgHome != "." {
		writeTestFile(t, filepath.Join(cfgHome, "private.md"), "secret")
	}

	cases := []struct {
		path string
		code int
		why  string
	}{
		{"docs/relative.md", http.StatusBadRequest, "workspace.path_outside_tree"},
		{filepath.Join(f.other, "notes"), http.StatusBadRequest, "workspace.file_unreadable"},
		{filepath.Join(f.other, "notes", "data.json"), http.StatusBadRequest, "workspace.file_unreadable"},
		{filepath.Join(f.other, "notes", "big.md"), http.StatusBadRequest, "workspace.file_unreadable"},
		{filepath.Join(f.other, "notes", "missing.md"), http.StatusNotFound, "workspace.file_missing"},
		{filepath.Join(f.other, "notes", "guide.md", "child.md"), http.StatusNotFound, "workspace.file_missing"},
		{"~/.ssh/key.md", http.StatusForbidden, "workspace.preview_denied"},
	}
	if cfgHome := (config.Roots{}).Home(); cfgHome != "" && cfgHome != "." {
		cases = append(cases, struct {
			path string
			code int
			why  string
		}{filepath.Join(cfgHome, "private.md"), http.StatusForbidden, "workspace.preview_denied"})
	}
	for _, tc := range cases {
		code, resp := getExternalFile(f, tc.path)
		if code != tc.code || resp.Code != tc.why {
			t.Errorf("%s: status %d code %q, want %d %s", tc.path, code, resp.Code, tc.code, tc.why)
		}
	}
}

func TestExternalFileRefusesAProtectedDirectoryInAnotherCase(t *testing.T) {
	f := newDocumentFixture(t, true)
	fakeHome := testenv.TempDir(t)
	t.Setenv("HOME", fakeHome)
	t.Setenv("USERPROFILE", fakeHome)
	writeTestFile(t, filepath.Join(fakeHome, ".ssh", "key.md"), "secret")
	if err := os.Mkdir(filepath.Join(fakeHome, "probe"), 0o755); err != nil {
		t.Fatal(err)
	}
	if _, err := os.Stat(filepath.Join(fakeHome, "PROBE")); err != nil {
		t.Skip("this volume is case-sensitive")
	}
	code, resp := getExternalFile(f, filepath.Join(fakeHome, ".SSH", "key.md"))
	if code != http.StatusForbidden || resp.Code != "workspace.preview_denied" {
		t.Fatalf("status %d code %q, want 403 workspace.preview_denied", code, resp.Code)
	}
}

func TestExpandUserHomeUsesTheRunningUsersHome(t *testing.T) {
	home := testenv.TempDir(t)
	t.Setenv("HOME", home)
	t.Setenv("USERPROFILE", home)
	for in, want := range map[string]string{
		"~":           home,
		"~/docs/a.md": filepath.Join(home, "docs", "a.md"),
		`~\docs\b.md`: filepath.Join(home, "docs", "b.md"),
		"~other/x":    "~other/x",
		"/abs/x":      "/abs/x",
	} {
		if got := expandUserHome(in); got != want {
			t.Errorf("expandUserHome(%q) = %q, want %q", in, got, want)
		}
	}
}
