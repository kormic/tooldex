package probe

import (
	"context"
	"strings"
	"testing"

	"tooldex/internal/model"
)

func installsFor(installs []model.Installation, toolID string) []model.Installation {
	var out []model.Installation
	for _, in := range installs {
		if in.ToolID == toolID {
			out = append(out, in)
		}
	}
	return out
}

func TestRunRPMComplete(t *testing.T) {
	r := newFakeRunner()
	r.setPath("rpm", "/usr/bin/rpm")
	r.on("/usr/bin/rpm", []string{"-qa", "--qf", rpmQueryFormat}, okResult(strings.Join([]string{
		"nodejs\t22.14.0-1.fc45",
		"npm\t11.3.0-1.fc45",
		"docker-ce\t28.1.1-1.fc45",
		"podman-remote\t6.2.1-1.fc45",
		"some-lib\t1.0-1.fc45",
		"git\t2.56.1-1.fc45",
		"git-core\t2.56.1-1.fc45",
		"golang\t1.27.5-1.fc45",
	}, "\n")))
	env := testEnv(t.TempDir(), r, nil, nil)

	res := RunRPM(context.Background(), env, hostWith("rpm"))
	if res.Status != model.StatusComplete {
		t.Fatalf("status = %q, error=%q notes=%v", res.Status, res.Error, res.Notes)
	}
	for _, tc := range []struct {
		tool, key, version, pkg string
	}{
		{"node", "rpm:node:nodejs", "22.14.0-1.fc45", "nodejs"},
		{"npm", "rpm:npm:npm", "11.3.0-1.fc45", "npm"},
		{"docker", "rpm:docker:docker-ce", "28.1.1-1.fc45", "docker-ce"},
		{"podman", "rpm:podman:podman-remote", "6.2.1-1.fc45", "podman-remote"},
		{"git", "rpm:git:git", "2.56.1-1.fc45", "git"},
		{"go", "rpm:go:golang", "1.27.5-1.fc45", "golang"},
	} {
		found := false
		for _, in := range res.Installations {
			if in.ToolID == tc.tool && in.Key == tc.key {
				found = true
				if in.Version != tc.version || in.Package != tc.pkg {
					t.Errorf("%s: version/package = %q/%q, want %q/%q", tc.tool, in.Version, in.Package, tc.version, tc.pkg)
				}
				if in.Manager != "rpm" || in.Method != model.MethodRPMPackage || in.Scope != model.ScopeSystem {
					t.Errorf("%s: manager/method/scope = %q/%q/%q", tc.tool, in.Manager, in.Method, in.Scope)
				}
			}
		}
		if !found {
			t.Errorf("missing %s installation %q; have %+v", tc.tool, tc.key, res.Installations)
		}
	}
	// git-core is intentionally not an RPM catalog pattern: the PATH probe
	// recognizes it as the owner of /usr/bin/git and the scanner coalesces it
	// with the git metapackage.
	for _, in := range res.Installations {
		if in.ToolID == "git" && in.Package == "git-core" {
			t.Errorf("git-core should not produce a second RPM installation: %+v", in)
		}
		if in.Package == "some-lib" {
			t.Errorf("unmapped package should be ignored: %+v", in)
		}
	}
}

func TestRunRPMSkippedWithoutManager(t *testing.T) {
	r := newFakeRunner()
	env := testEnv(t.TempDir(), r, nil, nil)
	res := RunRPM(context.Background(), env, hostWith())
	if res.Status != model.StatusSkipped {
		t.Fatalf("status = %q, want skipped", res.Status)
	}
	if len(res.Installations) != 0 {
		t.Fatalf("unexpected installations: %+v", res.Installations)
	}
	if len(r.calls) != 0 {
		t.Fatalf("rpm query should not run when manager unavailable: %+v", r.calls)
	}
}

func TestRunRPMFailures(t *testing.T) {
	t.Run("exit", func(t *testing.T) {
		r := newFakeRunner()
		r.setPath("rpm", "/usr/bin/rpm")
		r.on("/usr/bin/rpm", []string{"-qa", "--qf", rpmQueryFormat}, CmdResult{ExitCode: 1, Stderr: "database broken"})
		res := RunRPM(context.Background(), testEnv(t.TempDir(), r, nil, nil), hostWith("rpm"))
		if res.Status != model.StatusFailed || !strings.Contains(res.Error, "database broken") {
			t.Fatalf("got status=%q error=%q", res.Status, res.Error)
		}
	})
	t.Run("timeout", func(t *testing.T) {
		r := newFakeRunner()
		r.setPath("rpm", "/usr/bin/rpm")
		r.on("/usr/bin/rpm", []string{"-qa", "--qf", rpmQueryFormat}, CmdResult{TimedOut: true, Err: context.DeadlineExceeded})
		res := RunRPM(context.Background(), testEnv(t.TempDir(), r, nil, nil), hostWith("rpm"))
		if res.Status != model.StatusFailed || !strings.Contains(res.Error, "timed out") {
			t.Fatalf("got status=%q error=%q", res.Status, res.Error)
		}
	})
}

func TestRunFlatpak(t *testing.T) {
	r := newFakeRunner()
	r.setPath("flatpak", "/usr/bin/flatpak")
	r.on("/usr/bin/flatpak", []string{"list", "--app", "--columns=application,version,installation"}, okResult(strings.Join([]string{
		"com.visualstudio.code\t1.99.0\tsystem",
		"com.getpostman.Postman\t11.2.0\tuser",
		"com.example.Unknown\t1.0\tsystem",
		"com.getpostman.Postman\t\tuser",
	}, "\n")))
	res := RunFlatpak(context.Background(), testEnv(t.TempDir(), r, nil, nil), hostWith("flatpak"))
	if res.Status != model.StatusComplete {
		t.Fatalf("status=%q error=%q", res.Status, res.Error)
	}
	vs := installsFor(res.Installations, "vscode")
	if len(vs) != 1 || vs[0].Version != "1.99.0" || vs[0].Scope != model.ScopeSystem || vs[0].Method != model.MethodFlatpak || vs[0].Package != "com.visualstudio.code" {
		t.Fatalf("vscode installs = %+v", vs)
	}
	pm := installsFor(res.Installations, "postman")
	if len(pm) != 2 {
		t.Fatalf("postman installs = %+v, want 2", pm)
	}
	for _, in := range pm {
		if in.Scope != model.ScopeUser || !strings.Contains(in.Key, ":user") {
			t.Errorf("unexpected postman install: %+v", in)
		}
	}
	if len(res.Installations) != 3 {
		t.Errorf("unknown flatpak should be ignored: %+v", res.Installations)
	}
}

func TestRunFlatpakSkippedAndFailed(t *testing.T) {
	t.Run("skipped", func(t *testing.T) {
		res := RunFlatpak(context.Background(), testEnv(t.TempDir(), newFakeRunner(), nil, nil), hostWith())
		if res.Status != model.StatusSkipped {
			t.Fatalf("status=%q, want skipped", res.Status)
		}
	})
	t.Run("failed", func(t *testing.T) {
		r := newFakeRunner()
		r.setPath("flatpak", "/usr/bin/flatpak")
		r.on("/usr/bin/flatpak", []string{"list", "--app", "--columns=application,version,installation"}, CmdResult{ExitCode: 1, Stderr: "no daemon"})
		res := RunFlatpak(context.Background(), testEnv(t.TempDir(), r, nil, nil), hostWith("flatpak"))
		if res.Status != model.StatusFailed || !strings.Contains(res.Error, "no daemon") {
			t.Fatalf("status=%q error=%q", res.Status, res.Error)
		}
	})
}
