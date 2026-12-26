package probe

import (
	"bytes"
	"context"
	"errors"
	"os"
	"os/exec"
	"path/filepath"
	"syscall"
	"time"
)

// Command is one read-only command invocation.
type Command struct {
	Path    string
	Args    []string
	Timeout time.Duration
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
	return !r.TimedOut && r.Err == nil && r.ExitCode == 0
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

// Only run system installations. Discovery of user binaries is metadata-only.
func trustedCommand(path string) (string, bool) {
	if filepath.Clean(path) != path {
		return "", false
	}
	switch filepath.Dir(path) {
	case "/usr/bin", "/usr/sbin", "/usr/local/bin", "/usr/local/go/bin", "/usr/local/cargo/bin":
	default:
		return "", false
	}
	target, err := filepath.EvalSymlinks(path)
	if err != nil || !isWithin(target, "/usr") || !isExecutableFile(target) || isCorepackTarget(target) {
		return "", false
	}
	for _, start := range []string{target, filepath.Dir(path)} {
		for p := start; p != "/"; p = filepath.Dir(p) {
			info, err := os.Lstat(p)
			if err != nil || info.Mode()&os.ModeSymlink != 0 || info.Mode().Perm()&0022 != 0 {
				return "", false
			}
			stat, ok := info.Sys().(*syscall.Stat_t)
			if !ok || stat.Uid != 0 {
				return "", false
			}
		}
	}
	return target, true
}

type boundedOutput struct {
	buf      bytes.Buffer
	limit    int
	exceeded bool
}

func (b *boundedOutput) Write(p []byte) (int, error) {
	n := min(len(p), b.limit-b.buf.Len())
	b.exceeded = b.exceeded || n < len(p)
	b.buf.Write(p[:n])
	return len(p), nil
}

// Run executes the command with a timeout. A non-zero exit is reported in
// ExitCode with Err nil; timeouts and start failures set Err.
func (ExecRunner) Run(ctx context.Context, cmd Command) CmdResult {
	target, ok := trustedCommand(cmd.Path)
	if !ok {
		return CmdResult{Err: errors.New("command outside trusted system locations")}
	}
	return runCommand(ctx, target, cmd)
}

func runCommand(ctx context.Context, target string, cmd Command) CmdResult {
	timeout := cmd.Timeout
	if timeout <= 0 {
		timeout = 10 * time.Second
	}
	runCtx, cancel := context.WithTimeout(ctx, timeout)
	defer cancel()

	// Execute the verified target while preserving argv[0] for multicall binaries.
	c := exec.CommandContext(runCtx, target, cmd.Args...)
	c.Args[0] = cmd.Path
	c.Dir = "/"
	c.Env = []string{"PATH=/usr/bin:/bin", "TERM=dumb", "NO_COLOR=1", "CI=1", "LC_ALL=C", "COREPACK_ENABLE_NETWORK=0", "GOTOOLCHAIN=local"}
	for _, key := range []string{"HOME", "XDG_DATA_HOME", "XDG_CONFIG_HOME", "XDG_RUNTIME_DIR"} {
		if value := os.Getenv(key); filepath.IsAbs(value) {
			c.Env = append(c.Env, key+"="+value)
		}
	}
	c.SysProcAttr = &syscall.SysProcAttr{Setpgid: true}
	c.Cancel = func() error {
		if err := syscall.Kill(-c.Process.Pid, syscall.SIGKILL); err != nil {
			return c.Process.Kill()
		}
		return nil
	}
	c.WaitDelay = 250 * time.Millisecond

	stdout := boundedOutput{limit: 64 << 10}
	if len(cmd.Args) > 0 && (cmd.Args[0] == "-qa" || cmd.Args[0] == "-W" || cmd.Args[0] == "list") {
		stdout.limit = 8 << 20
	}
	stderr := boundedOutput{limit: 64 << 10}
	c.Stdout = &stdout
	c.Stderr = &stderr

	err := c.Run()
	res := CmdResult{Stdout: stdout.buf.String(), Stderr: stderr.buf.String()}
	if runCtx.Err() != nil {
		res.Err = runCtx.Err()
		res.TimedOut = res.Err == context.DeadlineExceeded
		return res
	}
	if stdout.exceeded || stderr.exceeded {
		return CmdResult{Err: errors.New("command output exceeded limit")}
	}
	if err == nil {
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

// LookPath resolves system probes independently of the caller's PATH.
func (ExecRunner) LookPath(name string) (string, error) {
	if filepath.Base(name) == name {
		for _, dir := range []string{"/usr/bin", "/usr/sbin", "/usr/local/bin"} {
			path := filepath.Join(dir, name)
			if _, ok := trustedCommand(path); ok {
				return path, nil
			}
		}
	}
	return "", exec.ErrNotFound
}
