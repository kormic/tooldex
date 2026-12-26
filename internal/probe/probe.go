package probe

import (
	"context"
	"encoding/json"
	"os"
	"path/filepath"
	"regexp"
	"strings"
	"time"

	"tooldex/internal/model"
)

// Env is the injectable environment every probe receives.
type Env struct {
	Home          string
	Getenv        func(string) string
	Runner        Runner
	PathDirs      []string
	IncludeSystem bool
}

// Result is the outcome of one probe. Notes carry non-fatal gaps; any note
// downgrades a complete probe to partial so a future history feature knows the
// evidence was incomplete.
type Result struct {
	Installations []model.Installation
	Status        string
	Error         string
	Notes         []string
}

func (e *Env) getenv(key string) string {
	if e.Getenv != nil {
		return e.Getenv(key)
	}
	return os.Getenv(key)
}

func (e *Env) xdgDataHome() string {
	if v := e.getenv("XDG_DATA_HOME"); filepath.IsAbs(v) {
		return filepath.Clean(v)
	}
	return filepath.Join(e.Home, ".local", "share")
}

func (e *Env) xdgConfigHome() string {
	if v := e.getenv("XDG_CONFIG_HOME"); filepath.IsAbs(v) {
		return filepath.Clean(v)
	}
	return filepath.Join(e.Home, ".config")
}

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

// packageJSON is the subset of package.json ToolDex needs.
type packageJSON struct {
	Name    string          `json:"name"`
	Version string          `json:"version"`
	Bin     json.RawMessage `json:"bin"`
}

func readPackageJSON(dir string) (packageJSON, error) {
	var pkg packageJSON
	data, err := os.ReadFile(filepath.Join(dir, "package.json"))
	if err != nil {
		return pkg, err
	}
	if err := json.Unmarshal(data, &pkg); err != nil {
		return pkg, err
	}
	return pkg, nil
}

// nodePackageRoot finds the package directory from a path inside node_modules,
// for example .../node_modules/@angular/cli/bin/ng.js.
func nodePackageRoot(path string) (string, bool) {
	parts := strings.Split(filepath.ToSlash(path), "/")
	last := -1
	for i, part := range parts {
		if part == "node_modules" {
			last = i
		}
	}
	if last < 0 || last+1 >= len(parts) {
		return "", false
	}
	nameParts := 1
	if strings.HasPrefix(parts[last+1], "@") && last+2 < len(parts) {
		nameParts = 2
	}
	end := last + 1 + nameParts
	if end > len(parts) {
		return "", false
	}
	rootSlash := strings.Join(parts[:end], "/")
	if !strings.HasPrefix(rootSlash, "/") {
		rootSlash = "/" + rootSlash
	}
	// Rebuild with the host separator. Linux paths are the supported target,
	// but filepath.FromSlash keeps this portable for future Unix targets.
	return filepath.Clean(filepath.FromSlash(rootSlash)), true
}

// extractVersion finds a version-like value using pattern. Group 1 is used
// when present, otherwise the whole match.
func extractVersion(output string, pattern *regexp.Regexp) string {
	if pattern == nil {
		return ""
	}
	m := pattern.FindStringSubmatch(output)
	if len(m) == 0 {
		return ""
	}
	v := m[0]
	if len(m) > 1 {
		v = m[1]
	}
	v = strings.TrimSpace(v)
	v = strings.TrimLeft(v, "vV")
	v = strings.Trim(v, "()[],;")
	// Keep only a sane leading version-ish token if a pattern accidentally
	// captured trailing prose.
	if i := strings.IndexAny(v, " \t\r\n"); i >= 0 {
		v = v[:i]
	}
	return v
}

// runVersion executes a catalog-declared version command with a hard timeout.
// Failure returns an empty version; a missing version never invalidates a
// detected installation.
func runVersion(ctx context.Context, env *Env, binaryPath string, args []string, pattern *regexp.Regexp, timeoutMS int) string {
	if len(args) == 0 {
		return ""
	}
	timeout := 2500 * time.Millisecond
	if timeoutMS > 0 {
		timeout = time.Duration(timeoutMS) * time.Millisecond
	}
	res := env.Runner.Run(ctx, Command{
		Path:    binaryPath,
		Args:    args,
		Timeout: timeout,
	})
	if res.TimedOut || res.Err != nil {
		return ""
	}
	return extractVersion(res.Output(), pattern)
}

// addNote appends a unique non-fatal note.
func (r *Result) addNote(note string) {
	if note == "" {
		return
	}
	for _, n := range r.Notes {
		if n == note {
			return
		}
	}
	r.Notes = append(r.Notes, note)
}

// finish applies the status rule: any note or recovered error on a probe that
// otherwise ran means partial evidence.
func (r *Result) finish() Result {
	if r.Status == "" {
		if len(r.Notes) > 0 || r.Error != "" {
			r.Status = model.StatusPartial
		} else {
			r.Status = model.StatusComplete
		}
	}
	return *r
}
