package serve

import (
	"os"
	"path/filepath"
	"strings"
)

// expandUserHome expands a leading ~, ~/, or ~\ to the running machine's user
// home. The home is read on every call (os.UserHomeDir); no username or path
// is hardcoded, so another computer resolves its own home.
func expandUserHome(raw string) string {
	path := strings.TrimSpace(raw)
	if path == "" || (path != "~" && !strings.HasPrefix(path, "~/") && !strings.HasPrefix(path, `~\`)) {
		return path
	}
	home, err := os.UserHomeDir()
	if err != nil || strings.TrimSpace(home) == "" {
		return path
	}
	if path == "~" {
		return home
	}
	rest := strings.ReplaceAll(path[2:], `\`, string(filepath.Separator))
	return filepath.Join(home, rest)
}

// pathWithin reports whether target is root itself or below it, lexically.
func pathWithin(root, target string) bool {
	root, target = strings.TrimSpace(root), strings.TrimSpace(target)
	if root == "" || target == "" {
		return false
	}
	rel, err := filepath.Rel(filepath.Clean(root), filepath.Clean(target))
	if err != nil {
		return false
	}
	return rel == "." || filepath.IsLocal(rel)
}
