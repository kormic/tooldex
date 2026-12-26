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
