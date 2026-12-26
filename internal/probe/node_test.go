package probe

import (
	"os"
	"path/filepath"
	"testing"

	"tooldex/internal/model"
)

func writeTestFile(t *testing.T, path, content string, mode os.FileMode) {
	t.Helper()
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(path, []byte(content), mode); err != nil {
		t.Fatal(err)
	}
}

func writePackageJSON(t *testing.T, dir, name, version string) {
	t.Helper()
	writeTestFile(t, filepath.Join(dir, "package.json"), `{"name":"`+name+`","version":"`+version+`"}`, 0o644)
}

func nodeInstall(t *testing.T, root string) {
	t.Helper()
	writeTestFile(t, filepath.Join(root, "bin", "node"), "#!/bin/sh\necho v0.0.0\n", 0o755)
}

func findInstall(ins []model.Installation, toolID, key string) (model.Installation, bool) {
	for _, in := range ins {
		if in.ToolID == toolID && in.Key == key {
			return in, true
		}
	}
	return model.Installation{}, false
}

func TestRunNodeEcosystemNVMAndGlobalPackages(t *testing.T) {
	home := t.TempDir()
	r := newFakeRunner()
	env := testEnv(home, r, nil, nil)

	nvmDir := filepath.Join(home, ".nvm")
	writeTestFile(t, filepath.Join(nvmDir, "nvm.sh"), "#!/bin/sh\nNVM_VERSION=\"v0.40.3\"\n", 0o644)

	node20 := filepath.Join(nvmDir, "versions", "node", "v20.19.0")
	node22 := filepath.Join(nvmDir, "versions", "node", "v22.14.0")
	nodeInstall(t, node20)
	nodeInstall(t, node22)

	// Bundled npm plus user-installed global packages in the Node 20 runtime.
	writePackageJSON(t, filepath.Join(node20, "lib", "node_modules", "npm"), "npm", "10.8.2")
	writePackageJSON(t, filepath.Join(node20, "lib", "node_modules", "corepack"), "corepack", "0.34.0")
	writePackageJSON(t, filepath.Join(node20, "lib", "node_modules", "@angular", "cli"), "@angular/cli", "20.1.2")
	writePackageJSON(t, filepath.Join(node20, "lib", "node_modules", "typescript"), "typescript", "5.8.3")
	// A non-catalog package must be ignored.
	writePackageJSON(t, filepath.Join(node20, "lib", "node_modules", "left-pad"), "left-pad", "1.3.0")
	// Node 22 has npm but no Angular CLI.
	writePackageJSON(t, filepath.Join(node22, "lib", "node_modules", "npm"), "npm", "10.9.2")

	// Corepack shim for pnpm in the Node 20 runtime.
	corepackDist := filepath.Join(node20, "lib", "node_modules", "corepack", "dist")
	writeTestFile(t, filepath.Join(corepackDist, "pnpm.js"), "// corepack pnpm launcher\n", 0o755)
	if err := os.Symlink("../lib/node_modules/corepack/dist/pnpm.js", filepath.Join(node20, "bin", "pnpm")); err != nil {
		t.Fatal(err)
	}

	res := RunNodeEcosystem(env)
	if res.Status != model.StatusComplete {
		t.Fatalf("status=%q error=%q notes=%v", res.Status, res.Error, res.Notes)
	}

	nvmSh := filepath.Join(nvmDir, "nvm.sh")
	// The nvm key is based on the canonical nvm directory.
	foundNVM := false
	for _, in := range res.Installations {
		if in.ToolID == "nvm" {
			foundNVM = true
			if in.Version != "0.40.3" || in.Path != nvmSh || in.Method != model.MethodStandalone || in.Manager != "nvm" {
				t.Errorf("nvm installation = %+v", in)
			}
		}
	}
	if !foundNVM {
		t.Errorf("nvm installation not found")
	}

	nodeRuntimes := installsFor(res.Installations, "node")
	if len(nodeRuntimes) != 2 {
		t.Fatalf("node runtimes = %+v, want 2", nodeRuntimes)
	}
	wantNode := map[string]string{
		filepath.Join(node20, "bin", "node"): "20.19.0",
		filepath.Join(node22, "bin", "node"): "22.14.0",
	}
	for _, in := range nodeRuntimes {
		if in.Manager != "nvm" || in.Method != model.MethodVersionMgr || in.Scope != model.ScopeUser {
			t.Errorf("node runtime metadata = %+v", in)
		}
		if wantNode[in.Path] != in.Version {
			t.Errorf("node runtime path/version = %s/%s", in.Path, in.Version)
		}
		if in.Version == "" || in.Version != wantNode[in.Path] {
			t.Errorf("unexpected node version %q at %s", in.Version, in.Path)
		}
	}

	npm := installsFor(res.Installations, "npm")
	if len(npm) != 2 {
		t.Fatalf("npm installs = %+v, want 2 (one per runtime)", npm)
	}
	versions := map[string]bool{}
	for _, in := range npm {
		versions[in.Version] = true
		if in.Method != model.MethodGlobalPkg || in.Manager != "npm" {
			t.Errorf("npm install metadata = %+v", in)
		}
	}
	if !versions["10.8.2"] || !versions["10.9.2"] {
		t.Errorf("npm versions = %v", versions)
	}

	ng := installsFor(res.Installations, "angular-cli")
	if len(ng) != 1 || ng[0].Version != "20.1.2" || ng[0].Package != "@angular/cli" {
		t.Fatalf("angular cli installs = %+v", ng)
	}
	wantPkgDir, _ := filepath.EvalSymlinks(filepath.Join(node20, "lib", "node_modules", "@angular", "cli"))
	if ng[0].Key != "node-global:"+wantPkgDir {
		t.Errorf("angular key = %q, want node-global:%s", ng[0].Key, wantPkgDir)
	}

	ts := installsFor(res.Installations, "typescript")
	if len(ts) != 1 || ts[0].Version != "5.8.3" {
		t.Errorf("typescript installs = %+v", ts)
	}
	if got := installsFor(res.Installations, "left-pad"); len(got) != 0 {
		t.Errorf("uncataloged package should be ignored: %+v", got)
	}

	shims := installsFor(res.Installations, "pnpm")
	if len(shims) != 1 {
		t.Fatalf("pnpm installs = %+v, want one Corepack shim", shims)
	}
	shim := shims[0]
	wantTarget, _ := filepath.EvalSymlinks(filepath.Join(corepackDist, "pnpm.js"))
	if shim.Method != model.MethodShim || shim.Manager != "corepack" || shim.Version != "" || shim.Path != filepath.Join(node20, "bin", "pnpm") {
		t.Errorf("pnpm shim = %+v", shim)
	}
	if shim.Key != "corepack-shim:"+wantTarget {
		t.Errorf("pnpm shim key = %q, want corepack-shim:%s", shim.Key, wantTarget)
	}
}

func TestRunNodeEcosystemFNMAndMiseASDF(t *testing.T) {
	home := t.TempDir()
	r := newFakeRunner()
	env := testEnv(home, r, nil, nil)

	fnmRoot := filepath.Join(home, ".local", "share", "fnm", "node-versions", "v24.1.0", "installation")
	nodeInstall(t, fnmRoot)
	writePackageJSON(t, filepath.Join(fnmRoot, "lib", "node_modules", "pnpm"), "pnpm", "10.12.0")

	asdfRoot := filepath.Join(home, ".asdf", "installs", "nodejs", "18.20.8")
	nodeInstall(t, asdfRoot)

	miseBase := filepath.Join(home, "custom-mise")
	vars := map[string]string{"MISE_DATA_DIR": miseBase}
	env = testEnv(home, r, nil, vars)
	miseRoot := filepath.Join(miseBase, "installs", "node", "23.0.0")
	nodeInstall(t, miseRoot)

	res := RunNodeEcosystem(env)
	if res.Status != model.StatusComplete {
		t.Fatalf("status=%q notes=%v", res.Status, res.Notes)
	}
	for _, tc := range []struct {
		manager, path, version, tool string
	}{
		{"fnm", filepath.Join(fnmRoot, "bin", "node"), "24.1.0", "node"},
		{"asdf", filepath.Join(asdfRoot, "bin", "node"), "18.20.8", "node"},
		{"mise", filepath.Join(miseRoot, "bin", "node"), "23.0.0", "node"},
	} {
		found := false
		for _, in := range res.Installations {
			if in.ToolID == tc.tool && in.Path == tc.path {
				found = true
				if in.Manager != tc.manager || in.Version != tc.version || in.Method != model.MethodVersionMgr {
					t.Errorf("%s runtime = %+v", tc.manager, in)
				}
			}
		}
		if !found {
			t.Errorf("missing %s runtime at %s; installs=%+v", tc.manager, tc.path, res.Installations)
		}
	}
	pnpm := installsFor(res.Installations, "pnpm")
	if len(pnpm) != 1 || pnpm[0].Version != "10.12.0" {
		t.Errorf("fnm global pnpm = %+v", pnpm)
	}
}

func TestRunNodeEcosystemUserGlobalRoots(t *testing.T) {
	home := t.TempDir()
	r := newFakeRunner()
	env := testEnv(home, r, nil, nil)

	// Yarn classic global folder.
	yarnDir := filepath.Join(home, ".config", "yarn", "global", "node_modules", "create-react-app")
	writePackageJSON(t, yarnDir, "create-react-app", "5.0.1")

	// pnpm global store with a scoped package behind a symlink.
	pnpmPkg := filepath.Join(home, ".local", "share", "pnpm", "global", "5", "node_modules", "@angular", "cli")
	writePackageJSON(t, pnpmPkg, "@angular/cli", "19.2.0")
	storeDir := filepath.Join(home, ".local", "share", "pnpm", "global", "5", "node_modules", ".pnpm", "@angular+cli@19.2.0", "node_modules", "@angular", "cli")
	writePackageJSON(t, storeDir, "@angular/cli", "19.2.0")
	// Replace the top-level real directory with a symlink into the store.
	if err := os.RemoveAll(filepath.Join(home, ".local", "share", "pnpm", "global", "5", "node_modules", "@angular", "cli")); err != nil {
		t.Fatal(err)
	}
	relTarget, _ := filepath.Rel(filepath.Dir(pnpmPkg), storeDir)
	if err := os.Symlink(relTarget, pnpmPkg); err != nil {
		t.Fatal(err)
	}

	// Bun global folder.
	bunDir := filepath.Join(home, ".bun", "install", "global", "node_modules", "typescript")
	writePackageJSON(t, bunDir, "typescript", "5.9.0")

	// User npm prefix from environment.
	npmPrefix := filepath.Join(home, "my-npm")
	env = testEnv(home, r, nil, map[string]string{"NPM_CONFIG_PREFIX": npmPrefix})
	writePackageJSON(t, filepath.Join(npmPrefix, "lib", "node_modules", "vite"), "vite", "7.0.0")

	res := RunNodeEcosystem(env)
	if res.Status != model.StatusComplete {
		t.Fatalf("status=%q notes=%v", res.Status, res.Notes)
	}
	if got := installsFor(res.Installations, "create-react-app"); len(got) != 1 || got[0].Manager != "yarn" || got[0].Version != "5.0.1" {
		t.Errorf("yarn global = %+v", got)
	}
	ng := installsFor(res.Installations, "angular-cli")
	if len(ng) != 1 || ng[0].Manager != "pnpm" || ng[0].Version != "19.2.0" {
		t.Errorf("pnpm global = %+v", ng)
	} else if want, _ := filepath.EvalSymlinks(storeDir); ng[0].Key != "node-global:"+want {
		t.Errorf("pnpm angular key = %q, want store path %q", ng[0].Key, want)
	}
	if got := installsFor(res.Installations, "typescript"); len(got) != 1 || got[0].Manager != "bun" || got[0].Version != "5.9.0" {
		t.Errorf("bun global = %+v", got)
	}
	if got := installsFor(res.Installations, "vite"); len(got) != 1 || got[0].Manager != "npm" || got[0].Version != "7.0.0" {
		t.Errorf("npm prefix global = %+v", got)
	}
}

func TestNodeRuntimeDirsWithoutBinaryAreIgnored(t *testing.T) {
	home := t.TempDir()
	nodeInstall(t, filepath.Join(home, ".nvm", "versions", "node", "v20.0.0"))
	// A half-created directory with no bin/node must not be reported.
	if err := os.MkdirAll(filepath.Join(home, ".nvm", "versions", "node", "v21.0.0"), 0o755); err != nil {
		t.Fatal(err)
	}
	res := RunNodeEcosystem(testEnv(home, newFakeRunner(), nil, nil))
	nodes := installsFor(res.Installations, "node")
	if len(nodes) != 1 || nodes[0].Version != "20.0.0" {
		t.Fatalf("node installs = %+v", nodes)
	}
}
