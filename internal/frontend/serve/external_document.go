package serve

import (
	"errors"
	"fmt"
	"io"
	"io/fs"
	"net/http"
	"os"
	"path/filepath"
	"strings"
	"syscall"

	"reasonix/internal/contract/config"
)

// externalTextDocuments are the document types the workbench reads read-only
// from outside the workspace. Binary documents still go through the system
// opener (open-document).
var externalTextDocuments = map[string]bool{
	".md": true, ".markdown": true, ".mdx": true, ".txt": true, ".log": true,
}

// sensitiveDocumentPath refuses credential and configuration stores that may
// live under the user's home.
func sensitiveDocumentPath(real string) bool {
	var roots []string
	if home, err := os.UserHomeDir(); err == nil && home != "" {
		for _, name := range []string{".ssh", ".aws", ".gnupg"} {
			roots = append(roots, filepath.Join(home, name))
		}
	}
	cfg := config.Roots{}
	roots = append(roots, cfg.Home())
	if p := cfg.UserCredentialsPath(); p != "" {
		roots = append(roots, filepath.Dir(p))
	}
	if p := config.UserConfigPath(); p != "" {
		roots = append(roots, filepath.Dir(p))
	}
	for _, root := range roots {
		if root == "" || root == "." {
			continue
		}
		if pathWithin(root, real) {
			return true
		}
		if resolved, err := filepath.EvalSymlinks(root); err == nil && pathWithin(resolved, real) {
			return true
		}
		// A case-insensitive volume can spell the same directory with other
		// letters (~/.SSH/notes.md); compare the directory itself with each
		// ancestor of the resolved file, never just their spellings.
		if info, err := os.Stat(root); err == nil && ancestorMatches(info, real) {
			return true
		}
	}
	return false
}

// ancestorMatches reports whether dir is path itself or one of its ancestors,
// compared by file identity so a different spelling on a case-insensitive
// volume still matches.
func ancestorMatches(dir os.FileInfo, path string) bool {
	for at := filepath.Clean(path); ; {
		if info, err := os.Stat(at); err == nil && os.SameFile(dir, info) {
			return true
		}
		parent := filepath.Dir(at)
		if parent == at {
			return false
		}
		at = parent
	}
}

// workspaceExternalFile serves one text document outside the workspace to the
// workbench read-only. It only runs for the local desktop window and only for
// the document types Studio already reads as text; nothing is written.
func (s *Server) workspaceExternalFile(w http.ResponseWriter, r *http.Request) {
	if !s.grants.at(r).localDesktop {
		refuse(w, http.StatusForbidden, codeDocumentNoWindow, "this kernel has no window to open a document from", nil)
		return
	}
	raw := strings.TrimSpace(r.URL.Query().Get("path"))
	if raw == "" {
		refuse(w, http.StatusBadRequest, "request.bad_body", "path is required", nil)
		return
	}
	expanded := expandUserHome(raw)
	if !filepath.IsAbs(expanded) {
		refuse(w, http.StatusBadRequest, "workspace.path_outside_tree", "path must be absolute or start with ~", nil)
		return
	}
	real, err := filepath.EvalSymlinks(filepath.Clean(expanded))
	if errors.Is(err, fs.ErrNotExist) || errors.Is(err, syscall.ENOTDIR) {
		refuse(w, http.StatusNotFound, "workspace.file_missing", "the file does not exist", nil)
		return
	}
	if err != nil {
		refuse(w, http.StatusForbidden, "workspace.preview_denied", err.Error(), nil)
		return
	}
	if sensitiveDocumentPath(real) {
		refuse(w, http.StatusForbidden, "workspace.preview_denied", "this location is not readable here", nil)
		return
	}
	// Refuse a path that is not a regular file before opening it: opening a FIFO
	// waits for a writer, and a directory is never a document. The descriptor is
	// checked again below because the pathname may change between the two.
	if named, err := os.Stat(real); err != nil {
		refuseOpen(w, err)
		return
	} else if !named.Mode().IsRegular() {
		refuse(w, http.StatusBadRequest, "workspace.file_unreadable", "only a file can be opened", nil)
		return
	}
	f, err := os.Open(real)
	if err != nil {
		refuseOpen(w, err)
		return
	}
	defer f.Close()
	info, err := f.Stat()
	if err != nil {
		refuseOpen(w, err)
		return
	}
	if !info.Mode().IsRegular() {
		refuse(w, http.StatusBadRequest, "workspace.file_unreadable", "only a file can be opened", nil)
		return
	}
	if !externalTextDocuments[strings.ToLower(filepath.Ext(real))] {
		refuse(w, http.StatusBadRequest, "workspace.file_unreadable", "this type of file is not opened here", nil)
		return
	}
	if info.Size() > maxWorkspaceFile {
		refuse(w, http.StatusBadRequest, "workspace.file_unreadable", "the file is too large to preview", nil)
		return
	}
	data, err := io.ReadAll(io.LimitReader(f, maxWorkspaceFile+1))
	if err != nil {
		refuse(w, http.StatusInternalServerError, "workspace.file_failed", err.Error(), nil)
		return
	}
	if len(data) > maxWorkspaceFile {
		refuse(w, http.StatusBadRequest, "workspace.file_unreadable", "the file is too large to preview", nil)
		return
	}
	writeJSON(w, workspaceFile{
		Path:            raw,
		Content:         string(data),
		Revision:        fileRevision(data),
		ObservedVersion: fmt.Sprintf("%d-%d", info.Size(), info.ModTime().UnixNano()),
		ReadOnly:        true,
		RealPath:        filepath.ToSlash(real),
	})
}
