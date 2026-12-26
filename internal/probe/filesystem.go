package probe

import (
	"os"
	"path/filepath"
	"strings"

	"tooldex/internal/model"
)

// scopeForPath classifies a location as user-global or system-global.
func scopeForPath(home, path string) string {
	path = filepath.Clean(path)
	home = filepath.Clean(home)
	if home != "" && home != "." && isWithin(path, home) {
		return model.ScopeUser
	}
	return model.ScopeSystem
}

func isWithin(path, root string) bool {
	rel, err := filepath.Rel(root, path)
	if err != nil {
		return false
	}
	return rel == "." || (rel != ".." && !strings.HasPrefix(rel, ".."+string(filepath.Separator)))
}

func canonicalPath(path string) string {
	if resolved, err := filepath.EvalSymlinks(path); err == nil {
		return filepath.Clean(resolved)
	}
	if abs, err := filepath.Abs(path); err == nil {
		return filepath.Clean(abs)
	}
	return filepath.Clean(path)
}

func isExecutableFile(path string) bool {
	info, err := os.Stat(path)
	return err == nil && info.Mode().IsRegular() && info.Mode().Perm()&0o111 != 0
}

func exists(path string) bool {
	_, err := os.Stat(path)
	return err == nil
}

func isDir(path string) bool {
	info, err := os.Stat(path)
	return err == nil && info.IsDir()
}
