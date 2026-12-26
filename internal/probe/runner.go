package probe

import (
	"bytes"
	"context"
	"errors"
	"os"
	"os/exec"
	"time"
)

// Command is one read-only command invocation.
type Command struct {
	Path    string
	Args    []string
	Timeout time.Duration
	// Env contains extra KEY=VALUE entries appended to the current environment.
	Env []string
}

// CmdResult captures a finished command without hiding non-zero exits.
type CmdResult struct {
	Stdout   string
	Stderr   string
	ExitCode int
	Err      error
	TimedOut bool
}

// OK reports whether the command started and exited successfully.
func (r CmdResult) OK() bool {
	return r.Err == nil && r.ExitCode == 0
}

// Output returns stdout for successful commands, otherwise whatever diagnostic
// text is most useful.
func (r CmdResult) Output() string {
	if r.Stdout != "" {
		return r.Stdout
	}
	return r.Stderr
}

// Runner is the only way probes execute external commands. Tests substitute a
// fake runner so no test depends on installed host tools.
type Runner interface {
	Run(ctx context.Context, cmd Command) CmdResult
	LookPath(name string) (string, error)
}

// ExecRunner runs real local commands. It never invokes a shell.
type ExecRunner struct{}

// Run executes the command with a timeout. A non-zero exit is reported in
// ExitCode with Err nil; timeouts and start failures set Err.
func (ExecRunner) Run(ctx context.Context, cmd Command) CmdResult {
	if cmd.Path == "" {
		return CmdResult{Err: errors.New("empty command path")}
	}
	timeout := cmd.Timeout
	if timeout <= 0 {
		timeout = 10 * time.Second
	}
	runCtx, cancel := context.WithTimeout(ctx, timeout)
	defer cancel()

	c := exec.CommandContext(runCtx, cmd.Path, cmd.Args...)
	env := os.Environ()
	env = append(env, "TERM=dumb", "NO_COLOR=1", "CI=1")
	env = append(env, cmd.Env...)
	c.Env = env

	var stdout, stderr bytes.Buffer
	c.Stdout = &stdout
	c.Stderr = &stderr

	err := c.Run()
	res := CmdResult{Stdout: stdout.String(), Stderr: stderr.String()}
	if err == nil {
		return res
	}
	if runCtx.Err() == context.DeadlineExceeded {
		res.Err = context.DeadlineExceeded
		res.TimedOut = true
		return res
	}
	var exitErr *exec.ExitError
	if errors.As(err, &exitErr) {
		res.ExitCode = exitErr.ExitCode()
		return res
	}
	res.Err = err
	return res
}

// LookPath resolves a command on PATH.
func (ExecRunner) LookPath(name string) (string, error) {
	return exec.LookPath(name)
}
