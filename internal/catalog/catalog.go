// Package catalog holds the declarative ToolDex tool definitions.
//
// The catalog is intentionally data, not detection logic. Adding a tool should
// normally only require adding a Definition here; the probes consume package
// patterns, binary names, and global package names generically.
package catalog

import (
	"fmt"
	"regexp"
	"strings"
)

// Definition describes a development tool and every known way it is installed.
type Definition struct {
	ID          string
	Name        string
	Category    string
	Description string
	Aliases     []string

	// Binaries are looked up in PATH and standard global binary directories.
	Binaries []Binary

	// RPMPatterns are matched against installed RPM package names. Patterns
	// are anchored by the author (^...$). This covers versioned package names
	// such as nodejs22 without listing every release forever.
	RPMPatterns []string

	// FlatpakIDs are application IDs reported by `flatpak list`.
	FlatpakIDs []string

	// NPMPackages are package names that can be installed globally with npm,
	// pnpm, Yarn, or Bun.
	NPMPackages []NPMPackage

	// JetBrainsCodes are product codes from JetBrains product-info.json
	// (for example "IU" for IntelliJ IDEA Ultimate or "PC" for PyCharm
	// Community).
	JetBrainsCodes []string

	// VersionRegex overrides the default version-number regex for all binaries
	// of this tool unless a Binary specifies its own.
	VersionRegex string
}

// Binary describes an executable that identifies a tool.
type Binary struct {
	Name        string
	VersionArgs []string
	// VersionRegex overrides the default version-number regex when set.
	VersionRegex string
	// TimeoutMS overrides the default version-command timeout when > 0.
	TimeoutMS int
}

// NPMPackage maps a globally installed Node package to a tool.
type NPMPackage struct {
	Name string
	// Binaries are optional hints used only for tests/documentation; discovery
	// reads the package's own package.json "bin" field where possible.
	Binaries []string
}

// CategoryOrder controls category presentation in the TUI and reports.
var CategoryOrder = []string{
	"Runtime",
	"Package manager",
	"Version manager",
	"JavaScript tooling",
	"Language toolchain",
	"Container",
	"AI",
	"Version control",
	"Editor / IDE",
	"API client",
}

const defaultVersionPattern = `(\d+\.\d+(?:\.\d+)?(?:[-.+~][0-9A-Za-z]+)*)`

var rawDefinitions = []Definition{
	{
		ID: "node", Name: "Node.js", Category: "Runtime",
		Description: "JavaScript runtime",
		Aliases:     []string{"nodejs", "node"},
		Binaries:    []Binary{{Name: "node", VersionArgs: []string{"--version"}}},
		RPMPatterns: []string{`^nodejs([0-9]+)?$`},
	},
	{
		ID: "bun", Name: "Bun", Category: "Runtime",
		Description: "JavaScript runtime, bundler, and package manager",
		Binaries:    []Binary{{Name: "bun", VersionArgs: []string{"--version"}}},
		RPMPatterns: []string{`^bun$`},
	},
	{
		ID: "deno", Name: "Deno", Category: "Runtime",
		Description: "TypeScript-first JavaScript runtime",
		Binaries:    []Binary{{Name: "deno", VersionArgs: []string{"--version"}}},
		RPMPatterns: []string{`^deno$`},
	},
	{
		ID: "python", Name: "Python", Category: "Runtime",
		Description: "Python interpreter",
		Aliases:     []string{"python3"},
		Binaries:    []Binary{{Name: "python3", VersionArgs: []string{"--version"}}},
		RPMPatterns: []string{`^python3(\.[0-9]+)?$`},
	},
	{
		ID: "npm", Name: "npm", Category: "Package manager",
		Description: "Node package manager, usually bundled with Node.js",
		Binaries:    []Binary{{Name: "npm", VersionArgs: []string{"--version"}}},
		RPMPatterns: []string{`^npm$`},
		NPMPackages: []NPMPackage{{Name: "npm"}},
	},
	{
		ID: "pnpm", Name: "pnpm", Category: "Package manager",
		Description: "Fast, disk-space-efficient Node package manager",
		Binaries:    []Binary{{Name: "pnpm", VersionArgs: []string{"--version"}}},
		RPMPatterns: []string{`^pnpm$`},
		NPMPackages: []NPMPackage{{Name: "pnpm"}},
	},
	{
		ID: "yarn", Name: "Yarn", Category: "Package manager",
		Description: "Node package manager (classic or Berry)",
		Binaries:    []Binary{{Name: "yarn", VersionArgs: []string{"--version"}}},
		RPMPatterns: []string{`^(yarn|yarnpkg)$`},
		NPMPackages: []NPMPackage{{Name: "yarn"}},
	},
	{
		ID: "corepack", Name: "Corepack", Category: "Package manager",
		Description: "Node.js shim manager for npm, pnpm, and Yarn",
		Binaries:    []Binary{{Name: "corepack", VersionArgs: []string{"--version"}}},
		RPMPatterns: []string{`^corepack$`, `^nodejs-corepack$`},
		NPMPackages: []NPMPackage{{Name: "corepack"}},
	},
	{
		ID: "pip", Name: "pip", Category: "Package manager",
		Description: "Python package installer",
		Aliases:     []string{"pip3"},
		Binaries:    []Binary{{Name: "pip3", VersionArgs: []string{"--version"}}},
		RPMPatterns: []string{`^python3-pip$`},
	},
	{
		ID: "pipx", Name: "pipx", Category: "Package manager",
		Description: "Isolated Python application installer",
		Binaries:    []Binary{{Name: "pipx", VersionArgs: []string{"--version"}}},
		RPMPatterns: []string{`^pipx$`},
	},
	{
		ID: "uv", Name: "uv", Category: "Package manager",
		Description: "Fast Python package and project manager",
		Binaries:    []Binary{{Name: "uv", VersionArgs: []string{"--version"}}},
		RPMPatterns: []string{`^uv$`},
	},
	{
		ID: "cargo", Name: "Cargo", Category: "Package manager",
		Description: "Rust package manager and build tool",
		Binaries:    []Binary{{Name: "cargo", VersionArgs: []string{"--version"}}},
		RPMPatterns: []string{`^cargo$`},
	},
	{
		ID: "nvm", Name: "nvm", Category: "Version manager",
		Description: "Node Version Manager (shell function plus per-version Node installs)",
		RPMPatterns: []string{`^nvm$`},
	},
	{
		ID: "fnm", Name: "fnm", Category: "Version manager",
		Description: "Fast Node manager",
		Binaries:    []Binary{{Name: "fnm", VersionArgs: []string{"--version"}}},
		RPMPatterns: []string{`^fnm$`},
	},
	{
		ID: "volta", Name: "Volta", Category: "Version manager",
		Description: "Node toolchain manager",
		Binaries:    []Binary{{Name: "volta", VersionArgs: []string{"--version"}}},
		RPMPatterns: []string{`^volta$`},
	},
	{
		ID: "asdf", Name: "asdf", Category: "Version manager",
		Description: "Extensible multi-language version manager",
		Binaries:    []Binary{{Name: "asdf", VersionArgs: []string{"--version"}}},
		RPMPatterns: []string{`^asdf$`},
	},
	{
		ID: "mise", Name: "mise", Category: "Version manager",
		Description: "Polyglot runtime and tool version manager",
		Binaries:    []Binary{{Name: "mise", VersionArgs: []string{"--version"}}},
		RPMPatterns: []string{`^mise$`},
	},
	{
		ID: "pyenv", Name: "pyenv", Category: "Version manager",
		Description: "Python version manager",
		Binaries:    []Binary{{Name: "pyenv", VersionArgs: []string{"--version"}}},
		RPMPatterns: []string{`^pyenv$`},
	},
	{
		ID: "rustup", Name: "rustup", Category: "Version manager",
		Description: "Rust toolchain installer and version manager",
		Binaries:    []Binary{{Name: "rustup", VersionArgs: []string{"--version"}}},
		RPMPatterns: []string{`^rustup$`},
	},
	{
		ID: "typescript", Name: "TypeScript", Category: "JavaScript tooling",
		Description: "TypeScript compiler (tsc)",
		Aliases:     []string{"tsc"},
		Binaries:    []Binary{{Name: "tsc", VersionArgs: []string{"--version"}}},
		RPMPatterns: []string{`^(nodejs-)?typescript$`},
		NPMPackages: []NPMPackage{{Name: "typescript", Binaries: []string{"tsc"}}},
	},
	{
		ID: "angular-cli", Name: "Angular CLI", Category: "JavaScript tooling",
		Description: "Angular project scaffolding and development CLI",
		Aliases:     []string{"angular", "ng"},
		Binaries: []Binary{{
			Name:         "ng",
			VersionArgs:  []string{"version"},
			VersionRegex: `Angular CLI:\s*v?([0-9][^\s]*)`,
			TimeoutMS:    6000,
		}},
		RPMPatterns: []string{`^angular-cli$`},
		NPMPackages: []NPMPackage{{Name: "@angular/cli", Binaries: []string{"ng"}}},
	},
	{
		ID: "vue-cli", Name: "Vue CLI", Category: "JavaScript tooling",
		Description: "Vue.js project scaffolding CLI",
		Aliases:     []string{"vue"},
		Binaries:    []Binary{{Name: "vue", VersionArgs: []string{"--version"}}},
		RPMPatterns: []string{`^vue-cli$`},
		NPMPackages: []NPMPackage{{Name: "@vue/cli", Binaries: []string{"vue"}}},
	},
	{
		ID: "create-react-app", Name: "Create React App", Category: "JavaScript tooling",
		Description: "React project scaffolding CLI",
		Aliases:     []string{"cra"},
		Binaries:    []Binary{{Name: "create-react-app", VersionArgs: []string{"--version"}}},
		RPMPatterns: []string{`^create-react-app$`},
		NPMPackages: []NPMPackage{{Name: "create-react-app"}},
	},
	{
		ID: "vite", Name: "Vite", Category: "JavaScript tooling",
		Description: "Frontend build tool and dev server",
		Binaries:    []Binary{{Name: "vite", VersionArgs: []string{"--version"}}},
		RPMPatterns: []string{`^vite$`},
		NPMPackages: []NPMPackage{{Name: "vite", Binaries: []string{"vite"}}},
	},
	{
		ID: "go", Name: "Go", Category: "Language toolchain",
		Description: "Go compiler and toolchain",
		Aliases:     []string{"golang"},
		Binaries: []Binary{{
			Name:         "go",
			VersionArgs:  []string{"version"},
			VersionRegex: `(?m)\bgo(\d+\.\d+(?:\.\d+)?(?:[a-z0-9.]+)?)`,
		}},
		RPMPatterns: []string{`^golang([0-9.]+)?$`},
	},
	{
		ID: "rust", Name: "Rust", Category: "Language toolchain",
		Description: "Rust compiler (rustc)",
		Aliases:     []string{"rustc"},
		Binaries:    []Binary{{Name: "rustc", VersionArgs: []string{"--version"}}},
		RPMPatterns: []string{`^rust$`},
	},
	{
		ID: "dotnet", Name: ".NET", Category: "Language toolchain",
		Description: ".NET SDK and runtime (dotnet CLI)",
		Aliases:     []string{"dotnet", "dotnet-sdk", "csharp", "c#"},
		Binaries:    []Binary{{Name: "dotnet", VersionArgs: []string{"--version"}}},
		RPMPatterns: []string{`^dotnet(-(sdk|runtime|host|hostfxr|templates|apphost-pack|targeting-pack)(-[0-9.]+)?)?$`},
	},
	{
		ID: "java", Name: "Java", Category: "Language toolchain",
		Description: "Java runtime and development kit",
		Aliases:     []string{"jdk", "jre", "openjdk"},
		Binaries: []Binary{{
			Name:         "java",
			VersionArgs:  []string{"-version"},
			VersionRegex: `(?m)(?:openjdk|java)\s+(?:version\s+)?"?([0-9][0-9A-Za-z._+~-]*)`,
		}},
		RPMPatterns: []string{`^java-(latest|[0-9]+|1\.[0-9.]+)-openjdk(?:-[a-z0-9-]+)?$`},
	},
	{
		ID: "kotlin", Name: "Kotlin", Category: "Language toolchain",
		Description: "Kotlin compiler and toolchain",
		Aliases:     []string{"kotlinc"},
		Binaries: []Binary{{
			Name:         "kotlinc",
			VersionArgs:  []string{"-version"},
			VersionRegex: `(?i)kotlinc(?:-jvm)?\s+v?([0-9][^\s]*)`,
		}},
		RPMPatterns: []string{`^kotlin$`},
	},
	{
		ID: "scala", Name: "Scala", Category: "Language toolchain",
		Description: "Scala language toolchain",
		Aliases:     []string{"scalac"},
		Binaries: []Binary{{
			Name:         "scala",
			VersionArgs:  []string{"-version"},
			VersionRegex: `(?i)version\s+([0-9][^\s]*)`,
		}},
		RPMPatterns: []string{`^scala$`},
	},
	{
		ID: "maven", Name: "Apache Maven", Category: "Language toolchain",
		Description: "Java project build and dependency management tool",
		Aliases:     []string{"mvn"},
		Binaries: []Binary{{
			Name:         "mvn",
			VersionArgs:  []string{"--version"},
			VersionRegex: `Apache Maven\s+([0-9][^\s]*)`,
		}},
		RPMPatterns: []string{`^maven[0-9]*$`},
	},
	{
		ID: "gradle", Name: "Gradle", Category: "Language toolchain",
		Description: "Build automation tool for JVM and multi-language projects",
		Binaries: []Binary{{
			Name:         "gradle",
			VersionArgs:  []string{"--version"},
			VersionRegex: `(?m)^Gradle\s+([0-9][^\s]*)`,
		}},
		RPMPatterns: []string{`^gradle$`},
	},
	{
		ID: "ruby", Name: "Ruby", Category: "Language toolchain",
		Description: "Ruby programming language runtime",
		Binaries:    []Binary{{Name: "ruby", VersionArgs: []string{"--version"}}},
		RPMPatterns: []string{`^ruby$`},
	},
	{
		ID: "php", Name: "PHP", Category: "Language toolchain",
		Description: "PHP programming language runtime",
		Binaries:    []Binary{{Name: "php", VersionArgs: []string{"--version"}}},
		RPMPatterns: []string{`^php(-cli)?$`},
	},
	{
		ID: "elixir", Name: "Elixir", Category: "Language toolchain",
		Description: "Elixir programming language toolchain",
		Binaries: []Binary{{
			Name:         "elixir",
			VersionArgs:  []string{"--version"},
			VersionRegex: `(?m)^Elixir\s+([0-9][^\s]*)`,
		}},
		RPMPatterns: []string{`^elixir$`},
	},
	{
		ID: "erlang", Name: "Erlang/OTP", Category: "Language toolchain",
		Description: "Erlang runtime and OTP distribution",
		Aliases:     []string{"erlang", "otp"},
		Binaries: []Binary{{
			Name:         "erl",
			VersionArgs:  []string{"-version"},
			VersionRegex: `(?i)version\s+([0-9][^\s]*)`,
		}},
		RPMPatterns: []string{`^erlang(-erts)?$`},
	},
	{
		ID: "zig", Name: "Zig", Category: "Language toolchain",
		Description: "Zig programming language toolchain",
		Binaries:    []Binary{{Name: "zig", VersionArgs: []string{"version"}}},
		RPMPatterns: []string{`^zig$`},
	},
	{
		ID: "julia", Name: "Julia", Category: "Language toolchain",
		Description: "High-performance dynamic language for technical computing",
		Binaries:    []Binary{{Name: "julia", VersionArgs: []string{"--version"}}},
		RPMPatterns: []string{`^julia$`},
	},
	{
		ID: "swift", Name: "Swift", Category: "Language toolchain",
		Description: "Swift programming language toolchain",
		Aliases:     []string{"swiftlang"},
		Binaries:    []Binary{{Name: "swift", VersionArgs: []string{"--version"}}},
		RPMPatterns: []string{`^(swift|swiftlang|swift-lang)$`},
	},
	{
		ID: "lua", Name: "Lua", Category: "Language toolchain",
		Description: "Lua programming language runtime",
		Aliases:     []string{"luajit"},
		Binaries: []Binary{
			{Name: "lua", VersionArgs: []string{"-v"}},
			{Name: "luajit", VersionArgs: []string{"-v"}},
		},
		RPMPatterns: []string{`^(lua|luajit)$`},
	},
	{
		ID: "docker", Name: "Docker", Category: "Container",
		Description: "Container engine and CLI",
		Aliases:     []string{"docker engine", "docker-ce"},
		Binaries:    []Binary{{Name: "docker", VersionArgs: []string{"--version"}}},
		RPMPatterns: []string{`^(docker|docker-ce|docker-cli|docker-io|docker-ce-cli|moby-engine|moby-cli)$`},
	},
	{
		ID: "podman", Name: "Podman", Category: "Container",
		Description: "Daemonless container engine",
		Binaries:    []Binary{{Name: "podman", VersionArgs: []string{"--version"}}},
		RPMPatterns: []string{`^podman(-remote)?$`},
	},
	{
		ID: "ollama", Name: "Ollama", Category: "AI",
		Description: "Local large language model runner",
		Binaries:    []Binary{{Name: "ollama", VersionArgs: []string{"--version"}}},
		RPMPatterns: []string{`^ollama$`},
	},
	{
		ID: "opencode", Name: "OpenCode", Category: "AI",
		Description: "Open-source AI coding agent for the terminal",
		Aliases:     []string{"open-code", "opencode-ai"},
		Binaries:    []Binary{{Name: "opencode", VersionArgs: []string{"--version"}}},
		RPMPatterns: []string{`^opencode(-bin)?$`},
		NPMPackages: []NPMPackage{{Name: "opencode-ai", Binaries: []string{"opencode"}}},
	},
	{
		ID: "codex", Name: "OpenAI Codex CLI", Category: "AI",
		Description: "OpenAI coding agent for the terminal",
		Aliases:     []string{"codex-cli", "openai-codex"},
		Binaries:    []Binary{{Name: "codex", VersionArgs: []string{"--version"}}},
		RPMPatterns: []string{`^codex$`},
		NPMPackages: []NPMPackage{{Name: "@openai/codex", Binaries: []string{"codex"}}},
	},
	{
		ID: "claude-code", Name: "Claude Code", Category: "AI",
		Description: "Anthropic's terminal coding agent",
		Aliases:     []string{"claude", "anthropic-claude-code"},
		Binaries:    []Binary{{Name: "claude", VersionArgs: []string{"--version"}}},
		RPMPatterns: []string{`^claude-code$`},
		NPMPackages: []NPMPackage{{Name: "@anthropic-ai/claude-code", Binaries: []string{"claude"}}},
	},
	{
		ID: "hermes", Name: "Hermes Agent", Category: "AI",
		Description: "Nous Research terminal AI agent",
		Aliases:     []string{"hermes-agent", "nous-hermes"},
		Binaries:    []Binary{{Name: "hermes", VersionArgs: []string{"--version"}}},
		RPMPatterns: []string{`^hermes-agent$`},
	},
	{
		ID: "pi", Name: "Pi Coding Agent", Category: "AI",
		Description: "Minimal terminal coding agent harness",
		Aliases:     []string{"pi-coding-agent", "pi-agent"},
		Binaries:    []Binary{{Name: "pi", VersionArgs: []string{"--version"}}},
		RPMPatterns: []string{`^pi-coding-agent$`},
		NPMPackages: []NPMPackage{
			{Name: "@earendil-works/pi-coding-agent", Binaries: []string{"pi"}},
			{Name: "@mariozechner/pi-coding-agent", Binaries: []string{"pi"}},
		},
	},
	{
		ID: "gemini-cli", Name: "Gemini CLI", Category: "AI",
		Description: "Google Gemini terminal coding agent",
		Aliases:     []string{"gemini", "google-gemini-cli"},
		Binaries:    []Binary{{Name: "gemini", VersionArgs: []string{"--version"}}},
		NPMPackages: []NPMPackage{{Name: "@google/gemini-cli", Binaries: []string{"gemini"}}},
	},
	{
		ID: "copilot-cli", Name: "GitHub Copilot CLI", Category: "AI",
		Description: "GitHub Copilot coding agent for the terminal",
		Aliases:     []string{"copilot", "github-copilot-cli"},
		Binaries:    []Binary{{Name: "copilot", VersionArgs: []string{"--version"}}},
		RPMPatterns: []string{`^github-copilot-cli$`},
		NPMPackages: []NPMPackage{{Name: "@github/copilot", Binaries: []string{"copilot"}}},
	},
	{
		ID: "qwen-code", Name: "Qwen Code", Category: "AI",
		Description: "Qwen terminal coding agent",
		Aliases:     []string{"qwen", "qwen-cli"},
		Binaries:    []Binary{{Name: "qwen", VersionArgs: []string{"--version"}}},
		NPMPackages: []NPMPackage{{Name: "@qwen-code/qwen-code", Binaries: []string{"qwen"}}},
	},
	{
		ID: "aider", Name: "Aider", Category: "AI",
		Description: "Terminal pair programmer for AI-assisted coding",
		Aliases:     []string{"aider-chat"},
		Binaries:    []Binary{{Name: "aider", VersionArgs: []string{"--version"}}},
		RPMPatterns: []string{`^aider(-chat)?$`},
	},
	{
		ID: "goose", Name: "Goose", Category: "AI",
		Description: "Open-source local AI coding agent",
		Aliases:     []string{"block-goose", "codename-goose"},
		Binaries:    []Binary{{Name: "goose", VersionArgs: []string{"--version"}}},
		RPMPatterns: []string{`^goose(-cli)?$`},
	},
	{
		ID: "crush", Name: "Crush", Category: "AI",
		Description: "Charm terminal coding agent",
		Aliases:     []string{"charm-crush"},
		Binaries:    []Binary{{Name: "crush", VersionArgs: []string{"--version"}}},
		RPMPatterns: []string{`^crush$`},
	},
	{
		ID: "cline", Name: "Cline", Category: "AI",
		Description: "Autonomous coding agent CLI",
		Aliases:     []string{"cline-cli"},
		Binaries:    []Binary{{Name: "cline", VersionArgs: []string{"version"}}},
		RPMPatterns: []string{`^cline$`},
		NPMPackages: []NPMPackage{{Name: "cline", Binaries: []string{"cline"}}},
	},
	{
		ID: "amp", Name: "Amp", Category: "AI",
		Description: "Sourcegraph Amp terminal coding agent",
		Aliases:     []string{"ampcode", "sourcegraph-amp"},
		Binaries:    []Binary{{Name: "amp", VersionArgs: []string{"--version"}}},
		NPMPackages: []NPMPackage{
			{Name: "@ampcode/cli", Binaries: []string{"amp"}},
			{Name: "@sourcegraph/amp", Binaries: []string{"amp"}},
		},
	},
	{
		ID: "droid", Name: "Droid", Category: "AI",
		Description: "Factory AI terminal coding agent",
		Aliases:     []string{"factory-droid", "factory-ai"},
		Binaries:    []Binary{{Name: "droid", VersionArgs: []string{"--version"}}},
		RPMPatterns: []string{`^droid$`},
		NPMPackages: []NPMPackage{{Name: "droid", Binaries: []string{"droid"}}},
	},
	{
		ID: "git", Name: "Git", Category: "Version control",
		Description: "Distributed version control system",
		Binaries:    []Binary{{Name: "git", VersionArgs: []string{"--version"}}},
		RPMPatterns: []string{`^git$`},
	},
	{
		ID: "gh", Name: "GitHub CLI", Category: "Version control",
		Description: "GitHub from the command line",
		Aliases:     []string{"gh"},
		Binaries:    []Binary{{Name: "gh", VersionArgs: []string{"--version"}}},
		RPMPatterns: []string{`^gh$`},
	},
	{
		ID: "vscode", Name: "Visual Studio Code", Category: "Editor / IDE",
		Description: "Code editor and IDE",
		Aliases:     []string{"vscode", "vs code", "code"},
		Binaries:    []Binary{{Name: "code", VersionArgs: []string{"--version"}}},
		RPMPatterns: []string{`^(code|code-insiders)$`},
		FlatpakIDs:  []string{"com.visualstudio.code", "com.visualstudio.code.oss"},
	},
	{
		ID: "zed", Name: "Zed", Category: "Editor / IDE",
		Description: "High-performance collaborative code editor",
		Binaries:    []Binary{{Name: "zed", VersionArgs: []string{"--version"}}},
		RPMPatterns: []string{`^zed(-editor)?$`},
		FlatpakIDs:  []string{"dev.zed.Zed"},
	},
	{
		ID: "cursor", Name: "Cursor", Category: "Editor / IDE",
		Description: "AI-first code editor",
		Aliases:     []string{"cursor-editor", "cursor-ide"},
		Binaries:    []Binary{{Name: "cursor", VersionArgs: []string{"--version"}}},
		RPMPatterns: []string{`^(cursor|cursor-editor)$`},
	},
	{
		ID: "vscodium", Name: "VSCodium", Category: "Editor / IDE",
		Description: "Community-built VS Code distribution",
		Aliases:     []string{"codium"},
		Binaries:    []Binary{{Name: "codium", VersionArgs: []string{"--version"}}},
		RPMPatterns: []string{`^(codium|vscodium)$`},
		FlatpakIDs:  []string{"com.vscodium.codium"},
	},
	{
		ID: "neovim", Name: "Neovim", Category: "Editor / IDE",
		Description: "Vim-based modal text editor",
		Aliases:     []string{"nvim"},
		Binaries:    []Binary{{Name: "nvim", VersionArgs: []string{"--version"}}},
		RPMPatterns: []string{`^neovim$`},
	},
	{
		ID: "emacs", Name: "Emacs", Category: "Editor / IDE",
		Description: "Extensible text editor",
		Binaries:    []Binary{{Name: "emacs", VersionArgs: []string{"--version"}}},
		RPMPatterns: []string{`^emacs$`},
		FlatpakIDs:  []string{"org.gnu.emacs"},
	},
	{
		ID: "helix", Name: "Helix", Category: "Editor / IDE",
		Description: "Post-modern modal text editor",
		Aliases:     []string{"hx"},
		Binaries:    []Binary{{Name: "hx", VersionArgs: []string{"--version"}}},
		RPMPatterns: []string{`^helix$`},
	},
	{
		ID: "intellij-idea", Name: "IntelliJ IDEA", Category: "Editor / IDE",
		Description:    "JetBrains IDE for JVM development",
		Aliases:        []string{"idea", "intellij"},
		Binaries:       []Binary{{Name: "idea"}},
		RPMPatterns:    []string{`^(intellij-idea-(community|ultimate)|idea-(community|ultimate))$`},
		FlatpakIDs:     []string{"com.jetbrains.IntelliJ-IDEA-Community", "com.jetbrains.IntelliJ-IDEA-Ultimate"},
		JetBrainsCodes: []string{"IC", "IU", "IE"},
	},
	{
		ID: "pycharm", Name: "PyCharm", Category: "Editor / IDE",
		Description:    "JetBrains IDE for Python",
		Aliases:        []string{"pycharm-community", "pycharm-professional"},
		Binaries:       []Binary{{Name: "pycharm"}},
		RPMPatterns:    []string{`^pycharm(-(community|professional))?$`},
		FlatpakIDs:     []string{"com.jetbrains.PyCharm-Community", "com.jetbrains.PyCharm-Professional"},
		JetBrainsCodes: []string{"PC", "PY", "PE"},
	},
	{
		ID: "webstorm", Name: "WebStorm", Category: "Editor / IDE",
		Description:    "JetBrains IDE for JavaScript and TypeScript",
		Binaries:       []Binary{{Name: "webstorm"}},
		RPMPatterns:    []string{`^webstorm$`},
		FlatpakIDs:     []string{"com.jetbrains.WebStorm"},
		JetBrainsCodes: []string{"WS"},
	},
	{
		ID: "goland", Name: "GoLand", Category: "Editor / IDE",
		Description:    "JetBrains IDE for Go",
		Binaries:       []Binary{{Name: "goland"}},
		RPMPatterns:    []string{`^goland$`},
		FlatpakIDs:     []string{"com.jetbrains.GoLand"},
		JetBrainsCodes: []string{"GO"},
	},
	{
		ID: "phpstorm", Name: "PhpStorm", Category: "Editor / IDE",
		Description:    "JetBrains IDE for PHP",
		Binaries:       []Binary{{Name: "phpstorm"}},
		RPMPatterns:    []string{`^phpstorm$`},
		FlatpakIDs:     []string{"com.jetbrains.PhpStorm"},
		JetBrainsCodes: []string{"PS"},
	},
	{
		ID: "rubymine", Name: "RubyMine", Category: "Editor / IDE",
		Description:    "JetBrains IDE for Ruby and Rails",
		Binaries:       []Binary{{Name: "rubymine"}},
		RPMPatterns:    []string{`^rubymine$`},
		FlatpakIDs:     []string{"com.jetbrains.RubyMine"},
		JetBrainsCodes: []string{"RM"},
	},
	{
		ID: "clion", Name: "CLion", Category: "Editor / IDE",
		Description:    "JetBrains IDE for C and C++",
		Binaries:       []Binary{{Name: "clion"}},
		RPMPatterns:    []string{`^clion$`},
		FlatpakIDs:     []string{"com.jetbrains.CLion"},
		JetBrainsCodes: []string{"CL"},
	},
	{
		ID: "rider", Name: "Rider", Category: "Editor / IDE",
		Description:    "JetBrains IDE for .NET",
		Binaries:       []Binary{{Name: "rider"}},
		RPMPatterns:    []string{`^rider$`},
		FlatpakIDs:     []string{"com.jetbrains.Rider"},
		JetBrainsCodes: []string{"RD"},
	},
	{
		ID: "datagrip", Name: "DataGrip", Category: "Editor / IDE",
		Description:    "JetBrains database IDE",
		Binaries:       []Binary{{Name: "datagrip"}},
		RPMPatterns:    []string{`^datagrip$`},
		FlatpakIDs:     []string{"com.jetbrains.DataGrip"},
		JetBrainsCodes: []string{"DB"},
	},
	{
		ID: "rustrover", Name: "RustRover", Category: "Editor / IDE",
		Description:    "JetBrains IDE for Rust",
		Binaries:       []Binary{{Name: "rustrover"}},
		RPMPatterns:    []string{`^rustrover$`},
		FlatpakIDs:     []string{"com.jetbrains.RustRover"},
		JetBrainsCodes: []string{"RR"},
	},
	{
		ID: "aqua", Name: "Aqua", Category: "Editor / IDE",
		Description:    "JetBrains IDE for test automation",
		Binaries:       []Binary{{Name: "aqua"}},
		RPMPatterns:    []string{`^aqua$`},
		FlatpakIDs:     []string{"com.jetbrains.Aqua"},
		JetBrainsCodes: []string{"QA"},
	},
	{
		ID: "android-studio", Name: "Android Studio", Category: "Editor / IDE",
		Description:    "JetBrains-based IDE for Android development",
		Aliases:        []string{"studio", "android studio"},
		Binaries:       []Binary{{Name: "studio"}},
		RPMPatterns:    []string{`^android-studio$`},
		FlatpakIDs:     []string{"com.google.AndroidStudio"},
		JetBrainsCodes: []string{"AI"},
	},
	{
		ID: "jetbrains-toolbox", Name: "JetBrains Toolbox", Category: "Editor / IDE",
		Description: "Manager and installer for JetBrains IDEs",
		Binaries:    []Binary{{Name: "jetbrains-toolbox"}},
		RPMPatterns: []string{`^jetbrains-toolbox$`},
	},
	{
		ID: "postman", Name: "Postman", Category: "API client",
		Description: "API development and testing client",
		FlatpakIDs:  []string{"com.getpostman.Postman"},
	},
	{
		ID: "bruno", Name: "Bruno", Category: "API client",
		Description: "Git-friendly open-source API client",
		Aliases:     []string{"usebruno"},
		Binaries:    []Binary{{Name: "bru", VersionArgs: []string{"--version"}}},
		RPMPatterns: []string{`^bruno$`},
		FlatpakIDs:  []string{"com.usebruno.Bruno"},
		NPMPackages: []NPMPackage{{Name: "@usebruno/cli", Binaries: []string{"bru"}}},
	},
	{
		ID: "insomnia", Name: "Insomnia", Category: "API client",
		Description: "Open-source API and GraphQL client",
		Binaries:    []Binary{{Name: "insomnia", VersionArgs: []string{"--version"}}},
		RPMPatterns: []string{`^insomnia$`},
		FlatpakIDs:  []string{"rest.insomnia.Insomnia"},
	},
	{
		ID: "yaak", Name: "Yaak", Category: "API client",
		Description: "Local-first API client",
		Binaries:    []Binary{{Name: "yaak", VersionArgs: []string{"--version"}}},
		RPMPatterns: []string{`^yaak$`},
		FlatpakIDs:  []string{"app.yaak.Yaak"},
	},
	{
		ID: "httpie", Name: "HTTPie", Category: "API client",
		Description: "Human-friendly command-line HTTP client",
		Aliases:     []string{"http"},
		Binaries:    []Binary{{Name: "http", VersionArgs: []string{"--version"}}},
		RPMPatterns: []string{`^httpie$`},
	},
	{
		ID: "xh", Name: "xh", Category: "API client",
		Description: "Fast and friendly command-line HTTP client",
		Aliases:     []string{"httpx"},
		Binaries:    []Binary{{Name: "xh", VersionArgs: []string{"--version"}}},
		RPMPatterns: []string{`^(xh|httpx)$`},
	},
	{
		ID: "grpcurl", Name: "grpcurl", Category: "API client",
		Description: "Command-line gRPC client",
		Binaries:    []Binary{{Name: "grpcurl", VersionArgs: []string{"-version"}}},
		RPMPatterns: []string{`^grpcurl$`},
	},
}

var (
	definitions []Definition
	compiledRPM map[string][]*regexp.Regexp
)

func init() {
	definitions = append([]Definition(nil), rawDefinitions...)
	compiledRPM = make(map[string][]*regexp.Regexp, len(definitions))
	for _, d := range definitions {
		for _, pattern := range d.RPMPatterns {
			compiledRPM[d.ID] = append(compiledRPM[d.ID], regexp.MustCompile(pattern))
		}
	}
}

// All returns the catalog in stable presentation order.
func All() []Definition {
	out := make([]Definition, len(definitions))
	copy(out, definitions)
	return out
}

// Categories returns category names in display order.
func Categories() []string {
	out := make([]string, len(CategoryOrder))
	copy(out, CategoryOrder)
	return out
}

// ToolForRPM returns every catalog tool that claims an installed RPM package.
func ToolForRPM(pkg string) []string {
	var ids []string
	for _, d := range definitions {
		for _, re := range compiledRPM[d.ID] {
			if re.MatchString(pkg) {
				ids = append(ids, d.ID)
				break
			}
		}
	}
	return ids
}

// ToolForFlatpak returns every catalog tool that claims a Flatpak application.
func ToolForFlatpak(appID string) []string {
	var ids []string
	for _, d := range definitions {
		for _, id := range d.FlatpakIDs {
			if id == appID {
				ids = append(ids, d.ID)
				break
			}
		}
	}
	return ids
}

// ToolForNPMPackage returns every catalog tool that claims a globally
// installed Node package.
func ToolForNPMPackage(name string) []string {
	var ids []string
	for _, d := range definitions {
		for _, pkg := range d.NPMPackages {
			if pkg.Name == name {
				ids = append(ids, d.ID)
				break
			}
		}
	}
	return ids
}

// ToolForJetBrainsProduct returns every catalog tool that claims a JetBrains
// product code from product-info.json.
func ToolForJetBrainsProduct(code string) []string {
	code = strings.ToUpper(strings.TrimSpace(code))
	if code == "" {
		return nil
	}
	var ids []string
	for _, d := range definitions {
		for _, c := range d.JetBrainsCodes {
			if strings.EqualFold(c, code) {
				ids = append(ids, d.ID)
				break
			}
		}
	}
	return ids
}

// VersionSpec returns the command arguments and version regex for a binary.
// The boolean is false when no version command is declared.
func VersionSpec(d Definition, binaryName string) (args []string, pattern *regexp.Regexp, timeoutMS int, ok bool) {
	for _, b := range d.Binaries {
		if b.Name != binaryName {
			continue
		}
		if len(b.VersionArgs) == 0 {
			return nil, nil, 0, false
		}
		expr := b.VersionRegex
		if expr == "" {
			expr = d.VersionRegex
		}
		if expr == "" {
			expr = defaultVersionPattern
		}
		return append([]string(nil), b.VersionArgs...), regexp.MustCompile(expr), b.TimeoutMS, true
	}
	return nil, nil, 0, false
}

// Validate checks catalog invariants. It is used by tests and is safe to call
// from tools that load user-supplied catalogs in the future.
func Validate() error {
	seen := map[string]bool{}
	categories := map[string]bool{}
	for _, c := range CategoryOrder {
		categories[c] = true
	}
	for _, d := range definitions {
		if d.ID == "" || strings.TrimSpace(d.Name) == "" {
			return fmt.Errorf("catalog entry has empty id or name: %q", d.ID)
		}
		if seen[d.ID] {
			return fmt.Errorf("duplicate tool id %q", d.ID)
		}
		seen[d.ID] = true
		if !categories[d.Category] {
			return fmt.Errorf("tool %q has unknown category %q", d.ID, d.Category)
		}
		for _, pattern := range d.RPMPatterns {
			if _, err := regexp.Compile(pattern); err != nil {
				return fmt.Errorf("tool %q RPM pattern %q: %w", d.ID, pattern, err)
			}
		}
		for _, b := range d.Binaries {
			if b.Name == "" {
				return fmt.Errorf("tool %q has a binary with no name", d.ID)
			}
			expr := b.VersionRegex
			if expr == "" {
				expr = d.VersionRegex
			}
			if expr == "" {
				expr = defaultVersionPattern
			}
			if _, err := regexp.Compile(expr); err != nil {
				return fmt.Errorf("tool %q binary %q version regex: %w", d.ID, b.Name, err)
			}
		}
	}
	return nil
}
