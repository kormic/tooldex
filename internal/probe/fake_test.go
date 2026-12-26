package probe

import (
	"context"
	"fmt"
	"strings"
	"sync"

	"tooldex/internal/model"
)

type fakeCall struct {
	Path string
	Args []string
}

type fakeRunner struct {
	mu        sync.Mutex
	paths     map[string]string
	responses map[string]CmdResult
	calls     []fakeCall
}

func newFakeRunner() *fakeRunner {
	return &fakeRunner{
		paths:     map[string]string{},
		responses: map[string]CmdResult{},
	}
}

func fakeKey(path string, args []string) string {
	return path + "\x00" + strings.Join(args, "\x00")
}

func (f *fakeRunner) setPath(name, path string) {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.paths[name] = path
}

func (f *fakeRunner) on(path string, args []string, res CmdResult) {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.responses[fakeKey(path, args)] = res
}

func (f *fakeRunner) LookPath(name string) (string, error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	if p, ok := f.paths[name]; ok {
		return p, nil
	}
	return "", fmt.Errorf("fake: %s not found", name)
}

func (f *fakeRunner) Run(ctx context.Context, cmd Command) CmdResult {
	f.mu.Lock()
	f.calls = append(f.calls, fakeCall{Path: cmd.Path, Args: append([]string(nil), cmd.Args...)})
	res, ok := f.responses[fakeKey(cmd.Path, cmd.Args)]
	f.mu.Unlock()
	if !ok {
		// Most probes treat a non-zero exit as "not owned / no version"; this
		// default keeps unrelated ownership lookups quiet in tests.
		return CmdResult{ExitCode: 1}
	}
	return res
}

func (f *fakeRunner) called(path string) bool {
	f.mu.Lock()
	defer f.mu.Unlock()
	for _, c := range f.calls {
		if c.Path == path {
			return true
		}
	}
	return false
}

func okResult(stdout string) CmdResult {
	return CmdResult{Stdout: stdout}
}

func testEnv(home string, runner Runner, pathDirs []string, vars map[string]string) *Env {
	if vars == nil {
		vars = map[string]string{}
	}
	return &Env{
		Home:     home,
		Getenv:   func(k string) string { return vars[k] },
		Runner:   runner,
		PathDirs: pathDirs,
	}
}

func hostWith(ids ...string) model.Host {
	h := model.Host{Distro: "Test Linux"}
	for _, id := range ids {
		h.PackageManagers = append(h.PackageManagers, model.PackageManager{ID: id, Name: id, Available: true, Native: true})
	}
	return h
}
