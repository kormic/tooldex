package probe

import (
	"context"
	"fmt"
	"strings"
	"time"

	"tooldex/internal/model"
)

// RunServices fills in service_state for tools that run background daemons.
// It returns updated installation records; the probe itself only reports
// whether service state could be determined reliably.
func RunServices(ctx context.Context, env *Env, host model.Host, installs []model.Installation) (Result, []model.Installation) {
	updated := append([]model.Installation(nil), installs...)
	if env.OS == "darwin" {
		for i := range updated {
			switch updated[i].ToolID {
			case "docker", "ollama", "podman":
				updated[i].ServiceState = model.ServiceUnknown
			}
		}
		return Result{Status: model.StatusSkipped, Notes: []string{"macOS service state is not yet checked"}}, updated
	}
	needSystemctl := false
	for i := range updated {
		switch updated[i].ToolID {
		case "podman":
			updated[i].ServiceState = model.ServiceDaemonless
		case "docker", "ollama":
			needSystemctl = true
		}
	}
	if !needSystemctl {
		return Result{Status: model.StatusSkipped, Notes: []string{"no daemon-backed tools installed"}}, updated
	}
	systemctl, err := env.Runner.LookPath("systemctl")
	if err != nil {
		for i := range updated {
			if updated[i].ToolID == "docker" || updated[i].ToolID == "ollama" {
				updated[i].ServiceState = model.ServiceUnknown
			}
		}
		return Result{Status: model.StatusSkipped, Notes: []string{"systemctl not found; service state unknown"}}, updated
	}

	states := map[string]string{}
	var res Result
	for _, toolID := range []string{"docker", "ollama"} {
		if !hasToolInstall(updated, toolID) {
			continue
		}
		state := serviceState(ctx, env, systemctl, toolID)
		states[toolID] = state
		if state == model.ServiceUnknown {
			res.addNote(fmt.Sprintf("could not determine %s service state (systemd unavailable or unit unreadable)", toolID))
		}
	}
	for i := range updated {
		if state, ok := states[updated[i].ToolID]; ok {
			updated[i].ServiceState = state
		}
	}
	if res.Status == "" {
		if len(res.Notes) > 0 {
			res.Status = model.StatusPartial
		} else {
			res.Status = model.StatusComplete
		}
	}
	return res, updated
}

func hasToolInstall(installs []model.Installation, toolID string) bool {
	for _, in := range installs {
		if in.ToolID == toolID {
			return true
		}
	}
	return false
}

// serviceState checks the system manager first, then the user manager (for
// rootless Docker and user-level Ollama services).
func serviceState(ctx context.Context, env *Env, systemctl, unit string) string {
	type check struct {
		args []string
	}
	checks := []check{
		{args: []string{"is-active", unit}},
		{args: []string{"--user", "is-active", unit}},
	}
	knownStopped := false
	for _, c := range checks {
		res := env.Runner.Run(ctx, Command{Path: systemctl, Args: c.args, Timeout: 2 * time.Second})
		if res.TimedOut || res.Err != nil {
			continue
		}
		out := strings.TrimSpace(firstLine(res.Stdout))
		switch out {
		case "active", "activating", "reloading", "refreshing":
			return model.ServiceRunning
		case "inactive", "failed", "deactivating", "dead", "maintenance":
			knownStopped = true
		}
		// A missing unit exits non-zero with little/no output on some systemd
		// versions. systemd's own "not booted" error is treated as unknown.
		if res.ExitCode != 0 && out == "" && strings.Contains(strings.ToLower(res.Stderr), "system has not been booted") {
			continue
		}
	}
	if knownStopped {
		return model.ServiceStopped
	}
	return model.ServiceUnknown
}

func firstLine(s string) string {
	if i := strings.IndexByte(s, '\n'); i >= 0 {
		return s[:i]
	}
	return s
}
