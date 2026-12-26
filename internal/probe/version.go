package probe

import (
	"context"
	"regexp"
	"strings"
	"time"
)

// extractVersion finds a version-like value using pattern. Group 1 is used
// when present, otherwise the whole match.
func extractVersion(output string, pattern *regexp.Regexp) string {
	if pattern == nil {
		return ""
	}
	m := pattern.FindStringSubmatch(output)
	if len(m) == 0 {
		return ""
	}
	v := m[0]
	if len(m) > 1 {
		v = m[1]
	}
	v = strings.TrimSpace(v)
	v = strings.TrimLeft(v, "vV")
	v = strings.Trim(v, "()[],;")
	// Keep only a sane leading version-ish token if a pattern accidentally
	// captured trailing prose.
	if i := strings.IndexAny(v, " \t\r\n"); i >= 0 {
		v = v[:i]
	}
	return v
}

// runVersion executes a catalog-declared version command with a hard timeout.
// Failure returns an empty version; a missing version never invalidates a
// detected installation.
func runVersion(ctx context.Context, env *Env, binaryPath string, args []string, pattern *regexp.Regexp, timeoutMS int) string {
	if len(args) == 0 {
		return ""
	}
	timeout := 2500 * time.Millisecond
	if timeoutMS > 0 {
		timeout = time.Duration(timeoutMS) * time.Millisecond
	}
	res := env.Runner.Run(ctx, Command{
		Path:    binaryPath,
		Args:    args,
		Timeout: timeout,
	})
	if res.TimedOut || res.Err != nil {
		return ""
	}
	return extractVersion(res.Output(), pattern)
}
