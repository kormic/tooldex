package probe

import (
	"context"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

// Reuse the Go test executable so the tests need no host utilities.
func TestCommandHelper(t *testing.T) {
	switch os.Args[len(os.Args)-1] {
	case "check-env":
		dir, err := os.Getwd()
		if err != nil || dir != "/" || os.Getenv("TOOLDEX_TEST_SECRET") != "" ||
			os.Getenv("PATH") != "/usr/bin:/bin" || os.Getenv("LC_ALL") != "C" {
			t.Fatal("unexpected child environment")
		}
	case "overflow":
		fmt.Fprint(os.Stderr, strings.Repeat("x", 65537))
	case "timeout":
		time.Sleep(10 * time.Second)
	}
}

func TestCommandIsolation(t *testing.T) {
	self, err := os.Executable()
	if err != nil {
		t.Fatal(err)
	}
	t.Setenv("TOOLDEX_TEST_SECRET", "must stay in parent")
	t.Setenv("PATH", t.TempDir())
	run := func(mode string, timeout time.Duration) CmdResult {
		return runCommand(context.Background(), self, Command{
			Path: self, Args: []string{"-test.run=^TestCommandHelper$", "--", mode}, Timeout: timeout,
		})
	}
	if res := run("check-env", 5*time.Second); !res.OK() {
		t.Fatalf("isolation check failed: %+v", res)
	}
	if res := run("overflow", 5*time.Second); res.Err == nil || res.Stderr != "" {
		t.Fatal("oversized diagnostics were accepted")
	}
	if res := run("timeout", 100*time.Millisecond); !res.TimedOut || res.OK() {
		t.Fatalf("expected timeout, got %+v", res)
	}
}

func TestRunnerRejectsUserBinaries(t *testing.T) {
	dir := t.TempDir()
	path := filepath.Join(dir, "tooldex-test-helper")
	writeTestFile(t, path, "not a system program", 0755)
	t.Setenv("PATH", dir)
	runner := ExecRunner{}
	if _, err := runner.LookPath(filepath.Base(path)); err == nil {
		t.Error("resolved command from inherited PATH")
	}
	if res := runner.Run(context.Background(), Command{Path: path}); res.Err == nil || !strings.Contains(res.Err.Error(), "trusted") {
		t.Errorf("user binary was not blocked: %+v", res)
	}
}
