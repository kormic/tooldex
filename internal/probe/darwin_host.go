package probe

import (
	"context"
	"strings"
	"time"
)

// RunDarwinHost reads host metadata using only fixed Apple utilities.
func RunDarwinHost(ctx context.Context, env *Env) (string, string, Result) {
	var result Result
	values := make([]string, 2)
	commands := []Command{
		{Path: "/usr/bin/sw_vers", Args: []string{"-productVersion"}, Timeout: 2 * time.Second},
		{Path: "/usr/bin/uname", Args: []string{"-r"}, Timeout: 2 * time.Second},
	}
	for i, command := range commands {
		out := env.Runner.Run(ctx, command)
		if !out.OK() || strings.TrimSpace(out.Stdout) == "" {
			result.addNote("could not read " + command.Path + " metadata")
			continue
		}
		values[i] = strings.TrimSpace(firstLine(out.Stdout))
	}
	return values[0], values[1], result.finish()
}
