package scan

import (
	"context"
	"errors"
	"slices"
	"testing"

	"tooldex/internal/model"
	"tooldex/internal/probe"
)

func TestDarwinHostAndDispatch(t *testing.T) {
	runner := newScanFake()
	runner.setPath("rpm", "/usr/bin/rpm")
	runner.setPath("dpkg", "/usr/bin/dpkg")
	runner.setPath("systemctl", "/usr/bin/systemctl")
	runner.on("/usr/bin/sw_vers", []string{"-productVersion"}, probe.CmdResult{Stdout: "15.1\n"})
	runner.on("/usr/bin/uname", []string{"-r"}, probe.CmdResult{Stdout: "24.1.0\n"})
	snapshot := Scan(context.Background(), Options{
		OS: "darwin", Home: t.TempDir(), Runner: runner,
		Getenv: func(string) string { return "" }, PathDirs: []string{},
		Architecture: "arm64",
	})
	if snapshot.Host.DistroID != "macos" || snapshot.Host.VersionID != "15.1" || snapshot.Host.Kernel != "24.1.0" {
		t.Fatalf("host = %+v", snapshot.Host)
	}
	for _, run := range snapshot.ProbeRuns {
		if slices.Contains([]string{"rpm-packages", "dpkg-packages", "flatpak-apps"}, run.ID) {
			t.Errorf("unexpected Linux probe %s", run.ID)
		}
	}
	if snapshot.SchemaVersion != 1 || snapshot.Host.PackageManagers == nil {
		t.Fatal("snapshot schema or package manager list changed")
	}
}

func TestDarwinHostFailureIsPartial(t *testing.T) {
	runner := newScanFake()
	runner.on("/usr/bin/sw_vers", []string{"-productVersion"}, probe.CmdResult{Err: errors.New("unavailable")})
	runner.on("/usr/bin/uname", []string{"-r"}, probe.CmdResult{Stdout: "24.1.0\n"})
	snapshot := Scan(context.Background(), Options{
		OS: "darwin", Home: t.TempDir(), Runner: runner,
		Getenv: func(string) string { return "" }, PathDirs: []string{},
	})
	if snapshot.Host.Distro != "macOS" || snapshot.Host.VersionID != "" || snapshot.Host.Kernel != "24.1.0" {
		t.Fatalf("host = %+v", snapshot.Host)
	}
	if snapshot.ProbeRuns[0].ID != "host-metadata" || snapshot.ProbeRuns[0].Status != model.StatusPartial {
		t.Fatalf("host probe = %+v", snapshot.ProbeRuns[0])
	}
}

func TestDarwinPathDefaults(t *testing.T) {
	getenv := func(key string) string {
		if key == "PATH" {
			return "/opt/homebrew/bin:/project/bin:/usr/bin"
		}
		return ""
	}
	dirs := defaultPathDirsForOS("/Users/test", getenv, true, "darwin")
	if dirs[0] != "/opt/homebrew/bin" || dirs[1] != "/usr/bin" || slices.Contains(dirs, "/project/bin") || slices.Contains(dirs, "/snap/bin") {
		t.Fatalf("paths = %v", dirs)
	}
	if !slices.Contains(dirs, "/usr/local/bin") || !slices.Contains(dirs, "/Users/test/Library/pnpm") {
		t.Fatalf("missing Darwin paths: %v", dirs)
	}
	dirs = defaultPathDirsForOS("/Users/test", getenv, false, "darwin")
	if slices.Contains(dirs, "/opt/homebrew/bin") || slices.Contains(dirs, "/usr/bin") {
		t.Fatalf("system paths when disabled: %v", dirs)
	}
}
