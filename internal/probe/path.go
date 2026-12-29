package probe

import (
	"context"
	"fmt"
	"path/filepath"
	"sort"
	"strings"
	"sync"
	"time"

	"tooldex/internal/catalog"
	"tooldex/internal/model"
	"tooldex/internal/platform"
)

type pathCandidate struct {
	tool      catalog.Definition
	binary    catalog.Binary
	found     string
	canonical string
}

type candidateOutcome struct {
	installs []model.Installation
	notes    []string
}

const ownerQueryTimeout = 2000 * time.Millisecond

// RunPathBinaries searches PATH plus standard global binary directories for
// every catalog binary. Package-owned binaries are attributed to the package
// manager; unowned symlinks into node_modules are attributed to their global
// Node package; remaining executables are standalone or version-manager shims.
func RunPathBinaries(ctx context.Context, env *Env, host model.Host) Result {
	candidates := collectPathCandidates(env)
	var res Result
	owners, err := dpkgOwners(ctx, env, host, candidates)
	if err != nil {
		res.addNote(err.Error())
	}
	rpmPath := ""
	if _, ok := platform.Manager(host, "rpm"); ok {
		if p, err := env.Runner.LookPath("rpm"); err == nil {
			rpmPath = p
		}
	}

	outcomes := make(chan candidateOutcome, len(candidates))
	sem := make(chan struct{}, 8)
	var wg sync.WaitGroup
	for _, c := range candidates {
		c := c
		wg.Add(1)
		go func() {
			defer wg.Done()
			select {
			case sem <- struct{}{}:
				defer func() { <-sem }()
			case <-ctx.Done():
				return
			}
			outcomes <- processPathCandidate(ctx, env, rpmPath, owners, c)
		}()
	}
	go func() {
		wg.Wait()
		close(outcomes)
	}()

	for out := range outcomes {
		res.Installations = append(res.Installations, out.installs...)
		for _, n := range out.notes {
			res.addNote(n)
		}
	}
	if ctx.Err() != nil {
		res.addNote("scan context ended before all PATH candidates were examined")
	}
	sort.SliceStable(res.Installations, func(i, j int) bool {
		if res.Installations[i].ToolID != res.Installations[j].ToolID {
			return res.Installations[i].ToolID < res.Installations[j].ToolID
		}
		if res.Installations[i].Key != res.Installations[j].Key {
			return res.Installations[i].Key < res.Installations[j].Key
		}
		return res.Installations[i].Path < res.Installations[j].Path
	})
	return res.finish()
}

func collectPathCandidates(env *Env) []pathCandidate {
	dirs := make([]string, 0, len(env.PathDirs))
	seenDirs := map[string]bool{}
	for _, dir := range env.PathDirs {
		if !filepath.IsAbs(dir) {
			continue
		}
		dir = filepath.Clean(dir)
		canon := dir
		if resolved, err := filepath.EvalSymlinks(dir); err == nil {
			canon = filepath.Clean(resolved)
		}
		if seenDirs[canon] || isLocalEnvironment(canon) || strings.Contains(canon+"/", "/node_modules/") {
			continue
		}
		seenDirs[canon] = true
		dirs = append(dirs, dir)
	}

	var out []pathCandidate
	seen := map[string]bool{}
	for _, tool := range catalog.All() {
		for _, bin := range tool.Binaries {
			for _, dir := range dirs {
				found := filepath.Join(dir, bin.Name)
				// Apple's developer-tool launchers can prompt for CLT installation
				// and are not evidence that the underlying tool is present.
				if env.OS == "darwin" && isAppleToolStub(found) {
					continue
				}
				if !isExecutableFile(found) {
					continue
				}
				canon := canonicalPath(found)
				if env.OS == "darwin" && isAppleToolStub(canon) {
					continue
				}
				if isLocalEnvironment(canon) {
					continue
				}
				if !isGlobalNodeTarget(canon) {
					continue
				}
				key := tool.ID + "\x00" + canon
				if seen[key] {
					continue
				}
				seen[key] = true
				out = append(out, pathCandidate{tool: tool, binary: bin, found: found, canonical: canon})
			}
		}
	}
	return out
}

func isAppleToolStub(path string) bool {
	if filepath.Dir(path) != "/usr/bin" {
		return false
	}
	switch filepath.Base(path) {
	case "git", "swift", "python3", "java", "clang", "clang++", "gcc", "g++", "make", "lldb", "svn":
		return true
	}
	return false
}

func isLocalEnvironment(path string) bool {
	return strings.Contains(path+"/", "/.venv/") || strings.Contains(path+"/", "/venv/")
}

func processPathCandidate(ctx context.Context, env *Env, rpmPath string, dpkgOwners map[string]string, c pathCandidate) (out candidateOutcome) {
	if ctx.Err() != nil {
		return candidateOutcome{}
	}
	scope := scopeForPath(env.Home, c.found)
	var notes []string
	defer func() { out.notes = append(out.notes, notes...) }()

	// 1. Package evidence takes precedence over global Node links. Prefer the
	// concrete runtime over the default symlink (e.g. python3 -> python3.13).
	for _, path := range []string{c.canonical, c.found} {
		owner := dpkgOwners[path]
		if owner == "" {
			continue
		}
		// Some Debian packages provide unrelated commands with the same name.
		if name, _, _ := strings.Cut(owner, ":"); containsString(c.tool.DEBConflicts, name) {
			return candidateOutcome{}
		}
		ids := catalog.ToolForDEB(owner)
		if containsString(ids, c.tool.ID) {
			in := dpkgInstallation(c.tool.ID, owner)
			in.Path = c.found
			return candidateOutcome{installs: []model.Installation{in}}
		}
		if containsString(ids, "corepack") && (c.tool.ID == "pnpm" || c.tool.ID == "yarn" || c.tool.ID == "npm") {
			return candidateOutcome{installs: []model.Installation{corepackShim(c.tool, c.found, c.canonical, scope, "Corepack shim provided by Debian package "+owner)}}
		}
	}
	if rpmPath != "" {
		owner, ownerVersion, err := rpmQueryFile(ctx, env, rpmPath, c.found)
		if err != nil {
			// Keep classifying from other evidence; incomplete ownership
			// evidence makes the probe partial but must not hide the binary.
			notes = append(notes, fmt.Sprintf("RPM ownership lookup failed for %s: %v", c.found, err))
		} else if owner != "" {
			// An RPM-provided Corepack shim should be shown as a shim for the
			// command it launches, not as a second installation of Corepack.
			if c.tool.ID != "corepack" && isCorepackTarget(c.canonical) && onlyToolForRPM(owner, "corepack") {
				return candidateOutcome{installs: []model.Installation{corepackShim(c.tool, c.found, c.canonical, scope, fmt.Sprintf("Corepack shim for %s at %s (provided by RPM package %s)", c.tool.Name, c.found, owner))}}
			}
			return candidateOutcome{installs: []model.Installation{{
				ToolID:   c.tool.ID,
				Key:      "rpm:" + c.tool.ID + ":" + owner,
				Version:  ownerVersion,
				Manager:  "rpm",
				Method:   model.MethodRPMPackage,
				Package:  owner,
				Path:     c.found,
				Scope:    model.ScopeSystem,
				Evidence: fmt.Sprintf("Provided by RPM package %s (%s)", owner, c.found),
			}}}
		}
	}

	// 2. The executable resolves into node_modules. This recognizes npm, pnpm,
	// Yarn, and Bun global bin links even when their global prefix is unusual.
	if pkgRoot, ok := nodePackageRoot(c.canonical); ok {
		if pkg, err := readPackageJSON(pkgRoot); err == nil && pkg.Name != "" {
			toolIDs := catalog.ToolForNPMPackage(pkg.Name)
			if containsString(toolIDs, c.tool.ID) {
				version := pkg.Version
				if version == "" {
					version = runDeclaredVersion(ctx, env, c)
				}
				return candidateOutcome{installs: []model.Installation{{
					ToolID:   c.tool.ID,
					Key:      "node-global:" + canonicalPath(pkgRoot),
					Version:  version,
					Manager:  inferNodeManager(pkgRoot),
					Method:   model.MethodGlobalPkg,
					Package:  pkg.Name,
					Path:     c.found,
					Scope:    scopeForPath(env.Home, pkgRoot),
					Evidence: fmt.Sprintf("Executable %s resolves to global Node package %s@%s", c.found, pkg.Name, version),
				}}}
			}
			if c.tool.ID != "corepack" && pkg.Name == "corepack" && containsString(toolIDs, "corepack") && isCorepackTarget(c.canonical) {
				return candidateOutcome{installs: []model.Installation{corepackShim(c.tool, c.found, c.canonical, scope, fmt.Sprintf("Corepack shim for %s at %s (resolves to %s)", c.tool.Name, c.found, pkgRoot))}}
			}
		}
	}

	// 3. Version-manager shims. Node runtimes are scanned exhaustively by the
	// Node probe; the scanner drops duplicate shims for tools that already have
	// runtime installations from the same manager.
	if manager := shimManagerFor(c.tool.ID, c.found, c.canonical); manager != "" {
		version := runDeclaredVersion(ctx, env, c)
		return candidateOutcome{installs: []model.Installation{{
			ToolID:   c.tool.ID,
			Key:      "shim:" + c.tool.ID + ":" + manager + ":" + c.canonical,
			Version:  version,
			Manager:  manager,
			Method:   model.MethodShim,
			Path:     c.found,
			Scope:    scope,
			Evidence: fmt.Sprintf("%s shim %s (resolved to %s)", manager, c.found, c.canonical),
		}}}
	}

	// 4. A standalone executable in a global location.
	version := runDeclaredVersion(ctx, env, c)
	evidence := "Standalone executable " + c.found
	if c.canonical != c.found {
		evidence = fmt.Sprintf("Standalone executable %s (resolves to %s)", c.found, c.canonical)
	}
	return candidateOutcome{installs: []model.Installation{{
		ToolID:   c.tool.ID,
		Key:      "binary:" + standaloneKeyPath(env.OS, c),
		Version:  version,
		Manager:  "standalone",
		Method:   model.MethodStandalone,
		Path:     c.found,
		Scope:    scope,
		Evidence: evidence,
	}}}
}

// Homebrew retargets its bin and sbin links on upgrade. Use the link as the
// identity while retaining the resolved keg path for evidence and deduplication.
func standaloneKeyPath(operatingSystem string, c pathCandidate) string {
	if operatingSystem == "darwin" {
		dir := filepath.Dir(c.found)
		switch dir {
		case "/opt/homebrew/bin", "/opt/homebrew/sbin", "/usr/local/bin", "/usr/local/sbin":
			cellar := filepath.Join(filepath.Dir(dir), "Cellar")
			if isWithin(c.canonical, cellar) {
				return c.found
			}
		}
	}
	return c.canonical
}

func runDeclaredVersion(ctx context.Context, env *Env, c pathCandidate) string {
	if env.OS == "darwin" {
		return ""
	}
	// Corepack can also install wrapper scripts with no identifying symlink.
	switch c.tool.ID {
	case "npm", "pnpm", "yarn":
		return ""
	}
	if isCorepackTarget(c.canonical) {
		return ""
	}
	args, pattern, timeoutMS, ok := catalog.VersionSpec(c.tool, c.binary.Name)
	if !ok {
		return ""
	}
	return runVersion(ctx, env, c.found, args, pattern, timeoutMS)
}

func rpmQueryFile(ctx context.Context, env *Env, rpmPath, file string) (owner, version string, err error) {
	res := env.Runner.Run(ctx, Command{
		Path:    rpmPath,
		Args:    []string{"-qf", "--qf", rpmQueryFormat, file},
		Timeout: ownerQueryTimeout,
	})
	if res.TimedOut {
		return "", "", fmt.Errorf("timed out")
	}
	if res.Err != nil {
		return "", "", res.Err
	}
	if res.ExitCode != 0 {
		// rpm exits non-zero when no package owns the file; that is normal.
		return "", "", nil
	}
	line := strings.TrimSpace(res.Stdout)
	if line == "" {
		return "", "", nil
	}
	if i := strings.IndexByte(line, '\n'); i >= 0 {
		line = line[:i]
	}
	pkg, ver, ok := strings.Cut(line, "\t")
	if !ok {
		return strings.TrimSpace(pkg), "", nil
	}
	return strings.TrimSpace(pkg), strings.TrimSpace(ver), nil
}

func onlyToolForRPM(pkg, toolID string) bool {
	ids := catalog.ToolForRPM(pkg)
	return len(ids) == 1 && ids[0] == toolID
}

func isCorepackTarget(canonical string) bool {
	s := filepath.ToSlash(canonical)
	return strings.Contains(s, "/node_modules/corepack/") || strings.HasSuffix(s, "/node_modules/corepack")
}

func corepackShim(tool catalog.Definition, found, canonical, scope, evidence string) model.Installation {
	return model.Installation{
		ToolID:   tool.ID,
		Key:      "corepack-shim:" + canonical,
		Manager:  "corepack",
		Method:   model.MethodShim,
		Package:  "corepack",
		Path:     found,
		Scope:    scope,
		Evidence: evidence,
	}
}

func inferNodeManager(pkgRoot string) string {
	s := filepath.ToSlash(pkgRoot)
	switch {
	case strings.Contains(s, "/.pnpm/") || strings.Contains(s, "/pnpm/global/"):
		return "pnpm"
	case strings.Contains(s, "/yarn/global/"):
		return "yarn"
	case strings.Contains(s, "/.bun/"):
		return "bun"
	default:
		return "npm"
	}
}

// shimManagerFor recognizes launcher shims that stand in for an installation
// managed elsewhere.
func shimManagerFor(toolID, found, canonical string) string {
	s := filepath.ToSlash(canonical)
	foundSlash := filepath.ToSlash(found)
	if strings.Contains(foundSlash, "/JetBrains/Toolbox/scripts/") {
		return "jetbrains-toolbox"
	}
	switch {
	case strings.Contains(s, "/.asdf/shims/") || strings.Contains(s, "/asdf/shims/"):
		return "asdf"
	case strings.Contains(s, "/mise/shims/"):
		return "mise"
	case strings.Contains(s, "/.volta/bin/"):
		return "volta"
	case strings.Contains(s, "/.pyenv/shims/"):
		return "pyenv"
	case strings.Contains(s, "/.cargo/bin/") && (toolID == "rust" || toolID == "cargo"):
		return "rustup"
	}
	return ""
}

func containsString(items []string, want string) bool {
	for _, item := range items {
		if item == want {
			return true
		}
	}
	return false
}
