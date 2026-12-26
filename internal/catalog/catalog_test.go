package catalog

import (
	"slices"
	"testing"
)

func TestCatalogValid(t *testing.T) {
	if err := Validate(); err != nil {
		t.Fatalf("catalog invalid: %v", err)
	}
	ids := map[string]bool{}
	for _, d := range All() {
		if ids[d.ID] {
			t.Errorf("duplicate id %q", d.ID)
		}
		ids[d.ID] = true
	}
	for _, want := range []string{
		"node", "npm", "pnpm", "yarn", "nvm", "typescript", "angular-cli", "ollama", "opencode",
		"docker", "podman", "dotnet", "java", "maven", "gradle", "codex", "claude-code", "hermes", "pi",
		"intellij-idea", "pycharm", "android-studio", "bruno", "insomnia", "yaak", "httpie",
	} {
		if !ids[want] {
			t.Errorf("catalog missing %q", want)
		}
	}
}

func TestAllReturnsCopyOfSlice(t *testing.T) {
	a := All()
	a[0].Name = "mutated"
	b := All()
	if b[0].Name == "mutated" {
		t.Fatalf("All returned the backing slice")
	}
}

func TestRPMToolMapping(t *testing.T) {
	cases := []struct {
		pkg  string
		want []string
	}{
		{"nodejs", []string{"node"}},
		{"nodejs22", []string{"node"}},
		{"nodejs-devel", nil},
		{"npm", []string{"npm"}},
		{"yarnpkg", []string{"yarn"}},
		{"docker-ce", []string{"docker"}},
		{"docker", []string{"docker"}},
		{"moby-engine", []string{"docker"}},
		{"podman", []string{"podman"}},
		{"podman-remote", []string{"podman"}},
		{"golang", []string{"go"}},
		{"git", []string{"git"}},
		{"git-core", nil},
		{"ollama", []string{"ollama"}},
		{"opencode", []string{"opencode"}},
		{"opencode-bin", []string{"opencode"}},
		{"python3", []string{"python"}},
		{"python3.14", []string{"python"}},
		{"python2", nil},
		{"dotnet-sdk-8.0", []string{"dotnet"}},
		{"dotnet-runtime-8.0", []string{"dotnet"}},
		{"dotnet-host", []string{"dotnet"}},
		{"java-25-openjdk-headless", []string{"java"}},
		{"java-25-openjdk-crypto-adapter", []string{"java"}},
		{"java-1.8.0-openjdk-devel", []string{"java"}},
		{"java-latest-openjdk", []string{"java"}},
		{"php-cli", []string{"php"}},
		{"luajit", []string{"lua"}},
		{"emacs-filesystem", nil},
		{"some-unrelated-package", nil},
	}
	for _, tc := range cases {
		got := ToolForRPM(tc.pkg)
		if !slices.Equal(got, tc.want) {
			t.Errorf("ToolForRPM(%q) = %v, want %v", tc.pkg, got, tc.want)
		}
	}
}

func TestDebianToolMapping(t *testing.T) {
	for pkg, want := range map[string]string{
		"nodejs": "node", "npm": "npm", "yarnpkg": "yarn", "node-typescript": "typescript",
		"python3": "python", "python3.12-minimal": "python", "python3-pip": "pip", "pipx": "pipx",
		"golang-go": "go", "golang-1.24-go": "go", "rustc": "rust", "cargo": "cargo",
		"openjdk-21-jre-headless:amd64": "java", "openjdk-17-jdk": "java", "default-jre": "java",
		"dotnet-sdk-8.0": "dotnet", "ruby3.3": "ruby", "php8.3-cli": "php", "lua5.4": "lua",
		"docker.io": "docker", "docker-ce-cli": "docker", "podman": "podman",
		"git": "git", "gh": "gh", "code": "vscode", "codium": "vscodium", "emacs-nox": "emacs",
		"neovim": "neovim", "httpie": "httpie",
	} {
		if got := ToolForDEB(pkg); !slices.Equal(got, []string{want}) {
			t.Errorf("ToolForDEB(%q) = %v, want %s", pkg, got, want)
		}
	}
	for _, pkg := range []string{
		"nodejs-doc", "libnode-dev", "node", "cmdtest", "python3.12-venv", "python3-dev",
		"python3-pip-whl", "golang-1.24-src", "golang-github-cli-dev", "openjdk-17-doc",
		"php8.3-common", "docker", "docker-compose-plugin", "podman-docker", "git-man",
		"swift", "vite", "emacs-common", "neovim-runtime", "liblua5.4-0:amd64",
	} {
		if got := ToolForDEB(pkg); len(got) != 0 {
			t.Errorf("unrelated Debian package %q matched %v", pkg, got)
		}
	}
}

func TestNPMAndFlatpakMapping(t *testing.T) {
	if got := ToolForNPMPackage("@angular/cli"); !slices.Equal(got, []string{"angular-cli"}) {
		t.Errorf("@angular/cli -> %v", got)
	}
	if got := ToolForNPMPackage("typescript"); !slices.Equal(got, []string{"typescript"}) {
		t.Errorf("typescript -> %v", got)
	}
	if got := ToolForNPMPackage("opencode-ai"); !slices.Equal(got, []string{"opencode"}) {
		t.Errorf("opencode-ai -> %v", got)
	}
	for pkg, want := range map[string]string{
		"@openai/codex":                   "codex",
		"@anthropic-ai/claude-code":       "claude-code",
		"@earendil-works/pi-coding-agent": "pi",
		"@mariozechner/pi-coding-agent":   "pi",
		"@google/gemini-cli":              "gemini-cli",
		"@github/copilot":                 "copilot-cli",
		"@ampcode/cli":                    "amp",
		"@usebruno/cli":                   "bruno",
	} {
		if got := ToolForNPMPackage(pkg); !slices.Equal(got, []string{want}) {
			t.Errorf("%s -> %v, want %s", pkg, got, want)
		}
	}
	if got := ToolForNPMPackage("react"); got != nil {
		t.Errorf("react is not a global tool in v1: %v", got)
	}
	if got := ToolForNPMPackage("unknown"); got != nil {
		t.Errorf("unknown npm package -> %v", got)
	}
	if got := ToolForFlatpak("com.visualstudio.code"); !slices.Equal(got, []string{"vscode"}) {
		t.Errorf("vscode flatpak -> %v", got)
	}
	if got := ToolForFlatpak("com.getpostman.Postman"); !slices.Equal(got, []string{"postman"}) {
		t.Errorf("postman flatpak -> %v", got)
	}
	for appID, want := range map[string]string{
		"com.usebruno.Bruno":                   "bruno",
		"rest.insomnia.Insomnia":               "insomnia",
		"app.yaak.Yaak":                        "yaak",
		"com.jetbrains.GoLand":                 "goland",
		"com.jetbrains.PyCharm-Community":      "pycharm",
		"com.jetbrains.IntelliJ-IDEA-Ultimate": "intellij-idea",
		"com.google.AndroidStudio":             "android-studio",
		"org.gnu.emacs":                        "emacs",
	} {
		if got := ToolForFlatpak(appID); !slices.Equal(got, []string{want}) {
			t.Errorf("%s -> %v, want %s", appID, got, want)
		}
	}
	if got := ToolForFlatpak("org.example.Unknown"); got != nil {
		t.Errorf("unknown flatpak -> %v", got)
	}
	for code, want := range map[string]string{
		"IU": "intellij-idea",
		"IC": "intellij-idea",
		"PC": "pycharm",
		"PY": "pycharm",
		"GO": "goland",
		"AI": "android-studio",
		"RR": "rustrover",
		"QA": "aqua",
	} {
		if got := ToolForJetBrainsProduct(code); !slices.Equal(got, []string{want}) {
			t.Errorf("JetBrains code %s -> %v, want %s", code, got, want)
		}
	}
	if got := ToolForJetBrainsProduct(""); got != nil {
		t.Errorf("empty JetBrains code -> %v", got)
	}
}

func TestVersionSpec(t *testing.T) {
	defs := map[string]Definition{}
	for _, d := range All() {
		defs[d.ID] = d
	}
	args, re, timeout, ok := VersionSpec(defs["node"], "node")
	if !ok || len(args) != 1 || args[0] != "--version" || timeout != 0 {
		t.Fatalf("node spec = %v %v %d %v", args, re, timeout, ok)
	}
	if got := re.FindStringSubmatch("v22.14.0\n"); len(got) < 2 || got[1] != "22.14.0" {
		t.Errorf("node version match = %v", got)
	}

	args, re, timeout, ok = VersionSpec(defs["angular-cli"], "ng")
	if !ok || len(args) != 1 || args[0] != "version" || timeout != 6000 {
		t.Fatalf("angular spec = %v %v %d %v", args, re, timeout, ok)
	}
	if got := re.FindStringSubmatch("Angular CLI: 20.1.2\nNode: 22.14.0\n"); len(got) < 2 || got[1] != "20.1.2" {
		t.Errorf("angular version match = %v", got)
	}

	args, re, _, ok = VersionSpec(defs["go"], "go")
	if !ok || len(args) != 1 || args[0] != "version" {
		t.Fatalf("go spec = %v %v %v", args, re, ok)
	}
	if got := re.FindStringSubmatch("go version go1.27.5 linux/amd64\n"); len(got) < 2 || got[1] != "1.27.5" {
		t.Errorf("go version match = %v", got)
	}

	args, re, _, ok = VersionSpec(defs["opencode"], "opencode")
	if !ok || len(args) != 1 || args[0] != "--version" {
		t.Fatalf("opencode spec = %v %v %v", args, re, ok)
	}
	if got := re.FindStringSubmatch("opencode v2.6.7\n"); len(got) < 2 || got[1] != "2.6.7" {
		t.Errorf("opencode version match = %v", got)
	}

	args, re, _, ok = VersionSpec(defs["java"], "java")
	if !ok || len(args) != 1 || args[0] != "-version" {
		t.Fatalf("java spec = %v %v %v", args, re, ok)
	}
	if got := re.FindStringSubmatch("openjdk version \"25.0.5.1\" 2026-11-17\n"); len(got) < 2 || got[1] != "25.0.5.1" {
		t.Errorf("java version match = %v", got)
	}

	args, re, _, ok = VersionSpec(defs["elixir"], "elixir")
	if !ok || len(args) != 1 || args[0] != "--version" {
		t.Fatalf("elixir spec = %v %v %v", args, re, ok)
	}
	if got := re.FindStringSubmatch("Erlang/OTP 27 [erts-15.1.2]\n\nElixir 1.17.3 (compiled with Erlang/OTP 27)\n"); len(got) < 2 || got[1] != "1.17.3" {
		t.Errorf("elixir version match = %v", got)
	}

	args, re, _, ok = VersionSpec(defs["maven"], "mvn")
	if !ok || len(args) != 1 || args[0] != "--version" {
		t.Fatalf("maven spec = %v %v %v", args, re, ok)
	}
	if got := re.FindStringSubmatch("Apache Maven 3.9.9 (8e8579a9e76f7d015ee5ec7bfcdc97d260186937)\n"); len(got) < 2 || got[1] != "3.9.9" {
		t.Errorf("maven version match = %v", got)
	}

	if _, _, _, ok := VersionSpec(defs["nvm"], "nvm"); ok {
		t.Errorf("nvm has no binary version command")
	}
}
