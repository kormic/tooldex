package probe

import (
	"fmt"
	"os"
	"path/filepath"
	"regexp"
	"sort"
	"strings"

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
	if !filepath.IsAbs(env.Home) || filepath.Clean(env.Home) == "/" {
		return Result{Status: model.StatusSkipped, Notes: []string{"no absolute user home directory"}}
	}
	var res Result
	runtimes := discoverNodeRuntimes(env, &res)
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

	scanGlobalNodePackages(env, &res)
	return res.finish()
}

func discoverNodeRuntimes(env *Env, res *Result) []nodeRuntime {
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
	if env.OS == "darwin" {
		fnmBases = uniquePaths(append(fnmBases, filepath.Join(env.Home, "Library", "Application Support", "fnm"))...)
	}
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

	return runtimes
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
	if !filepath.IsAbs(path) {
		return ""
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
