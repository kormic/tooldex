package probe

import (
	"context"
	"strings"
	"testing"

	"tooldex/internal/model"
)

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
