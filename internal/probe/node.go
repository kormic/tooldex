package probe

import (
	"fmt"
	"os"
	"path/filepath"
	"regexp"
	"sort"
	"strings"

	"tooldex/internal/catalog"
	"tooldex/internal/model"
)

var (
	nodeDirVersionRe = regexp.MustCompile(`^v?(\d+\.\d+(?:\.\d+)?(?:[-.+~][0-9A-Za-z.-]+)?)$`)
	nvmVersionRe     = regexp.MustCompile(`(?m)^\s*(?:export\s+)?NVM_VERSION=["']?v?([0-9][^"'\s]*)`)
)

type nodeRuntime struct {
	manager string
	root    string // installation prefix: <root>/bin/node and <root>/lib/node_modules
	version string
}

// RunNodeEcosystem inventories Node runtimes managed by version managers, the
// version managers themselves, and global Node packages in version-managed and
// user-global package roots. System-wide Node/npm installs are covered by the
// RPM and PATH probes; this probe adds the locations that are never on PATH.
func RunNodeEcosystem(env *Env) Result {
	var res Result
	var runtimes []nodeRuntime
	seenRuntimeRoots := map[string]bool{}

	addRuntime := func(manager, root, version string) {
		root = filepath.Clean(root)
		if !isDir(root) {
			return
		}
		bin := filepath.Join(root, "bin", "node")
		if !isExecutableFile(bin) && !exists(bin) {
			return
		}
		canon := canonicalPath(root)
		if seenRuntimeRoots[canon] {
			return
		}
		seenRuntimeRoots[canon] = true
		runtimes = append(runtimes, nodeRuntime{manager: manager, root: root, version: version})
	}

	versionDirs := func(parent string, layout func(entry string) string) []struct{ root, version string } {
		entries, err := os.ReadDir(parent)
		if err != nil {
			if !os.IsNotExist(err) {
				res.addNote(fmt.Sprintf("cannot read %s: %v", parent, err))
			}
			return nil
		}
		var out []struct{ root, version string }
		for _, ent := range entries {
			if !ent.IsDir() && ent.Type()&os.ModeSymlink == 0 {
				continue
			}
			entry := filepath.Join(parent, ent.Name())
			root := entry
			if layout != nil {
				root = layout(entry)
			}
			version := ""
			if m := nodeDirVersionRe.FindStringSubmatch(ent.Name()); len(m) > 1 {
				version = m[1]
			}
			out = append(out, struct{ root, version string }{root, version})
		}
		return out
	}

	// nvm: $NVM_DIR/versions/node/<version>
	nvmDirs := uniquePaths(
		expandHome(env, env.getenv("NVM_DIR")),
		filepath.Join(env.Home, ".nvm"),
	)
	for _, dir := range nvmDirs {
		nvmSh := filepath.Join(dir, "nvm.sh")
		if info, err := os.Stat(nvmSh); err == nil && !info.IsDir() {
			version := ""
			if data, err := os.ReadFile(nvmSh); err == nil {
				if m := nvmVersionRe.FindSubmatch(data); len(m) > 1 {
					version = string(m[1])
				}
			} else {
				res.addNote(fmt.Sprintf("cannot read %s: %v", nvmSh, err))
			}
			res.Installations = append(res.Installations, model.Installation{
				ToolID:   "nvm",
				Key:      "nvm:" + canonicalPath(dir),
				Version:  version,
				Manager:  "nvm",
				Method:   model.MethodStandalone,
				Package:  "nvm",
				Path:     nvmSh,
				Scope:    scopeForPath(env.Home, dir),
				Evidence: "nvm.sh found in " + dir,
			})
		}
		for _, vd := range versionDirs(filepath.Join(dir, "versions", "node"), nil) {
			addRuntime("nvm", vd.root, vd.version)
		}
	}

	// fnm: $FNM_DIR/node-versions/<version>/installation
	fnmBases := uniquePaths(
		expandHome(env, env.getenv("FNM_DIR")),
		filepath.Join(env.xdgDataHome(), "fnm"),
		filepath.Join(env.Home, ".fnm"),
	)
	fnmLayout := func(entry string) string {
		nested := filepath.Join(entry, "installation")
		if isDir(nested) {
			return nested
		}
		return entry
	}
	for _, base := range fnmBases {
		for _, vd := range versionDirs(filepath.Join(base, "node-versions"), fnmLayout) {
			addRuntime("fnm", vd.root, vd.version)
		}
	}

	// asdf: $ASDF_DATA_DIR/installs/nodejs/<version>
	asdfBase := expandHome(env, env.getenv("ASDF_DATA_DIR"))
	if asdfBase == "" {
		asdfBase = filepath.Join(env.Home, ".asdf")
	}
	for _, vd := range versionDirs(filepath.Join(asdfBase, "installs", "nodejs"), nil) {
		addRuntime("asdf", vd.root, vd.version)
	}

	// mise: $MISE_DATA_DIR/installs/{node,nodejs}/<version>
	miseBase := expandHome(env, env.getenv("MISE_DATA_DIR"))
	if miseBase == "" {
		miseBase = filepath.Join(env.xdgDataHome(), "mise")
	}
	for _, plugin := range []string{"node", "nodejs"} {
		for _, vd := range versionDirs(filepath.Join(miseBase, "installs", plugin), nil) {
			addRuntime("mise", vd.root, vd.version)
		}
	}

	// volta: $VOLTA_HOME/tools/image/node/<version>
	voltaBase := expandHome(env, env.getenv("VOLTA_HOME"))
	if voltaBase == "" {
		voltaBase = filepath.Join(env.Home, ".volta")
	}
	for _, vd := range versionDirs(filepath.Join(voltaBase, "tools", "image", "node"), nil) {
		addRuntime("volta", vd.root, vd.version)
	}

	sort.Slice(runtimes, func(i, j int) bool {
		if runtimes[i].manager != runtimes[j].manager {
			return runtimes[i].manager < runtimes[j].manager
		}
		return runtimes[i].root < runtimes[j].root
	})

	for _, rt := range runtimes {
		scope := scopeForPath(env.Home, rt.root)
		res.Installations = append(res.Installations, model.Installation{
			ToolID:   "node",
			Key:      "node-runtime:" + rt.manager + ":" + canonicalPath(rt.root),
			Version:  rt.version,
			Manager:  rt.manager,
			Method:   model.MethodVersionMgr,
			Package:  "node",
			Path:     filepath.Join(rt.root, "bin", "node"),
			Scope:    scope,
			Evidence: fmt.Sprintf("Node runtime installed with %s in %s", rt.manager, rt.root),
		})

		// npm and corepack bundled in the runtime live in lib/node_modules and
		// are picked up by the same global-package scanner as user packages.
		scanNodeModules(env, filepath.Join(rt.root, "lib", "node_modules"), "npm", &res)
		scanCorepackShims(env, rt.root, scope, &res)
	}

	type moduleDir struct {
		dir     string
		manager string
	}
	var dirs []moduleDir
	addDir := func(dir, manager string) {
		if dir == "" {
			return
		}
		dirs = append(dirs, moduleDir{dir: filepath.Clean(dir), manager: manager})
	}

	// Explicit npm prefixes.
	for _, key := range []string{"NPM_CONFIG_PREFIX", "npm_config_prefix"} {
		if prefix := expandHome(env, env.getenv(key)); prefix != "" {
			addDir(filepath.Join(prefix, "lib", "node_modules"), "npm")
		}
	}
	addDir(filepath.Join(env.Home, ".npm-global", "lib", "node_modules"), "npm")
	addDir(filepath.Join(env.Home, ".local", "lib", "node_modules"), "npm")

	// pnpm global package roots: <data>/pnpm/global/<store-version>/node_modules
	pnpmBase := expandHome(env, env.getenv("PNPM_HOME"))
	pnpmBases := []string{filepath.Join(env.xdgDataHome(), "pnpm", "global")}
	if pnpmBase != "" {
		pnpmBases = append(pnpmBases, filepath.Join(pnpmBase, "global"))
	}
	for _, base := range uniquePaths(pnpmBases...) {
		for _, store := range readDirNames(base, &res) {
			addDir(filepath.Join(base, store, "node_modules"), "pnpm")
		}
	}

	// Yarn classic global folder.
	addDir(filepath.Join(env.xdgConfigHome(), "yarn", "global", "node_modules"), "yarn")
	addDir(filepath.Join(env.Home, ".yarn", "global", "node_modules"), "yarn")

	// Bun global packages.
	bunBase := expandHome(env, env.getenv("BUN_INSTALL"))
	if bunBase == "" {
		bunBase = filepath.Join(env.Home, ".bun")
	}
	addDir(filepath.Join(bunBase, "install", "global", "node_modules"), "bun")

	// /usr/lib/node_modules is package-manager territory on Fedora; the RPM
	// and PATH probes already cover it. /usr/local is where manual/global
	// installs normally land across distros.
	if env.IncludeSystem {
		addDir("/usr/local/lib/node_modules", "npm")
	}

	seenDirs := map[string]bool{}
	for _, md := range dirs {
		key := filepath.Clean(md.dir)
		if seenDirs[key] {
			continue
		}
		seenDirs[key] = true
		if isDir(md.dir) {
			scanNodeModules(env, md.dir, md.manager, &res)
		}
	}

	return res.finish()
}

// scanCorepackShims reports pnpm/yarn shims that Corepack places in a Node
// runtime's bin directory. They are launchers, not installed package versions.
func scanCorepackShims(env *Env, runtimeRoot, scope string, res *Result) {
	for _, name := range []string{"pnpm", "yarn"} {
		bin := filepath.Join(runtimeRoot, "bin", name)
		info, err := os.Lstat(bin)
		if err != nil || info.IsDir() {
			continue
		}
		canon := canonicalPath(bin)
		slashed := filepath.ToSlash(canon)
		if !strings.Contains(slashed, "/node_modules/corepack/") && !strings.HasSuffix(slashed, "/node_modules/corepack") {
			continue
		}
		// Only symlinks and Corepack's own launcher scripts count as shims; a
		// real pnpm binary installed next to node is handled elsewhere.
		if info.Mode()&os.ModeSymlink == 0 {
			base := strings.TrimSuffix(filepath.Base(canon), filepath.Ext(canon))
			if base != name && base != name+"-cli" {
				continue
			}
		}
		res.Installations = append(res.Installations, model.Installation{
			ToolID:   name,
			Key:      "corepack-shim:" + canon,
			Manager:  "corepack",
			Method:   model.MethodShim,
			Package:  "corepack",
			Path:     bin,
			Scope:    scope,
			Evidence: fmt.Sprintf("Corepack shim for %s at %s (version resolved on use)", name, bin),
		})
	}
}

// scanNodeModules enumerates top-level packages (including @scope/name) in a
// node_modules directory and records those known to the catalog. Unreadable or
// malformed unrelated packages are ignored; unreadable directories are noted.
func scanNodeModules(env *Env, modulesDir, manager string, res *Result) {
	entries, err := os.ReadDir(modulesDir)
	if err != nil {
		if !os.IsNotExist(err) {
			res.addNote(fmt.Sprintf("cannot read %s: %v", modulesDir, err))
		}
		return
	}
	var packageDirs []string
	for _, ent := range entries {
		name := ent.Name()
		if strings.HasPrefix(name, ".") {
			continue
		}
		full := filepath.Join(modulesDir, name)
		if strings.HasPrefix(name, "@") {
			children, err := os.ReadDir(full)
			if err != nil {
				if !os.IsNotExist(err) {
					res.addNote(fmt.Sprintf("cannot read %s: %v", full, err))
				}
				continue
			}
			for _, child := range children {
				if strings.HasPrefix(child.Name(), ".") {
					continue
				}
				packageDirs = append(packageDirs, filepath.Join(full, child.Name()))
			}
			continue
		}
		if ent.IsDir() || ent.Type()&os.ModeSymlink != 0 {
			packageDirs = append(packageDirs, full)
		}
	}
	for _, dir := range packageDirs {
		pkgDir := canonicalPath(dir)
		info, err := os.Stat(pkgDir)
		if err != nil || !info.IsDir() {
			continue
		}
		pkg, err := readPackageJSON(pkgDir)
		if err != nil || pkg.Name == "" || pkg.Version == "" {
			continue
		}
		for _, toolID := range catalog.ToolForNPMPackage(pkg.Name) {
			res.Installations = append(res.Installations, model.Installation{
				ToolID:   toolID,
				Key:      "node-global:" + pkgDir,
				Version:  pkg.Version,
				Manager:  manager,
				Method:   model.MethodGlobalPkg,
				Package:  pkg.Name,
				Path:     pkgDir,
				Scope:    scopeForPath(env.Home, pkgDir),
				Evidence: fmt.Sprintf("Global Node package %s@%s in %s", pkg.Name, pkg.Version, pkgDir),
			})
		}
	}
}

func readDirNames(dir string, res *Result) []string {
	entries, err := os.ReadDir(dir)
	if err != nil {
		if !os.IsNotExist(err) {
			res.addNote(fmt.Sprintf("cannot read %s: %v", dir, err))
		}
		return nil
	}
	var names []string
	for _, ent := range entries {
		if ent.IsDir() {
			names = append(names, ent.Name())
		}
	}
	sort.Strings(names)
	return names
}

func expandHome(env *Env, path string) string {
	if path == "" {
		return ""
	}
	if path == "~" {
		return env.Home
	}
	if strings.HasPrefix(path, "~/") {
		return filepath.Join(env.Home, path[2:])
	}
	return filepath.Clean(path)
}

func uniquePaths(paths ...string) []string {
	seen := map[string]bool{}
	var out []string
	for _, p := range paths {
		if p == "" {
			continue
		}
		p = filepath.Clean(p)
		if seen[p] {
			continue
		}
		seen[p] = true
		out = append(out, p)
	}
	return out
}
