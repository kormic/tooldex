// Package scan orchestrates probes, correlates their evidence, and produces a
// single immutable inventory snapshot. It is the only package that knows about
// all probe kinds; the TUI consumes only model.Snapshot.
package scan

import (
	"context"
	"crypto/rand"
	"encoding/hex"
	"os"
	"path/filepath"
	"runtime"
	"sort"
	"strings"
	"sync"
	"time"

	"tooldex/internal/catalog"
	"tooldex/internal/model"
	"tooldex/internal/platform"
	"tooldex/internal/probe"
)

// Options configures a scan. Use DefaultOptions and override fields in tests.
type Options struct {
	Home          string
	Getenv        func(string) string
	Runner        probe.Runner
	PathDirs      []string
	IncludeSystem bool
	Now           func() time.Time

	OSRelease    []byte
	Hostname     string
	Architecture string
	Kernel       string
}

// DefaultOptions reads the current process environment. It never mutates the
// machine or requires elevated privileges.
func DefaultOptions() Options {
	home, _ := os.UserHomeDir()
	osRelease, _ := os.ReadFile("/etc/os-release")
	hostname, _ := os.Hostname()
	kernelBytes, _ := os.ReadFile("/proc/sys/kernel/osrelease")
	return Options{
		Home:          home,
		Getenv:        os.Getenv,
		Runner:        probe.ExecRunner{},
		IncludeSystem: true,
		Now:           time.Now,
		OSRelease:     osRelease,
		Hostname:      hostname,
		Architecture:  runtime.GOARCH,
		Kernel:        strings.TrimSpace(string(kernelBytes)),
	}
}

// Scan runs every applicable probe and returns one snapshot. Probe failures are
// represented in the snapshot (with partial/failed ProbeRuns) rather than
// aborting the whole scan, so one broken package manager cannot hide every
// other result.
func Scan(ctx context.Context, opts Options) model.Snapshot {
	started := time.Now()
	if opts.Runner == nil {
		opts.Runner = probe.ExecRunner{}
	}
	if opts.Getenv == nil {
		opts.Getenv = os.Getenv
	}
	if opts.Now == nil {
		opts.Now = time.Now
	}
	scannedAt := opts.Now()
	if opts.PathDirs == nil {
		opts.PathDirs = DefaultPathDirs(opts.Home, opts.Getenv, opts.IncludeSystem)
	}

	env := &probe.Env{
		Home:          opts.Home,
		Getenv:        opts.Getenv,
		Runner:        opts.Runner,
		PathDirs:      opts.PathDirs,
		IncludeSystem: opts.IncludeSystem,
	}
	host := platform.Detect(platform.Options{
		LookPath:     opts.Runner.LookPath,
		OSRelease:    opts.OSRelease,
		Hostname:     opts.Hostname,
		Architecture: opts.Architecture,
		Kernel:       opts.Kernel,
	})

	type probeDef struct {
		id   string
		name string
		fn   func() probe.Result
	}
	defs := []probeDef{
		{"rpm-packages", "RPM package database", func() probe.Result { return probe.RunRPM(ctx, env, host) }},
		{"flatpak-apps", "Flatpak applications", func() probe.Result { return probe.RunFlatpak(ctx, env, host) }},
		{"path-binaries", "Global binaries and PATH", func() probe.Result { return probe.RunPathBinaries(ctx, env, host) }},
		{"jetbrains-ides", "JetBrains Toolbox and IDE directories", func() probe.Result { return probe.RunJetBrains(env) }},
		{"node-ecosystem", "Node runtimes, version managers, and global packages", func() probe.Result { return probe.RunNodeEcosystem(env) }},
	}

	results := make([]probe.Result, len(defs))
	runs := make([]model.ProbeRun, len(defs))
	var wg sync.WaitGroup
	for i, def := range defs {
		i, def := i, def
		wg.Add(1)
		go func() {
			defer wg.Done()
			pStart := time.Now()
			res := def.fn()
			if res.Status == "" {
				if res.Error != "" || len(res.Notes) > 0 {
					res.Status = model.StatusPartial
				} else {
					res.Status = model.StatusComplete
				}
			}
			results[i] = res
			runs[i] = model.ProbeRun{
				ID:         def.id,
				Name:       def.name,
				Status:     res.Status,
				DurationMS: time.Since(pStart).Milliseconds(),
				Error:      res.Error,
				Notes:      res.Notes,
			}
		}()
	}
	wg.Wait()

	var all []model.Installation
	for _, res := range results {
		all = append(all, res.Installations...)
	}
	installs := mergeInstallations(all)
	installs = removeRedundantStandalones(installs)
	installs = removeSupersededShims(installs)
	installs = coalesceRPMInstallations(installs)
	installs = mergeInstallations(installs)

	// Service state is checked only after correlation so Docker/Ollama
	// installations found by any probe are annotated exactly once.
	svcStart := time.Now()
	svcRes, annotated := probe.RunServices(ctx, env, host, installs)
	if svcRes.Status == "" {
		svcRes.Status = model.StatusComplete
	}
	installs = annotated
	runs = append(runs, model.ProbeRun{
		ID:         "services",
		Name:       "Service state (Docker, Ollama)",
		Status:     svcRes.Status,
		DurationMS: time.Since(svcStart).Milliseconds(),
		Error:      svcRes.Error,
		Notes:      svcRes.Notes,
	})

	byTool := map[string][]model.Installation{}
	knownTools := map[string]bool{}
	for _, def := range catalog.All() {
		knownTools[def.ID] = true
	}
	for _, in := range installs {
		if !knownTools[in.ToolID] {
			continue
		}
		byTool[in.ToolID] = append(byTool[in.ToolID], in)
	}
	for id := range byTool {
		sort.SliceStable(byTool[id], func(i, j int) bool {
			a, b := byTool[id][i], byTool[id][j]
			if a.Key != b.Key {
				return a.Key < b.Key
			}
			return a.Path < b.Path
		})
	}

	tools := make([]model.Tool, 0)
	for _, def := range catalog.All() {
		ins := byTool[def.ID]
		if ins == nil {
			ins = []model.Installation{}
		}
		tools = append(tools, model.Tool{
			ID:            def.ID,
			Name:          def.Name,
			Category:      def.Category,
			Description:   def.Description,
			Aliases:       append([]string(nil), def.Aliases...),
			Installations: ins,
		})
	}

	if host.PackageManagers == nil {
		host.PackageManagers = []model.PackageManager{}
	}
	return model.Snapshot{
		SchemaVersion: model.SchemaVersion,
		SnapshotID:    newSnapshotID(scannedAt),
		ScannedAt:     scannedAt,
		DurationMS:    time.Since(started).Milliseconds(),
		Host:          host,
		Tools:         tools,
		ProbeRuns:     runs,
	}
}

// mergeInstallations deduplicates records with the same tool + stable key.
// The first record wins for descriptive fields (RPM evidence, package name,
// authoritative version); later records only fill gaps such as the binary path
// discovered by the PATH probe.
func mergeInstallations(in []model.Installation) []model.Installation {
	type identity struct{ tool, key string }
	index := map[identity]int{}
	out := make([]model.Installation, 0, len(in))
	for _, rec := range in {
		if rec.ToolID == "" || rec.Key == "" {
			continue
		}
		id := identity{rec.ToolID, rec.Key}
		if at, ok := index[id]; ok {
			cur := &out[at]
			if cur.Version == "" {
				cur.Version = rec.Version
			}
			if cur.Manager == "" {
				cur.Manager = rec.Manager
			}
			if cur.Method == "" {
				cur.Method = rec.Method
			}
			if cur.Package == "" {
				cur.Package = rec.Package
			}
			if cur.Path == "" {
				cur.Path = rec.Path
			}
			if cur.Scope == "" {
				cur.Scope = rec.Scope
			}
			if cur.Evidence == "" {
				cur.Evidence = rec.Evidence
			}
			if cur.ServiceState == "" {
				cur.ServiceState = rec.ServiceState
			}
			continue
		}
		index[id] = len(out)
		out = append(out, rec)
	}
	return out
}

// removeRedundantStandalones drops a standalone binary record when another,
// more specific probe already claims the same canonical executable path for
// the same tool. Example: the active nvm `node` appears in PATH as a standalone
// binary, while the Node probe already describes it as an nvm runtime.
func removeRedundantStandalones(in []model.Installation) []model.Installation {
	claimed := map[string]map[string]bool{} // tool -> canonical paths
	for _, rec := range in {
		if rec.Method == model.MethodStandalone || rec.Method == model.MethodShim || rec.Path == "" {
			continue
		}
		canon := canonical(rec.Path)
		if canon == "" {
			continue
		}
		if claimed[rec.ToolID] == nil {
			claimed[rec.ToolID] = map[string]bool{}
		}
		claimed[rec.ToolID][canon] = true
	}
	out := in[:0]
	for _, rec := range in {
		if rec.Method == model.MethodStandalone && rec.Manager == "standalone" && rec.Path != "" {
			if claimed[rec.ToolID][canonical(rec.Path)] {
				continue
			}
		}
		out = append(out, rec)
	}
	return out
}

// coalesceRPMInstallations collapses package records that describe the same
// installed RPM version through different package names. Fedora commonly
// splits a metapackage (git) from the package that owns the binary (git-core);
// both are real RPM packages, but for an inventory of tools they are one
// installation. The winner is chosen deterministically by the shortest stable
// key, and its path/evidence fields are filled from the other records.
func coalesceRPMInstallations(in []model.Installation) []model.Installation {
	type group struct {
		tool, version, scope string
	}
	winners := map[group]int{}
	out := make([]model.Installation, 0, len(in))
	for _, rec := range in {
		if rec.Manager != "rpm" || rec.Version == "" {
			out = append(out, rec)
			continue
		}
		g := group{rec.ToolID, rec.Version, rec.Scope}
		if at, ok := winners[g]; ok {
			cur := &out[at]
			if len(rec.Key) < len(cur.Key) || (len(rec.Key) == len(cur.Key) && rec.Key < cur.Key) {
				// Replace the winner but retain any path already found.
				if cur.Path != "" && rec.Path == "" {
					rec.Path = cur.Path
				}
				if cur.ServiceState != "" && rec.ServiceState == "" {
					rec.ServiceState = cur.ServiceState
				}
				*cur = rec
			} else if cur.Path == "" && rec.Path != "" {
				cur.Path = rec.Path
			}
			continue
		}
		winners[g] = len(out)
		out = append(out, rec)
	}
	return out
}

// removeSupersededShims drops launcher shims when the same manager's runtime
// installations are already listed for that tool (for example an asdf node
// shim next to the asdf-managed Node versions it can select between). Shims for
// tools not otherwise exhausted, such as a Corepack pnpm shim, are kept.
func removeSupersededShims(in []model.Installation) []model.Installation {
	type managerTool struct{ manager, tool string }
	runtimes := map[managerTool]bool{}
	for _, rec := range in {
		if rec.Method == model.MethodVersionMgr {
			runtimes[managerTool{rec.Manager, rec.ToolID}] = true
		}
	}
	out := in[:0]
	for _, rec := range in {
		if rec.Method == model.MethodShim && runtimes[managerTool{rec.Manager, rec.ToolID}] {
			continue
		}
		out = append(out, rec)
	}
	return out
}

func canonical(path string) string {
	if resolved, err := filepath.EvalSymlinks(path); err == nil {
		return filepath.Clean(resolved)
	}
	return filepath.Clean(path)
}

func newSnapshotID(t time.Time) string {
	var b [6]byte
	if _, err := rand.Read(b[:]); err == nil {
		return "snap_" + hex.EncodeToString(b[:])
	}
	return "snap_" + t.UTC().Format("20060102T150405")
}

// DefaultPathDirs returns the ordered search path for global binaries: the
// current PATH first (so the active tool wins in evidence), then conventional
// user-global and system-global locations that are often absent from a
// non-login or TUI-launched environment. Relative PATH entries are ignored.
func DefaultPathDirs(home string, getenv func(string) string, includeSystem bool) []string {
	if getenv == nil {
		getenv = os.Getenv
	}
	var dirs []string
	seen := map[string]bool{}
	add := func(p string) {
		if p == "" || !filepath.IsAbs(p) {
			return
		}
		p = filepath.Clean(p)
		if seen[p] {
			return
		}
		seen[p] = true
		dirs = append(dirs, p)
	}
	expand := func(p string) string {
		if p == "~" {
			return home
		}
		if strings.HasPrefix(p, "~/") {
			return filepath.Join(home, p[2:])
		}
		return p
	}

	for _, p := range filepath.SplitList(getenv("PATH")) {
		if p == "" || !filepath.IsAbs(p) {
			continue
		}
		add(p)
	}

	// User-global locations, including version managers and language installers
	// that commonly live outside PATH in non-interactive shells.
	cargoHome := expand(getenv("CARGO_HOME"))
	if cargoHome == "" {
		cargoHome = filepath.Join(home, ".cargo")
	}
	gopath := expand(getenv("GOPATH"))
	if gopath == "" {
		gopath = filepath.Join(home, "go")
	}
	bunInstall := expand(getenv("BUN_INSTALL"))
	if bunInstall == "" {
		bunInstall = filepath.Join(home, ".bun")
	}
	denoInstall := expand(getenv("DENO_INSTALL"))
	if denoInstall == "" {
		denoInstall = filepath.Join(home, ".deno")
	}
	pnpmHome := expand(getenv("PNPM_HOME"))
	if pnpmHome == "" {
		pnpmHome = filepath.Join(home, ".local", "share", "pnpm")
	}
	for _, p := range []string{
		filepath.Join(home, ".local", "bin"),
		filepath.Join(home, ".opencode", "bin"),
		filepath.Join(home, ".pi", "agent", "bin"),
		filepath.Join(home, ".claude", "local"),
		filepath.Join(home, ".codex", "bin"),
		filepath.Join(home, ".hermes", "hermes-agent", ".hermes", "bin"),
		filepath.Join(home, ".hermes", "bin"),
		filepath.Join(home, ".dotnet"),
		filepath.Join(home, ".sdkman", "candidates", "java", "current", "bin"),
		filepath.Join(home, ".sdkman", "candidates", "maven", "current", "bin"),
		filepath.Join(home, ".sdkman", "candidates", "gradle", "current", "bin"),
		filepath.Join(home, ".sdkman", "candidates", "kotlin", "current", "bin"),
		filepath.Join(home, ".sdkman", "candidates", "scala", "current", "bin"),
		filepath.Join(home, ".local", "share", "JetBrains", "Toolbox", "bin"),
		filepath.Join(home, ".local", "share", "JetBrains", "Toolbox", "scripts"),
		filepath.Join(home, "bin"),
		filepath.Join(cargoHome, "bin"),
		filepath.Join(gopath, "bin"),
		filepath.Join(bunInstall, "bin"),
		filepath.Join(denoInstall, "bin"),
		filepath.Join(home, ".volta", "bin"),
		filepath.Join(home, ".asdf", "shims"),
		filepath.Join(home, ".asdf", "bin"),
		filepath.Join(home, ".local", "share", "fnm"),
		filepath.Join(home, ".pyenv", "shims"),
		filepath.Join(home, ".local", "share", "mise", "shims"),
		filepath.Join(home, ".yarn", "bin"),
		pnpmHome,
	} {
		add(p)
	}

	if includeSystem {
		for _, p := range []string{
			"/usr/local/bin",
			"/usr/local/go/bin",
			"/usr/local/cargo/bin",
			"/usr/bin",
			"/snap/bin",
			"/home/linuxbrew/.linuxbrew/bin",
		} {
			add(p)
		}
	}
	return dirs
}
