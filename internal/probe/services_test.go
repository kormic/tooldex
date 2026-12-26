package probe

import (
	"context"
	"testing"

	"tooldex/internal/model"
)

func daemonInstalls() []model.Installation {
	return []model.Installation{
		{ToolID: "docker", Key: "rpm:docker:docker-ce"},
		{ToolID: "ollama", Key: "binary:/usr/local/bin/ollama"},
		{ToolID: "podman", Key: "rpm:podman:podman"},
	}
}

func TestRunServicesStates(t *testing.T) {
	r := newFakeRunner()
	r.setPath("systemctl", "/usr/bin/systemctl")
	r.on("/usr/bin/systemctl", []string{"is-active", "docker"}, CmdResult{Stdout: "active\n"})
	r.on("/usr/bin/systemctl", []string{"is-active", "ollama"}, CmdResult{ExitCode: 3, Stdout: "inactive\n"})
	r.on("/usr/bin/systemctl", []string{"--user", "is-active", "ollama"}, CmdResult{ExitCode: 3, Stdout: "inactive\n"})
	env := testEnv(t.TempDir(), r, nil, nil)

	res, updated := RunServices(context.Background(), env, hostWith(), daemonInstalls())
	if res.Status != model.StatusComplete {
		t.Fatalf("status=%q notes=%v", res.Status, res.Notes)
	}
	got := map[string]string{}
	for _, in := range updated {
		got[in.ToolID] = in.ServiceState
	}
	if got["docker"] != model.ServiceRunning || got["ollama"] != model.ServiceStopped || got["podman"] != model.ServiceDaemonless {
		t.Errorf("states = %+v", got)
	}
}

func TestRunServicesUserUnitFallback(t *testing.T) {
	r := newFakeRunner()
	r.setPath("systemctl", "/usr/bin/systemctl")
	r.on("/usr/bin/systemctl", []string{"is-active", "docker"}, CmdResult{ExitCode: 4, Stdout: "inactive\n"})
	r.on("/usr/bin/systemctl", []string{"--user", "is-active", "docker"}, CmdResult{Stdout: "active\n"})
	env := testEnv(t.TempDir(), r, nil, nil)

	_, updated := RunServices(context.Background(), env, hostWith(), []model.Installation{{ToolID: "docker", Key: "rpm:docker:docker-ce"}})
	if updated[0].ServiceState != model.ServiceRunning {
		t.Errorf("rootless docker state = %q, want running", updated[0].ServiceState)
	}
	// Ollama is not installed in this fixture, so it must not be queried.
	for _, c := range r.calls {
		if len(c.Args) >= 2 && c.Args[len(c.Args)-1] == "ollama" {
			t.Errorf("unexpected ollama service check: %+v", c)
		}
	}
}

func TestRunServicesUnknownAndSkipped(t *testing.T) {
	t.Run("no systemctl", func(t *testing.T) {
		res, updated := RunServices(context.Background(), testEnv(t.TempDir(), newFakeRunner(), nil, nil), hostWith(), daemonInstalls())
		if res.Status != model.StatusSkipped {
			t.Fatalf("status=%q, want skipped", res.Status)
		}
		for _, in := range updated {
			if in.ToolID == "docker" || in.ToolID == "ollama" {
				if in.ServiceState != model.ServiceUnknown {
					t.Errorf("%s state = %q, want unknown", in.ToolID, in.ServiceState)
				}
			}
		}
	})
	t.Run("systemd not booted", func(t *testing.T) {
		r := newFakeRunner()
		r.setPath("systemctl", "/usr/bin/systemctl")
		r.on("/usr/bin/systemctl", []string{"is-active", "ollama"}, CmdResult{ExitCode: 1, Stderr: "System has not been booted with systemd as init system (PID 1).\n"})
		r.on("/usr/bin/systemctl", []string{"--user", "is-active", "ollama"}, CmdResult{ExitCode: 1, Stderr: "Failed to connect to bus\n"})
		res, updated := RunServices(context.Background(), testEnv(t.TempDir(), r, nil, nil), hostWith(), []model.Installation{{ToolID: "ollama", Key: "binary:/usr/local/bin/ollama"}})
		if updated[0].ServiceState != model.ServiceUnknown {
			t.Errorf("state = %q, want unknown", updated[0].ServiceState)
		}
		if res.Status != model.StatusPartial || len(res.Notes) == 0 {
			t.Errorf("status=%q notes=%v, want partial with a note", res.Status, res.Notes)
		}
	})
	t.Run("nothing daemon-backed", func(t *testing.T) {
		res, updated := RunServices(context.Background(), testEnv(t.TempDir(), newFakeRunner(), nil, nil), hostWith(), []model.Installation{{ToolID: "git", Key: "rpm:git:git"}})
		if res.Status != model.StatusSkipped {
			t.Errorf("status=%q, want skipped", res.Status)
		}
		if updated[0].ServiceState != "" {
			t.Errorf("git should not get a service state: %+v", updated[0])
		}
	})
}
