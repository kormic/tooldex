package probe

import (
	"bufio"
	"context"
	"fmt"
	"strings"
	"time"

	"tooldex/internal/catalog"
	"tooldex/internal/model"
	"tooldex/internal/platform"
)

const rpmQueryFormat = "%{NAME}\t%{VERSION}-%{RELEASE}\n"

// RunRPM inventories installed RPM packages and maps catalog package names to
// tools. It reads the RPM database through rpm -qa only; it never mutates it.
func RunRPM(ctx context.Context, env *Env, host model.Host) Result {
	if _, ok := platform.Manager(host, "rpm"); !ok {
		return Result{Status: model.StatusSkipped, Notes: []string{"rpm is not available on this host"}}
	}
	rpmPath, err := env.Runner.LookPath("rpm")
	if err != nil {
		return Result{Status: model.StatusSkipped, Notes: []string{"rpm command not found"}}
	}
	res := env.Runner.Run(ctx, Command{
		Path:    rpmPath,
		Args:    []string{"-qa", "--qf", rpmQueryFormat},
		Timeout: 20 * time.Second,
	})
	if res.TimedOut {
		return Result{Status: model.StatusFailed, Error: "rpm package query timed out"}
	}
	if res.Err != nil {
		return Result{Status: model.StatusFailed, Error: fmt.Sprintf("rpm package query failed: %v", res.Err)}
	}
	if res.ExitCode != 0 {
		return Result{Status: model.StatusFailed, Error: fmt.Sprintf("rpm package query exited %d: %s", res.ExitCode, strings.TrimSpace(res.Stderr))}
	}

	var installs []model.Installation
	sc := bufio.NewScanner(strings.NewReader(res.Stdout))
	sc.Buffer(make([]byte, 64*1024), 1024*1024)
	for sc.Scan() {
		line := strings.TrimSpace(sc.Text())
		if line == "" {
			continue
		}
		pkg, version, ok := strings.Cut(line, "\t")
		if !ok || pkg == "" {
			continue
		}
		for _, toolID := range catalog.ToolForRPM(pkg) {
			installs = append(installs, model.Installation{
				ToolID:   toolID,
				Key:      "rpm:" + toolID + ":" + pkg,
				Version:  version,
				Manager:  "rpm",
				Method:   model.MethodRPMPackage,
				Package:  pkg,
				Scope:    model.ScopeSystem,
				Evidence: "RPM package " + pkg,
			})
		}
	}
	if err := sc.Err(); err != nil {
		return Result{Status: model.StatusPartial, Error: err.Error(), Notes: []string{"RPM package output was cut short"}}
	}
	return Result{Status: model.StatusComplete, Installations: installs}
}

// RunFlatpak inventories installed Flatpak applications that the catalog knows.
func RunFlatpak(ctx context.Context, env *Env, host model.Host) Result {
	if _, ok := platform.Manager(host, "flatpak"); !ok {
		return Result{Status: model.StatusSkipped, Notes: []string{"flatpak is not available on this host"}}
	}
	flatpakPath, err := env.Runner.LookPath("flatpak")
	if err != nil {
		return Result{Status: model.StatusSkipped, Notes: []string{"flatpak command not found"}}
	}
	res := env.Runner.Run(ctx, Command{
		Path:    flatpakPath,
		Args:    []string{"list", "--app", "--columns=application,version,installation"},
		Timeout: 15 * time.Second,
	})
	if res.TimedOut {
		return Result{Status: model.StatusFailed, Error: "flatpak list timed out"}
	}
	if res.Err != nil {
		return Result{Status: model.StatusFailed, Error: fmt.Sprintf("flatpak list failed: %v", res.Err)}
	}
	if res.ExitCode != 0 {
		return Result{Status: model.StatusFailed, Error: fmt.Sprintf("flatpak list exited %d: %s", res.ExitCode, strings.TrimSpace(res.Stderr))}
	}

	var installs []model.Installation
	sc := bufio.NewScanner(strings.NewReader(res.Stdout))
	sc.Buffer(make([]byte, 64*1024), 1024*1024)
	for sc.Scan() {
		line := strings.TrimSpace(sc.Text())
		if line == "" {
			continue
		}
		cols := strings.Split(line, "\t")
		if len(cols) < 1 || cols[0] == "" {
			continue
		}
		appID := cols[0]
		version := ""
		if len(cols) > 1 {
			version = cols[1]
		}
		installation := "system"
		if len(cols) > 2 && cols[2] != "" {
			installation = cols[2]
		}
		scope := model.ScopeSystem
		if installation == "user" {
			scope = model.ScopeUser
		}
		for _, toolID := range catalog.ToolForFlatpak(appID) {
			installs = append(installs, model.Installation{
				ToolID:   toolID,
				Key:      "flatpak:" + toolID + ":" + appID + ":" + installation,
				Version:  version,
				Manager:  "flatpak",
				Method:   model.MethodFlatpak,
				Package:  appID,
				Scope:    scope,
				Evidence: fmt.Sprintf("Flatpak application %s (%s installation)", appID, installation),
			})
		}
	}
	if err := sc.Err(); err != nil {
		return Result{Status: model.StatusPartial, Error: err.Error(), Notes: []string{"Flatpak output was cut short"}}
	}
	return Result{Status: model.StatusComplete, Installations: installs}
}
