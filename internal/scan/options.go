package scan

import (
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"time"

	"tooldex/internal/probe"
)

// Options configures a scan. Use DefaultOptions and override fields in tests.
type Options struct {
	OS            string
	Home          string
	Getenv        func(string) string
	Runner        probe.Runner
	PathDirs      []string
	IncludeSystem bool
	Now           func() time.Time

	OSRelease    []byte
	Hostname     string
	Architecture string
	Kernel       string
}

// DefaultOptions reads the current process environment. It never mutates the
// machine or requires elevated privileges.
func DefaultOptions() Options {
	home, _ := os.UserHomeDir()
	hostname, _ := os.Hostname()
	var osRelease, kernelBytes []byte
	if runtime.GOOS == "linux" {
		osRelease, _ = os.ReadFile("/etc/os-release")
		kernelBytes, _ = os.ReadFile("/proc/sys/kernel/osrelease")
	}
	return Options{
		OS:            runtime.GOOS,
		Home:          home,
		Getenv:        os.Getenv,
		Runner:        probe.ExecRunner{},
		IncludeSystem: true,
		Now:           time.Now,
		OSRelease:     osRelease,
		Hostname:      hostname,
		Architecture:  runtime.GOARCH,
		Kernel:        strings.TrimSpace(string(kernelBytes)),
	}
}

// DefaultPathDirs uses PATH only to order known global locations. Shells
// and package scripts routinely prepend project-local directories to PATH.
func DefaultPathDirs(home string, getenv func(string) string, includeSystem bool) []string {
	return defaultPathDirsForOS(home, getenv, includeSystem, runtime.GOOS)
}

func defaultPathDirsForOS(home string, getenv func(string) string, includeSystem bool, operatingSystem string) []string {
	if getenv == nil {
		getenv = os.Getenv
	}
	var dirs []string
	seen := map[string]bool{}
	add := func(p string) {
		if !filepath.IsAbs(p) {
			return
		}
		p = filepath.Clean(p)
		if p == "/" || strings.Contains(p+"/", "/node_modules/") ||
			strings.Contains(p+"/", "/.venv/") || strings.Contains(p+"/", "/venv/") {
			return
		}
		if seen[p] {
			return
		}
		seen[p] = true
		dirs = append(dirs, p)
	}
	expand := func(p string) string {
		if p == "~" {
			return home
		}
		if strings.HasPrefix(p, "~/") {
			return filepath.Join(home, p[2:])
		}
		return p
	}

	if !filepath.IsAbs(home) || filepath.Clean(home) == "/" {
		// Keep home-relative defaults out of the working directory.
		home = ""
	}

	// User-global locations, including version managers and language installers
	// that commonly live outside PATH in non-interactive shells.
	cargoHome := expand(getenv("CARGO_HOME"))
	if cargoHome == "" {
		cargoHome = filepath.Join(home, ".cargo")
	}
	gopath := expand(getenv("GOPATH"))
	if gopath == "" {
		gopath = filepath.Join(home, "go")
	}
	bunInstall := expand(getenv("BUN_INSTALL"))
	if bunInstall == "" {
		bunInstall = filepath.Join(home, ".bun")
	}
	denoInstall := expand(getenv("DENO_INSTALL"))
	if denoInstall == "" {
		denoInstall = filepath.Join(home, ".deno")
	}
	pnpmHome := expand(getenv("PNPM_HOME"))
	if pnpmHome == "" {
		pnpmHome = filepath.Join(home, ".local", "share", "pnpm")
		if operatingSystem == "darwin" {
			pnpmHome = filepath.Join(home, "Library", "pnpm")
		}
	}
	for _, p := range []string{
		filepath.Join(home, ".local", "bin"),
		filepath.Join(home, ".opencode", "bin"),
		filepath.Join(home, ".pi", "agent", "bin"),
		filepath.Join(home, ".claude", "local"),
		filepath.Join(home, ".codex", "bin"),
		filepath.Join(home, ".hermes", "hermes-agent", ".hermes", "bin"),
		filepath.Join(home, ".hermes", "bin"),
		filepath.Join(home, ".dotnet"),
		filepath.Join(home, ".sdkman", "candidates", "java", "current", "bin"),
		filepath.Join(home, ".sdkman", "candidates", "maven", "current", "bin"),
		filepath.Join(home, ".sdkman", "candidates", "gradle", "current", "bin"),
		filepath.Join(home, ".sdkman", "candidates", "kotlin", "current", "bin"),
		filepath.Join(home, ".sdkman", "candidates", "scala", "current", "bin"),
		filepath.Join(home, ".local", "share", "JetBrains", "Toolbox", "bin"),
		filepath.Join(home, ".local", "share", "JetBrains", "Toolbox", "scripts"),
		filepath.Join(home, "bin"),
		filepath.Join(cargoHome, "bin"),
		filepath.Join(gopath, "bin"),
		filepath.Join(bunInstall, "bin"),
		filepath.Join(denoInstall, "bin"),
		filepath.Join(home, ".volta", "bin"),
		filepath.Join(home, ".asdf", "shims"),
		filepath.Join(home, ".asdf", "bin"),
		filepath.Join(home, ".local", "share", "fnm"),
		filepath.Join(home, ".pyenv", "shims"),
		filepath.Join(home, ".local", "share", "mise", "shims"),
		filepath.Join(home, ".yarn", "bin"),
		pnpmHome,
	} {
		add(p)
	}

	if includeSystem {
		systemDirs := []string{
			"/usr/local/bin",
			"/usr/local/go/bin",
			"/usr/local/cargo/bin",
			"/usr/bin",
			"/snap/bin",
			"/home/linuxbrew/.linuxbrew/bin",
		}
		if operatingSystem == "darwin" {
			systemDirs = []string{"/usr/bin", "/usr/local/bin", "/usr/local/sbin", "/usr/local/go/bin", "/opt/homebrew/bin", "/opt/homebrew/sbin"}
		}
		for _, p := range systemDirs {
			add(p)
		}
	}
	var ordered []string
	for _, path := range filepath.SplitList(getenv("PATH")) {
		path = filepath.Clean(path)
		if seen[path] {
			ordered = append(ordered, path)
			delete(seen, path)
		}
	}
	for _, path := range dirs {
		if seen[path] {
			ordered = append(ordered, path)
		}
	}
	return ordered
}
