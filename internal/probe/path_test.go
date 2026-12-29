package probe

import (
	"context"
	"os"
	"path/filepath"
	"testing"

	"tooldex/internal/catalog"
	"tooldex/internal/model"
)

func TestRunPathBinariesStandaloneAndVersion(t *testing.T) {
	home := t.TempDir()
	binDir := filepath.Join(home, "bin")
	denoPath := filepath.Join(binDir, "deno")
	writeTestFile(t, denoPath, "#!/bin/sh\necho deno 2.3.1\n", 0o755)

	r := newFakeRunner()
	r.on(denoPath, []string{"--version"}, okResult("deno 2.3.1 (stable, release, x86_64-unknown-linux-gnu)\n"))
	env := testEnv(home, r, []string{binDir}, nil)

	res := RunPathBinaries(context.Background(), env, hostWith())
	if res.Status != model.StatusComplete {
		t.Fatalf("status=%q error=%q notes=%v", res.Status, res.Error, res.Notes)
	}
	deno := installsFor(res.Installations, "deno")
	if len(deno) != 1 {
		t.Fatalf("deno installs = %+v", deno)
	}
	in := deno[0]
	canon := canonicalPath(denoPath)
	if in.Key != "binary:"+canon || in.Version != "2.3.1" || in.Manager != "standalone" || in.Method != model.MethodStandalone || in.Scope != model.ScopeUser || in.Path != denoPath {
		t.Errorf("deno install = %+v", in)
	}
}

func TestAppleToolStubPaths(t *testing.T) {
	for _, name := range []string{"python3", "java", "git", "swift"} {
		if !isAppleToolStub(filepath.Join("/usr/bin", name)) {
			t.Errorf("Apple launcher %s should be excluded", name)
		}
		for _, dir := range []string{"/opt/homebrew/bin", "/usr/local/bin"} {
			path := filepath.Join(dir, name)
			if isAppleToolStub(path) {
				t.Errorf("independent installation %s should be included", path)
			}
		}
	}
}

func TestDarwinHomebrewStandaloneKeys(t *testing.T) {
	ctx := context.Background()
	env := &Env{OS: "darwin", Runner: newFakeRunner()}
	for _, prefix := range []string{"/opt/homebrew", "/usr/local"} {
		for _, dir := range []string{"bin", "sbin"} {
			link := filepath.Join(prefix, dir, "git")
			for _, version := range []string{"2.49.0", "2.50.0"} {
				candidate := pathCandidate{
					tool:      catalog.Definition{ID: "git"},
					found:     link,
					canonical: filepath.Join(prefix, "Cellar", "git", version, dir, "git"),
				}
				got := processPathCandidate(ctx, env, "", nil, candidate).installs
				wantKey := "binary:" + link
				if len(got) != 1 || got[0].Key != wantKey {
					t.Errorf("installations for %s resolving to %s = %+v, want key %s", link, candidate.canonical, got, wantKey)
				}
			}
		}
	}
}

func TestStandaloneKeyKeepsCanonicalPathOutsideDarwinHomebrew(t *testing.T) {
	tests := []struct {
		os, found, canonical string
	}{
		{"linux", "/usr/local/bin/git", "/usr/local/Cellar/git/2.50.0/bin/git"},
		{"darwin", "/usr/local/bin/git", "/opt/homebrew/Cellar/git/2.50.0/bin/git"},
		{"darwin", "/opt/homebrew/bin/git", "/opt/homebrew/Cellar-backup/git/2.50.0/bin/git"},
		{"darwin", "/Users/test/bin/git", "/opt/homebrew/Cellar/git/2.50.0/bin/git"},
	}
	for _, tt := range tests {
		if got := standaloneKeyPath(tt.os, pathCandidate{found: tt.found, canonical: tt.canonical}); got != tt.canonical {
			t.Errorf("%s key path for %s = %s, want %s", tt.os, tt.found, got, tt.canonical)
		}
	}
}

func TestRunPathBinariesVersionFailureStillDetects(t *testing.T) {
	home := t.TempDir()
	binDir := filepath.Join(home, "bin")
	denoPath := filepath.Join(binDir, "deno")
	writeTestFile(t, denoPath, "#!/bin/sh\nexit 9\n", 0o755)

	r := newFakeRunner()
	r.on(denoPath, []string{"--version"}, CmdResult{ExitCode: 9, Stderr: "deno 9.8.7 required"})
	env := testEnv(home, r, []string{binDir}, nil)
	res := RunPathBinaries(context.Background(), env, hostWith())
	deno := installsFor(res.Installations, "deno")
	if len(deno) != 1 || deno[0].Version != "" || deno[0].Manager != "standalone" {
		t.Fatalf("deno installs = %+v, want detected with blank version", deno)
	}
	if res.Status != model.StatusComplete {
		t.Errorf("a missing version is not a probe failure: status=%q notes=%v", res.Status, res.Notes)
	}
}

type cancelRunner struct {
	*fakeRunner
	cancel context.CancelFunc
}

func (r cancelRunner) Run(ctx context.Context, cmd Command) CmdResult {
	r.cancel()
	return CmdResult{Err: ctx.Err()}
}

func TestCancellationDuringVersionCheck(t *testing.T) {
	home := t.TempDir()
	dir := filepath.Join(home, "bin")
	writeTestFile(t, filepath.Join(dir, "deno"), "", 0755)
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	env := testEnv(home, cancelRunner{newFakeRunner(), cancel}, []string{dir}, nil)
	if res := RunPathBinaries(ctx, env, hostWith()); res.Status != model.StatusPartial {
		t.Fatalf("expected partial evidence, got %+v", res)
	}
}

func TestIgnoreProjectSymlinks(t *testing.T) {
	home := t.TempDir()
	dir := filepath.Join(home, "bin")
	if err := os.Mkdir(dir, 0755); err != nil {
		t.Fatal(err)
	}
	for name, target := range map[string]string{
		"deno": "project/.venv/bin/deno", "tsc": "project/node_modules/typescript/bin/tsc",
	} {
		path := filepath.Join(home, target)
		writeTestFile(t, path, "", 0755)
		if err := os.Symlink(path, filepath.Join(dir, name)); err != nil {
			t.Fatal(err)
		}
	}
	env := testEnv(home, newFakeRunner(), []string{dir}, nil)
	if got := collectPathCandidates(env); len(got) != 0 {
		t.Fatalf("unexpected project candidates: %v", got)
	}
}

func TestPackageManagerWrappersAreMetadataOnly(t *testing.T) {
	home := t.TempDir()
	dir := filepath.Join(home, "bin")
	r := newFakeRunner()
	for _, name := range []string{"npm", "pnpm", "yarn"} {
		writeTestFile(t, filepath.Join(dir, name), "wrapper", 0755)
	}
	res := RunPathBinaries(context.Background(), testEnv(home, r, []string{dir}, nil), hostWith())
	if len(res.Installations) != 3 || len(r.calls) != 0 {
		t.Fatalf("installations=%v calls=%v", res.Installations, r.calls)
	}
}

func TestRunPathBinariesNodeModulesPackage(t *testing.T) {
	home := t.TempDir()
	prefix := filepath.Join(home, ".local")
	pkgDir := filepath.Join(prefix, "lib", "node_modules", "typescript")
	writePackageJSON(t, pkgDir, "typescript", "5.9.2")
	writeTestFile(t, filepath.Join(pkgDir, "bin", "tsc"), "#!/usr/bin/env node\n", 0o755)
	binDir := filepath.Join(prefix, "bin")
	if err := os.MkdirAll(binDir, 0o755); err != nil {
		t.Fatal(err)
	}
	binPath := filepath.Join(binDir, "tsc")
	if err := os.Symlink("../lib/node_modules/typescript/bin/tsc", binPath); err != nil {
		t.Fatal(err)
	}

	r := newFakeRunner()
	env := testEnv(home, r, []string{binDir}, nil)
	res := RunPathBinaries(context.Background(), env, hostWith())
	ts := installsFor(res.Installations, "typescript")
	if len(ts) != 1 {
		t.Fatalf("typescript installs = %+v", ts)
	}
	in := ts[0]
	wantRoot, _ := filepath.EvalSymlinks(pkgDir)
	if in.Key != "node-global:"+wantRoot || in.Version != "5.9.2" || in.Manager != "npm" || in.Method != model.MethodGlobalPkg || in.Package != "typescript" || in.Path != binPath || in.Scope != model.ScopeUser {
		t.Errorf("typescript install = %+v", in)
	}
	if r.called(binPath) {
		t.Errorf("version command should not run when package.json supplies the version")
	}
}

func TestRunPathBinariesCorepackShim(t *testing.T) {
	home := t.TempDir()
	prefix := filepath.Join(home, ".local")
	corepackDir := filepath.Join(prefix, "lib", "node_modules", "corepack")
	writePackageJSON(t, corepackDir, "corepack", "0.34.0")
	target := filepath.Join(corepackDir, "dist", "pnpm.js")
	writeTestFile(t, target, "// corepack pnpm launcher\n", 0o755)
	binDir := filepath.Join(prefix, "bin")
	if err := os.MkdirAll(binDir, 0o755); err != nil {
		t.Fatal(err)
	}
	binPath := filepath.Join(binDir, "pnpm")
	if err := os.Symlink("../lib/node_modules/corepack/dist/pnpm.js", binPath); err != nil {
		t.Fatal(err)
	}
	r := newFakeRunner()
	env := testEnv(home, r, []string{binDir}, nil)
	res := RunPathBinaries(context.Background(), env, hostWith())
	pnpm := installsFor(res.Installations, "pnpm")
	if len(pnpm) != 1 {
		t.Fatalf("pnpm installs = %+v", pnpm)
	}
	in := pnpm[0]
	wantCanon := canonicalPath(binPath)
	if in.Key != "corepack-shim:"+wantCanon || in.Method != model.MethodShim || in.Manager != "corepack" || in.Version != "" || in.Path != binPath {
		t.Errorf("pnpm shim = %+v", in)
	}
	if r.called(binPath) {
		t.Errorf("Corepack shim must not be executed; it may trigger a download")
	}
	// The corepack tool itself is not invented from the pnpm shim.
	if got := installsFor(res.Installations, "corepack"); len(got) != 0 {
		t.Errorf("unexpected corepack installs: %+v", got)
	}
}

func TestRunPathBinariesVersionManagerShim(t *testing.T) {
	home := t.TempDir()
	shimDir := filepath.Join(home, ".asdf", "shims")
	shimPath := filepath.Join(shimDir, "node")
	writeTestFile(t, shimPath, "#!/bin/sh\necho v20.19.0\n", 0o755)

	r := newFakeRunner()
	r.on(shimPath, []string{"--version"}, okResult("v20.19.0\n"))
	env := testEnv(home, r, []string{shimDir}, nil)
	res := RunPathBinaries(context.Background(), env, hostWith())
	nodes := installsFor(res.Installations, "node")
	if len(nodes) != 1 {
		t.Fatalf("node installs = %+v", nodes)
	}
	in := nodes[0]
	wantKey := "shim:node:asdf:" + canonicalPath(shimPath)
	if in.Key != wantKey || in.Manager != "asdf" || in.Method != model.MethodShim || in.Version != "20.19.0" {
		t.Errorf("asdf shim = %+v, want key %q", in, wantKey)
	}
}

func TestRunPathBinariesRPMOwned(t *testing.T) {
	home := t.TempDir()
	binDir := filepath.Join(home, "bin")
	nodePath := filepath.Join(binDir, "node")
	writeTestFile(t, nodePath, "#!/bin/sh\n", 0o755)

	r := newFakeRunner()
	r.setPath("rpm", "/usr/bin/rpm")
	r.on("/usr/bin/rpm", []string{"-qf", "--qf", rpmQueryFormat, nodePath}, okResult("nodejs\t22.14.0-1.fc45\n"))
	env := testEnv(home, r, []string{binDir}, nil)
	res := RunPathBinaries(context.Background(), env, hostWith("rpm"))
	nodes := installsFor(res.Installations, "node")
	if len(nodes) != 1 {
		t.Fatalf("node installs = %+v", nodes)
	}
	in := nodes[0]
	if in.Key != "rpm:node:nodejs" || in.Version != "22.14.0-1.fc45" || in.Manager != "rpm" || in.Method != model.MethodRPMPackage || in.Package != "nodejs" || in.Path != nodePath {
		t.Errorf("rpm-owned node = %+v", in)
	}
	if r.called(nodePath) {
		t.Errorf("version should come from RPM metadata, not by executing the binary")
	}
}

func TestRunPathBinariesRPMProvidedCorepackShim(t *testing.T) {
	home := t.TempDir()
	prefix := filepath.Join(home, ".local")
	corepackDir := filepath.Join(prefix, "lib", "node_modules", "corepack")
	writePackageJSON(t, corepackDir, "corepack", "0.34.0")
	target := filepath.Join(corepackDir, "dist", "pnpm.js")
	writeTestFile(t, target, "// corepack pnpm launcher\n", 0o755)
	binDir := filepath.Join(prefix, "bin")
	if err := os.MkdirAll(binDir, 0o755); err != nil {
		t.Fatal(err)
	}
	binPath := filepath.Join(binDir, "pnpm")
	if err := os.Symlink("../lib/node_modules/corepack/dist/pnpm.js", binPath); err != nil {
		t.Fatal(err)
	}
	r := newFakeRunner()
	r.setPath("rpm", "/usr/bin/rpm")
	r.on("/usr/bin/rpm", []string{"-qf", "--qf", rpmQueryFormat, binPath}, okResult("nodejs-corepack\t0.34.0-1.fc45\n"))
	env := testEnv(home, r, []string{binDir}, nil)
	res := RunPathBinaries(context.Background(), env, hostWith("rpm"))
	pnpm := installsFor(res.Installations, "pnpm")
	if len(pnpm) != 1 {
		t.Fatalf("pnpm installs = %+v", pnpm)
	}
	in := pnpm[0]
	if in.Manager != "corepack" || in.Method != model.MethodShim || in.Key != "corepack-shim:"+canonicalPath(binPath) || in.Path != binPath {
		t.Errorf("RPM-provided Corepack shim = %+v", in)
	}
	if len(installsFor(res.Installations, "corepack")) != 0 {
		t.Errorf("RPM-provided shim should not create a corepack installation for pnpm's tool")
	}
}

func TestRunPathBinariesRPMLookupErrorMakesProbePartial(t *testing.T) {
	home := t.TempDir()
	binDir := filepath.Join(home, "bin")
	denoPath := filepath.Join(binDir, "deno")
	writeTestFile(t, denoPath, "#!/bin/sh\n", 0o755)

	r := newFakeRunner()
	r.setPath("rpm", "/usr/bin/rpm")
	// No response registered for the ownership query => fake returns exit 1,
	// which is "unowned" and not an error. Register an explicit execution error
	// to simulate a broken rpm binary.
	r.on("/usr/bin/rpm", []string{"-qf", "--qf", rpmQueryFormat, denoPath}, CmdResult{Err: os.ErrPermission})
	env := testEnv(home, r, []string{binDir}, nil)
	res := RunPathBinaries(context.Background(), env, hostWith("rpm"))
	if res.Status != model.StatusPartial {
		t.Errorf("status = %q, want partial", res.Status)
	}
	if len(res.Notes) == 0 {
		t.Errorf("expected a note about failed ownership lookup")
	}
	// Even without ownership evidence, the binary remains visible as a
	// standalone installation with no version rather than disappearing.
	deno := installsFor(res.Installations, "deno")
	if len(deno) != 1 || deno[0].Manager != "standalone" {
		t.Errorf("deno should still be detected: %+v", deno)
	}
}
