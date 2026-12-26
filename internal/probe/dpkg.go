package probe

import (
	"context"
	"fmt"
	"strings"
	"time"

	"tooldex/internal/catalog"
	"tooldex/internal/model"
	"tooldex/internal/platform"
)

// Use the current status, independent of the requested action (e.g. hold).
// binary:Package includes the architecture when dpkg needs it to identify a package.
const dpkgQueryFormat = "${binary:Package}\t${Version}\t${db:Status-Status}\n"

// RunDPKG reads the local database shared by APT and directly installed debs.
func RunDPKG(ctx context.Context, env *Env, host model.Host) Result {
	if _, ok := platform.Manager(host, "dpkg"); !ok {
		return Result{Status: model.StatusSkipped, Notes: []string{"dpkg is not available on this host"}}
	}
	path, err := env.Runner.LookPath("dpkg-query")
	if err != nil {
		return Result{Status: model.StatusSkipped, Notes: []string{"dpkg-query command not found"}}
	}
	query := env.Runner.Run(ctx, Command{
		Path:    path,
		Args:    []string{"-W", "-f", dpkgQueryFormat},
		Timeout: 20 * time.Second,
	})
	if query.TimedOut {
		return Result{Status: model.StatusFailed, Error: "dpkg package query timed out"}
	}
	if query.Err != nil {
		return Result{Status: model.StatusFailed, Error: fmt.Sprintf("dpkg package query failed: %v", query.Err)}
	}
	if query.ExitCode != 0 {
		return Result{Status: model.StatusFailed, Error: fmt.Sprintf("dpkg package query exited %d", query.ExitCode)}
	}

	var res Result
	for line := range strings.SplitSeq(query.Stdout, "\n") {
		if line == "" {
			continue
		}
		pkg, rest, _ := strings.Cut(line, "\t")
		version, status, ok := strings.Cut(rest, "\t")
		if !ok || pkg == "" || status == "" || strings.Contains(status, "\t") || (status == "installed" && version == "") {
			res.addNote("Ignored malformed dpkg package records")
			continue
		}
		if status != "installed" {
			continue
		}
		for _, id := range catalog.ToolForDEB(pkg) {
			in := dpkgInstallation(id, pkg)
			in.Version = version
			res.Installations = append(res.Installations, in)
		}
	}
	return res.finish()
}

func dpkgInstallation(toolID, pkg string) model.Installation {
	return model.Installation{
		ToolID:   toolID,
		Key:      "dpkg:" + toolID + ":" + pkg,
		Manager:  "dpkg",
		Method:   model.MethodDPKGPackage,
		Package:  pkg,
		Scope:    model.ScopeSystem,
		Evidence: "Debian package " + pkg,
	}
}

// dpkgOwners batches the search: dpkg-query -S reads the system's package file
// lists on every invocation. Alternatives like /usr/bin/java may only have an
// owner for the resolved target.
func dpkgOwners(ctx context.Context, env *Env, host model.Host, candidates []pathCandidate) (map[string]string, error) {
	if _, ok := platform.Manager(host, "dpkg"); !ok || len(candidates) == 0 {
		return nil, nil
	}
	path, err := env.Runner.LookPath("dpkg-query")
	if err != nil {
		return nil, nil
	}
	args := []string{"-S"}
	owners := make(map[string]string)
	for _, c := range candidates {
		for _, file := range []string{c.found, c.canonical} {
			// -S interprets glob metacharacters even without a shell.
			if _, seen := owners[file]; seen || strings.ContainsAny(file, "*?[\\\n") {
				continue
			}
			owners[file] = ""
			args = append(args, file)
		}
	}
	if len(owners) == 0 {
		return nil, nil
	}
	query := env.Runner.Run(ctx, Command{Path: path, Args: args, Timeout: 10 * time.Second})
	if query.TimedOut {
		return nil, fmt.Errorf("dpkg ownership lookup timed out")
	}
	if query.Err != nil {
		return nil, fmt.Errorf("dpkg ownership lookup failed: %w", query.Err)
	}
	// Exit 1 means at least one path was unowned; other matches remain valid.
	if query.ExitCode != 0 && query.ExitCode != 1 {
		return nil, fmt.Errorf("dpkg ownership lookup exited %d", query.ExitCode)
	}
	for line := range strings.SplitSeq(query.Stdout, "\n") {
		pkg, file, ok := strings.Cut(line, ": ")
		if _, requested := owners[file]; !ok || !requested || strings.ContainsAny(pkg, " ,") {
			continue // Ignore diversions and ambiguous ownership.
		}
		owners[file] = pkg
	}
	return owners, nil
}
