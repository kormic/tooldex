package scan

import (
	"context"
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"sync"
	"testing"
	"time"

	"tooldex/internal/catalog"
	"tooldex/internal/model"
	"tooldex/internal/probe"
)

type scanFakeRunner struct {
	mu        sync.Mutex
	paths     map[string]string
	responses map[string]probe.CmdResult
}

func newScanFake() *scanFakeRunner {
	return &scanFakeRunner{paths: map[string]string{}, responses: map[string]probe.CmdResult{}}
}

func scanKey(path string, args []string) string {
	return path + "\x00" + strings.Join(args, "\x00")
}

func (f *scanFakeRunner) setPath(name, path string) {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.paths[name] = path
}

func (f *scanFakeRunner) on(path string, args []string, res probe.CmdResult) {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.responses[scanKey(path, args)] = res
}

func (f *scanFakeRunner) LookPath(name string) (string, error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	if p, ok := f.paths[name]; ok {
		return p, nil
	}
	return "", fmt.Errorf("fake: %s not found", name)
}

func (f *scanFakeRunner) Run(_ context.Context, cmd probe.Command) probe.CmdResult {
	f.mu.Lock()
	defer f.mu.Unlock()
	if res, ok := f.responses[scanKey(cmd.Path, cmd.Args)]; ok {
		return res
	}
	return probe.CmdResult{ExitCode: 1}
}

func writeScanFile(t *testing.T, path, content string, mode os.FileMode) {
	t.Helper()
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(path, []byte(content), mode); err != nil {
		t.Fatal(err)
	}
}

func writeScanPackage(t *testing.T, dir, name, version string) {
	t.Helper()
	writeScanFile(t, filepath.Join(dir, "package.json"), fmt.Sprintf(`{"name":%q,"version":%q}`, name, version), 0o644)
}

func toolByID(t *testing.T, snap model.Snapshot, id string) model.Tool {
	t.Helper()
	for _, tl := range snap.Tools {
		if tl.ID == id {
			return tl
		}
	}
	t.Fatalf("tool %q not in snapshot", id)
	return model.Tool{}
}

func TestScanCorrelatesRPMNVMAndPathEvidence(t *testing.T) {
	home := t.TempDir()
	binDir := filepath.Join(home, "bin")

	// nvm-managed Node 20 with bundled npm and a global Angular CLI.
	nvmDir := filepath.Join(home, ".nvm")
	writeScanFile(t, filepath.Join(nvmDir, "nvm.sh"), "#!/bin/sh\nNVM_VERSION=\"v0.40.3\"\n", 0o644)
	nodeRoot := filepath.Join(nvmDir, "versions", "node", "v20.19.0")
	writeScanFile(t, filepath.Join(nodeRoot, "bin", "node"), "#!/bin/sh\n", 0o755)
	writeScanPackage(t, filepath.Join(nodeRoot, "lib", "node_modules", "npm"), "npm", "10.8.2")
	writeScanPackage(t, filepath.Join(nodeRoot, "lib", "node_modules", "@angular", "cli"), "@angular/cli", "20.1.2")

	// A PATH-visible git binary whose owning RPM package is git-core while the
	// git metapackage is also installed.
	gitPath := filepath.Join(binDir, "git")
	writeScanFile(t, gitPath, "#!/bin/sh\n", 0o755)

	r := newScanFake()
	r.setPath("rpm", "/usr/bin/rpm")
	r.setPath("dnf", "/usr/bin/dnf")
	r.on("/usr/bin/rpm", []string{"-qa", "--qf", "%{NAME}\t%{VERSION}-%{RELEASE}\n"}, probe.CmdResult{Stdout: strings.Join([]string{
		"nodejs\t22.14.0-1.fc45",
		"git\t2.56.1-1.fc45",
		"git-core\t2.56.1-1.fc45",
		"unrelated\t1.0-1.fc45",
	}, "\n")})
	// The active nvm node binary is not RPM-owned; git is owned by git-core.
	r.on("/usr/bin/rpm", []string{"-qf", "--qf", "%{NAME}\t%{VERSION}-%{RELEASE}\n", nodeRoot + "/bin/node"}, probe.CmdResult{ExitCode: 1})
	r.on("/usr/bin/rpm", []string{"-qf", "--qf", "%{NAME}\t%{VERSION}-%{RELEASE}\n", gitPath}, probe.CmdResult{Stdout: "git-core\t2.56.1-1.fc45\n"})

	fixed := time.Date(2026, 12, 24, 12, 0, 0, 0, time.UTC)
	opts := Options{
		Home:          home,
		Getenv:        func(string) string { return "" },
		Runner:        r,
		PathDirs:      []string{binDir, filepath.Join(nodeRoot, "bin")},
		IncludeSystem: false,
		Now:           func() time.Time { return fixed },
		OSRelease:     []byte("NAME=\"Fedora Linux\"\nPRETTY_NAME=\"Fedora Linux 45 (Workstation Edition)\"\nID=fedora\nVERSION_ID=45\n"),
		Hostname:      "testbox",
		Architecture:  "amd64",
		Kernel:        "7.3.0-test",
	}

	snap := Scan(context.Background(), opts)
	if snap.SchemaVersion != model.SchemaVersion {
		t.Errorf("schema version = %d", snap.SchemaVersion)
	}
	if snap.SchemaVersion != 1 {
		t.Errorf("schema version = %d, want 1", snap.SchemaVersion)
	}
	if !snap.ScannedAt.Equal(fixed) || !strings.HasPrefix(snap.SnapshotID, "snap_") {
		t.Errorf("snapshot metadata = %v / %q", snap.ScannedAt, snap.SnapshotID)
	}
	if snap.Host.DistroID != "fedora" || snap.Host.Distro != "Fedora Linux 45 (Workstation Edition)" {
		t.Errorf("host = %+v", snap.Host)
	}
	if len(snap.Tools) != len(catalog.All()) {
		t.Errorf("tools = %d, want whole catalog (%d)", len(snap.Tools), len(catalog.All()))
	}
	for _, tl := range snap.Tools {
		if tl.Installations == nil {
			t.Errorf("tool %s has nil installations; want empty slice for stable JSON", tl.ID)
		}
	}

	// Node: RPM Node 22 plus nvm Node 20. The PATH-visible nvm node must not
	// remain as an additional standalone installation.
	node := toolByID(t, snap, "node")
	if len(node.Installations) != 2 {
		t.Fatalf("node installs = %+v, want RPM + nvm only", node.Installations)
	}
	for _, in := range node.Installations {
		if in.Manager == "standalone" {
			t.Errorf("standalone duplicate of nvm node was not removed: %+v", in)
		}
		if in.Key == "rpm:node:nodejs" {
			if in.Version != "22.14.0-1.fc45" || in.Method != model.MethodRPMPackage || in.Package != "nodejs" {
				t.Errorf("rpm node = %+v", in)
			}
		} else if strings.HasPrefix(in.Key, "node-runtime:nvm:") {
			if in.Version != "20.19.0" || in.Manager != "nvm" || in.Method != model.MethodVersionMgr || in.Path != filepath.Join(nodeRoot, "bin", "node") {
				t.Errorf("nvm node = %+v", in)
			}
		} else {
			t.Errorf("unexpected node installation: %+v", in)
		}
	}

	// npm and Angular CLI come from the nvm runtime's global package root.
	npm := toolByID(t, snap, "npm")
	if len(npm.Installations) != 1 || npm.Installations[0].Version != "10.8.2" || npm.Installations[0].Manager != "npm" || npm.Installations[0].Method != model.MethodGlobalPkg {
		t.Errorf("npm installs = %+v", npm.Installations)
	}
	ng := toolByID(t, snap, "angular-cli")
	if len(ng.Installations) != 1 || ng.Installations[0].Version != "20.1.2" || ng.Installations[0].Package != "@angular/cli" {
		t.Errorf("angular-cli installs = %+v", ng.Installations)
	}

	// nvm itself comes from nvm.sh.
	nvm := toolByID(t, snap, "nvm")
	if len(nvm.Installations) != 1 || nvm.Installations[0].Version != "0.40.3" || nvm.Installations[0].Path != filepath.Join(nvmDir, "nvm.sh") {
		t.Errorf("nvm installs = %+v", nvm.Installations)
	}

	// git: the path-owned git-core record and the RPM git metapackage coalesce
	// into one installation, retaining the binary path from ownership evidence.
	git := toolByID(t, snap, "git")
	if len(git.Installations) != 1 {
		t.Fatalf("git installs = %+v, want exactly one", git.Installations)
	}
	gi := git.Installations[0]
	if gi.Key != "rpm:git:git" || gi.Path != gitPath || gi.Version != "2.56.1-1.fc45" || gi.Manager != "rpm" {
		t.Errorf("git install = %+v", gi)
	}

	// Probe runs are reported in a stable order with honest states.
	wantProbes := []struct {
		id, status string
	}{
		{"rpm-packages", model.StatusComplete},
		{"dpkg-packages", model.StatusSkipped},
		{"flatpak-apps", model.StatusSkipped},
		{"path-binaries", model.StatusComplete},
		{"jetbrains-ides", model.StatusComplete},
		{"node-ecosystem", model.StatusComplete},
		{"services", model.StatusSkipped},
	}
	if len(snap.ProbeRuns) != len(wantProbes) {
		t.Fatalf("probe runs = %+v", snap.ProbeRuns)
	}
	for i, want := range wantProbes {
		got := snap.ProbeRuns[i]
		if got.ID != want.id || got.Status != want.status {
			t.Errorf("probe[%d] = %s/%s, want %s/%s", i, got.ID, got.Status, want.id, want.status)
		}
	}

	// The snapshot must be valid, self-contained JSON with stable field names.
	data, err := json.Marshal(snap)
	if err != nil {
		t.Fatalf("marshal: %v", err)
	}
	var decoded map[string]any
	if err := json.Unmarshal(data, &decoded); err != nil {
		t.Fatalf("unmarshal: %v", err)
	}
	for _, key := range []string{"schema_version", "snapshot_id", "scanned_at", "duration_ms", "host", "tools", "probe_runs"} {
		if _, ok := decoded[key]; !ok {
			t.Errorf("snapshot JSON missing %q", key)
		}
	}
	var roundTrip model.Snapshot
	if err := json.Unmarshal(data, &roundTrip); err != nil {
		t.Fatalf("round-trip unmarshal: %v", err)
	}
	if len(roundTrip.Tools) != len(snap.Tools) || len(roundTrip.ProbeRuns) != len(snap.ProbeRuns) {
		t.Errorf("round trip changed snapshot size")
	}
	if got := toolByID(t, roundTrip, "git"); len(got.Installations) != 1 || got.Installations[0].Key != "rpm:git:git" {
		t.Errorf("round-trip git = %+v", got.Installations)
	}
}

func TestScanDebianFamily(t *testing.T) {
	for _, tc := range []struct{ id, like string }{
		{"debian", ""}, {"ubuntu", "debian"}, {"linuxmint", "ubuntu debian"},
		{"linuxmint", "debian"}, {"derivative", "ubuntu"},
	} {
		t.Run(tc.id+"-"+tc.like, func(t *testing.T) {
			home := t.TempDir()
			bin := filepath.Join(home, "bin")
			target := filepath.Join(home, "jdk", "bin", "java")
			writeScanFile(t, target, "", 0755)
			writeScanFile(t, bin+"/git", "", 0755)
			if err := os.Symlink(target, bin+"/java"); err != nil {
				t.Fatal(err)
			}
			r := newScanFake()
			r.setPath("apt", "/usr/bin/apt")
			r.setPath("dpkg", "/usr/bin/dpkg")
			r.setPath("dpkg-query", "/usr/bin/dpkg-query")
			r.on("/usr/bin/dpkg-query", []string{"-W", "-f", "${binary:Package}\t${Version}\t${db:Status-Status}\n"}, probe.CmdResult{Stdout: strings.Join([]string{
				"git\t1:2.43.0-1ubuntu7.2\tinstalled",
				"default-jre\t2:1.21-75\tinstalled",
				"openjdk-21-jre-headless\t21.0.6+7-1\tinstalled",
				"openjdk-21-jdk\t21.0.6+7-1\tinstalled",
				"openjdk-17-jre-headless\t17.0.14+7-1\tinstalled",
				"python3\t3.12.3-0ubuntu1\tinstalled",
				"python3-minimal\t3.12.3-0ubuntu1\tinstalled",
				"python3.12\t3.12.3-1ubuntu0.4\tinstalled",
				"python3.12-minimal\t3.12.3-1ubuntu0.4\tinstalled",
				"nodejs\t18.20.4-1\tconfig-files",
				"podman\t4.9.3+ds1-1\tinstalled",
			}, "\n")})
			r.on("/usr/bin/dpkg-query", []string{"-S", bin + "/java", target, bin + "/git"}, probe.CmdResult{
				ExitCode: 1, Stdout: "openjdk-21-jre-headless: " + target + "\ngit: " + bin + "/git\n",
			})
			snap := Scan(context.Background(), Options{
				Home: home, Getenv: func(string) string { return "" }, Runner: r, PathDirs: []string{bin},
				OSRelease: []byte(fmt.Sprintf("ID=%s\nID_LIKE=%q\n", tc.id, tc.like)),
			})
			pm := snap.Host.PackageManagers
			if snap.Host.DistroID != tc.id || len(pm) != 2 || pm[0].ID != "apt" || !pm[0].Native || pm[1].ID != "dpkg" || !pm[1].Native {
				t.Errorf("host = %+v", snap.Host)
			}
			if snap.ProbeRuns[1].ID != "dpkg-packages" || snap.ProbeRuns[1].Status != model.StatusComplete {
				t.Errorf("probes = %+v", snap.ProbeRuns)
			}
			git := toolByID(t, snap, "git").Installations
			if len(git) != 1 || git[0].Key != "dpkg:git:git" || git[0].Path != bin+"/git" || git[0].Version != "1:2.43.0-1ubuntu7.2" {
				t.Errorf("git = %+v", git)
			}
			java := toolByID(t, snap, "java").Installations
			if len(java) != 2 || java[0].Version != "17.0.14+7-1" || java[0].Path != "" || java[1].Version != "21.0.6+7-1" || java[1].Path != bin+"/java" {
				t.Errorf("java = %+v", java)
			}
			python := toolByID(t, snap, "python").Installations
			if len(python) != 1 || python[0].Package != "python3.12" || python[0].Version != "3.12.3-1ubuntu0.4" {
				t.Errorf("python = %+v", python)
			}
			if node := toolByID(t, snap, "node").Installations; len(node) != 0 {
				t.Errorf("removed nodejs reported as installed: %+v", node)
			}
			if podman := toolByID(t, snap, "podman").Installations; len(podman) != 1 || podman[0].ServiceState != model.ServiceDaemonless {
				t.Errorf("podman = %+v", podman)
			}
		})
	}
}

func TestCoalesceIndependentPackages(t *testing.T) {
	in := []model.Installation{
		{ToolID: "vscode", Manager: "dpkg", Package: "code", Version: "1.99.0"},
		{ToolID: "vscode", Manager: "dpkg", Package: "code-insiders", Version: "1.99.0"},
		{ToolID: "java", Manager: "dpkg", Package: "openjdk-17-jre:amd64", Version: "17.0.14"},
		{ToolID: "java", Manager: "dpkg", Package: "openjdk-17-jre:arm64", Version: "17.0.14"},
		{ToolID: "java", Manager: "rpm", Package: "java-17-openjdk", Version: "17.0.14"},
	}
	if got := coalescePackageInstallations(in); !slices.Equal(in, got) {
		t.Errorf("independent packages collapsed: %+v", got)
	}
}

func TestScanDPKGOwnerWithoutInstalledPackage(t *testing.T) {
	home := t.TempDir()
	path := filepath.Join(home, "bin", "git")
	writeScanFile(t, path, "", 0755)
	r := newScanFake()
	r.setPath("dpkg", "/usr/bin/dpkg")
	r.setPath("dpkg-query", "/usr/bin/dpkg-query")
	r.on("/usr/bin/dpkg-query", []string{"-S", path}, probe.CmdResult{Stdout: "git: " + path + "\n"})
	opts := Options{Home: home, Getenv: func(string) string { return "" }, Runner: r, PathDirs: []string{filepath.Dir(path)}}
	for _, tc := range []struct {
		name            string
		list            probe.CmdResult
		status, manager string
	}{
		{"unpacked", probe.CmdResult{Stdout: "git\t2.47.0-1\tunpacked\n"}, model.StatusComplete, "standalone"},
		{"query failed", probe.CmdResult{ExitCode: 2}, model.StatusFailed, "dpkg"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			r.on("/usr/bin/dpkg-query", []string{"-W", "-f", "${binary:Package}\t${Version}\t${db:Status-Status}\n"}, tc.list)
			snap := Scan(context.Background(), opts)
			git := toolByID(t, snap, "git").Installations
			if snap.ProbeRuns[1].Status != tc.status || len(git) != 1 || git[0].Manager != tc.manager || git[0].Path != path || git[0].Version != "" {
				t.Errorf("probe = %+v, git = %+v", snap.ProbeRuns[1], git)
			}
		})
	}
}

func TestScanReportsProbeFailureWithoutAborting(t *testing.T) {
	r := newScanFake()
	r.setPath("rpm", "/usr/bin/rpm")
	r.on("/usr/bin/rpm", []string{"-qa", "--qf", "%{NAME}\t%{VERSION}-%{RELEASE}\n"}, probe.CmdResult{ExitCode: 1, Stderr: "rpmdb broken"})

	opts := Options{
		Home:          t.TempDir(),
		Getenv:        func(string) string { return "" },
		Runner:        r,
		PathDirs:      []string{},
		IncludeSystem: false,
		Now:           func() time.Time { return time.Unix(0, 0).UTC() },
		OSRelease:     []byte("ID=fedora\nPRETTY_NAME=\"Fedora Linux 45\"\n"),
		Architecture:  "amd64",
	}
	snap := Scan(context.Background(), opts)
	if len(snap.Tools) != len(catalog.All()) {
		t.Fatalf("tools missing after probe failure")
	}
	if len(snap.ProbeRuns) == 0 || snap.ProbeRuns[0].ID != "rpm-packages" {
		t.Fatalf("unexpected probe runs: %+v", snap.ProbeRuns)
	}
	rpmRun := snap.ProbeRuns[0]
	if rpmRun.Status != model.StatusFailed || rpmRun.Error != "rpm package query exited 1" {
		t.Errorf("rpm probe run = %+v", rpmRun)
	}
	// Other probes still completed (Flatpak is skipped because the fake does
	// not expose a flatpak binary).
	statuses := map[string]string{}
	for _, pr := range snap.ProbeRuns {
		statuses[pr.ID] = pr.Status
	}
	if statuses["flatpak-apps"] != model.StatusSkipped || statuses["path-binaries"] != model.StatusComplete || statuses["node-ecosystem"] != model.StatusComplete {
		t.Errorf("unexpected statuses: %+v", statuses)
	}
}

func TestScanEmptyCatalogInstalled(t *testing.T) {
	r := newScanFake()
	opts := Options{
		Home:          t.TempDir(),
		Getenv:        func(string) string { return "" },
		Runner:        r,
		PathDirs:      []string{},
		IncludeSystem: false,
		Now:           func() time.Time { return time.Unix(0, 0).UTC() },
		OSRelease:     []byte("ID=unknown\nPRETTY_NAME=\"Unknown Linux\"\n"),
		Architecture:  "amd64",
	}
	snap := Scan(context.Background(), opts)
	if len(snap.Host.PackageManagers) != 0 {
		t.Errorf("package managers = %+v, want empty non-nil slice", snap.Host.PackageManagers)
	}
	for _, tl := range snap.Tools {
		if len(tl.Installations) != 0 {
			t.Errorf("unexpected installation for %s: %+v", tl.ID, tl.Installations)
		}
	}
	data, err := json.Marshal(snap)
	if err != nil {
		t.Fatal(err)
	}
	// Host package_managers must encode as [] rather than null.
	if !strings.Contains(string(data), `"package_managers":[]`) {
		t.Errorf("empty package_managers encoded unexpectedly: %s", data)
	}
	if !strings.Contains(string(data), `"installations":[]`) {
		t.Errorf("empty installations encoded unexpectedly: %s", data)
	}
}

func TestDefaultPathDirs(t *testing.T) {
	home := "/home/tester"
	vars := map[string]string{
		"PATH":         "/custom/first::relative/bin:/project/node_modules/.bin:/project/.venv/bin:/usr/bin:/usr/bin",
		"CARGO_HOME":   "/opt/cargo-home",
		"GOPATH":       "/opt/gopath",
		"BUN_INSTALL":  "/opt/bun-home",
		"DENO_INSTALL": "/opt/deno-home",
		"PNPM_HOME":    "/opt/pnpm-home",
	}
	getenv := func(k string) string { return vars[k] }
	dirs := defaultPathDirsForOS(home, getenv, true, "linux")

	if len(dirs) < 4 || dirs[0] != "/usr/bin" {
		t.Fatalf("known PATH entries should come first: %v", dirs)
	}
	for _, unwanted := range []string{"relative/bin", "", "/custom/first", "/project/node_modules/.bin", "/project/.venv/bin"} {
		if slices.Contains(dirs, unwanted) {
			t.Errorf("unexpected PATH entry %q", unwanted)
		}
	}
	for _, want := range []string{
		"/opt/cargo-home/bin",
		"/opt/gopath/bin",
		"/opt/bun-home/bin",
		"/opt/deno-home/bin",
		"/opt/pnpm-home",
		"/home/tester/.local/bin",
		"/home/tester/.opencode/bin",
		"/home/tester/.pi/agent/bin",
		"/home/tester/.claude/local",
		"/home/tester/.dotnet",
		"/home/tester/.local/share/JetBrains/Toolbox/scripts",
		"/home/tester/.volta/bin",
		"/usr/local/bin",
		"/usr/bin",
		"/snap/bin",
	} {
		if !slices.Contains(dirs, want) {
			t.Errorf("DefaultPathDirs missing %q; dirs=%v", want, dirs)
		}
	}
	seen := map[string]bool{}
	for _, d := range dirs {
		if seen[d] {
			t.Errorf("duplicate directory %q", d)
		}
		seen[d] = true
	}

	noSystem := defaultPathDirsForOS(home, getenv, false, "linux")
	if slices.Contains(noSystem, "/usr/local/bin") || slices.Contains(noSystem, "/snap/bin") {
		t.Errorf("includeSystem=false still added system dirs: %v", noSystem)
	}
}

func TestScanDetectsOpenCodeOutsidePATH(t *testing.T) {
	home := t.TempDir()
	opencodePath := filepath.Join(home, ".opencode", "bin", "opencode")
	writeScanFile(t, opencodePath, "#!/bin/sh\n", 0o755)

	r := newScanFake()
	r.on(opencodePath, []string{"--version"}, probe.CmdResult{Stdout: "opencode v2.6.7\n"})
	emptyEnv := func(string) string { return "" }
	opts := Options{
		Home:          home,
		Getenv:        emptyEnv,
		Runner:        r,
		PathDirs:      DefaultPathDirs(home, emptyEnv, false),
		IncludeSystem: false,
		Now:           func() time.Time { return time.Unix(0, 0).UTC() },
		OSRelease:     []byte("ID=fedora\nPRETTY_NAME=\"Fedora Linux 45\"\n"),
		Architecture:  "amd64",
	}
	snap := Scan(context.Background(), opts)
	openCode := toolByID(t, snap, "opencode")
	if len(openCode.Installations) != 1 {
		t.Fatalf("opencode installs = %+v, want 1", openCode.Installations)
	}
	in := openCode.Installations[0]
	if in.Version != "2.6.7" || in.Manager != "standalone" || in.Method != model.MethodStandalone || in.Scope != model.ScopeUser || in.Path != opencodePath {
		t.Errorf("opencode install = %+v", in)
	}
	if in.Key != "binary:"+canonicalForTest(opencodePath) {
		t.Errorf("opencode key = %q", in.Key)
	}
}

func canonicalForTest(path string) string {
	if resolved, err := filepath.EvalSymlinks(path); err == nil {
		return filepath.Clean(resolved)
	}
	return filepath.Clean(path)
}

func TestScanDetectsJetBrainsToolboxWithoutDuplicatePathShim(t *testing.T) {
	home := t.TempDir()
	channelDir := filepath.Join(home, ".local", "share", "JetBrains", "Toolbox", "apps", "IDEA-U", "ch-0")
	installDir := filepath.Join(channelDir, "2025.2")
	launcher := filepath.Join(installDir, "bin", "idea.sh")
	writeScanFile(t, launcher, "#!/bin/sh\n", 0o755)
	writeScanFile(t, filepath.Join(installDir, "product-info.json"),
		`{"name":"IntelliJ IDEA","version":"2025.2","productCode":"IU","launch":[{"os":"Linux","launcherPath":"bin/idea.sh"}]}`, 0o644)

	scriptsDir := filepath.Join(home, ".local", "share", "JetBrains", "Toolbox", "scripts")
	shimPath := filepath.Join(scriptsDir, "idea")
	writeScanFile(t, shimPath, "#!/bin/sh\n", 0o755)

	r := newScanFake()
	opts := Options{
		Home:          home,
		Getenv:        func(string) string { return "" },
		Runner:        r,
		PathDirs:      []string{scriptsDir},
		IncludeSystem: false,
		Now:           func() time.Time { return time.Unix(0, 0).UTC() },
		OSRelease:     []byte("ID=fedora\nPRETTY_NAME=\"Fedora Linux 45\"\n"),
		Architecture:  "amd64",
	}
	snap := Scan(context.Background(), opts)
	idea := toolByID(t, snap, "intellij-idea")
	if len(idea.Installations) != 1 {
		t.Fatalf("intellij installs = %+v, want only Toolbox install", idea.Installations)
	}
	in := idea.Installations[0]
	if in.Manager != "jetbrains-toolbox" || in.Method != model.MethodVersionMgr || in.Version != "2025.2" || in.Path != launcher {
		t.Errorf("intellij install = %+v", in)
	}
	if in.Key != "jetbrains-toolbox:intellij-idea:"+canonicalForTest(channelDir) {
		t.Errorf("intellij key = %q", in.Key)
	}
}
