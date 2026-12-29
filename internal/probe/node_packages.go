package probe

import (
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"strings"

	"tooldex/internal/catalog"
	"tooldex/internal/model"
)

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

// Reject project-local Node targets even when linked from a global bin.
func isGlobalNodeTarget(path string) bool {
	prefix, _, found := strings.Cut(path, "/node_modules/")
	if !found {
		return true
	}
	switch filepath.Base(prefix) {
	case "lib", "global":
		return true
	}
	return strings.Contains(prefix, "/pnpm/global/")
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

func scanGlobalNodePackages(env *Env, res *Result) {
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
	if env.OS == "darwin" {
		pnpmBases = append(pnpmBases, filepath.Join(env.Home, "Library", "pnpm", "global"))
	}
	if pnpmBase != "" {
		pnpmBases = append(pnpmBases, filepath.Join(pnpmBase, "global"))
	}
	for _, base := range uniquePaths(pnpmBases...) {
		for _, store := range readDirNames(base, res) {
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
		if env.OS == "darwin" {
			addDir("/opt/homebrew/lib/node_modules", "npm")
		}
	}

	seenDirs := map[string]bool{}
	for _, module := range dirs {
		key := filepath.Clean(module.dir)
		if seenDirs[key] {
			continue
		}
		seenDirs[key] = true
		if isDir(module.dir) {
			scanNodeModules(env, module.dir, module.manager, res)
		}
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
