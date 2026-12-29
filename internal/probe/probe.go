package probe

import (
	"os"
	"path/filepath"

	"tooldex/internal/model"
)

// Env is the injectable environment every probe receives.
type Env struct {
	OS            string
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
