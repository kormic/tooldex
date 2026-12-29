# ToolDex

ToolDex is a read-only TUI and JSON snapshot tool that answers one
question: **which development tools are installed system-wide or user-globally
on this machine, and how?**

It is written in Go with [Bubble Tea](https://github.com/charmbracelet/bubbletea)
and Lip Gloss, and builds as a single binary with CGO disabled.

## Scope (v1)

- **Inventory only.** ToolDex never installs, removes, upgrades, or switches
  versions.
- **Current state only.** It collects a fresh snapshot on each run and writes
  nothing to disk.
- **System and user-global locations only.** It does not read project
  manifests, lockfiles, `node_modules`, container images, or project folders.
- **Linux package sources.** ToolDex reads the local dpkg database on Debian,
  Ubuntu, Linux Mint (including LMDE), and other Debian derivatives. It also
  supports RPM/DNF on Fedora and Flatpak across distributions. The same
  binary detects available package managers automatically.
- **Experimental macOS support.** Host metadata and global binary and Node
  locations are scanned; Homebrew formulae and casks, app bundles, and launchd
  services are not yet inventoried. Homebrew-linked binaries can appear as
  standalone installations. Apple tool launchers such as `/usr/bin/git`,
  `/usr/bin/swift`, `/usr/bin/python3`, and `/usr/bin/java` are omitted because
  their presence does not verify that the underlying tool is installed.
  Docker, Podman, and Ollama service states are unknown on macOS.

## Catalog

The snapshot always contains every cataloged tool, including tools with no
detected installation. The built-in catalog covers:

- JavaScript/TypeScript: Node.js, Bun, Deno, npm, pnpm, Yarn, Corepack,
  TypeScript, Angular CLI, Vue CLI, Create React App, Vite
- Python: Python, pip, pipx, uv
- Language toolchains: Go, Rust, Cargo, .NET, Java, Kotlin, Scala, Maven,
  Gradle, Ruby, PHP, Elixir, Erlang/OTP, Zig, Julia, Swift, Lua
- Version managers: nvm, fnm, Volta, asdf, mise, pyenv, rustup
- Containers: Docker, Podman
- AI: Ollama, OpenCode, OpenAI Codex CLI, Claude Code, Hermes Agent, Pi Coding
  Agent, Gemini CLI, GitHub Copilot CLI, Qwen Code, Aider, Goose, Crush, Cline,
  Amp, Droid
- Version control: Git, GitHub CLI
- Editors / IDEs: Visual Studio Code, Cursor, VSCodium, Zed, Neovim, Emacs,
  Helix, JetBrains IntelliJ IDEA, PyCharm, WebStorm, GoLand, PhpStorm,
  RubyMine, CLion, Rider, DataGrip, RustRover, Aqua, Android Studio, and
  JetBrains Toolbox
- API clients: Postman, Bruno, Insomnia, Yaak, HTTPie, xh, grpcurl

React and Vue count only when installed as global command-line tools
(`create-react-app`, `@vue/cli`); project-local framework dependencies do not.
Development-only global frameworks such as `react` itself are not treated as
dev tools.

## Install and build

Requires Go 1.24 or newer.
On macOS, `architecture` describes the executable, so it can be `amd64` under
Rosetta. The minimum macOS runtime version has not yet been verified.

```sh
make build          # produces bin/tooldex
./bin/tooldex       # launch the TUI
```

Or without Make:

```sh
gofmt -w cmd internal
go vet ./...
go test ./...
CGO_ENABLED=0 go build -ldflags "-s -w -X main.version=0.1.0" -o bin/tooldex ./cmd/tooldex
```

## Usage

```sh
tooldex            # interactive TUI
tooldex --json     # print the full snapshot as JSON to stdout
tooldex --version
tooldex --help
```

`tooldex --json` performs one scan and exits. It never enters the TUI, never
queries remote registries or package indexes, and never executes
package-manager mutating commands.

**Snapshot privacy:** Full exports include your hostname, OS and kernel,
installed versions, and paths that may reveal your username. Paths also occur
in installation keys, evidence and diagnostics. Review exports before sharing.
To share only the IDs of detected tools with `jq`, use:

```sh
tooldex --json | jq '[.tools[] | select(.installations | length > 0) | .id]'
```

### TUI keys

| Key | Action |
| --- | --- |
| `1`, `2`, `3`, `tab`, `shift+tab` | Overview, Tools, Issues |
| `up`/`down`, `j`/`k`, `pgup`/`pgdown`, `g`/`G` | Move or scroll |
| `enter` | Open tool detail from Tools; open Tools from Overview |
| `esc` / `backspace` | Close detail, leave search, or clear filters |
| `/` | Search the current list |
| `f` / `F` | Cycle category filter forward/backward |
| `a` | Toggle between installed tools only and the whole catalog |
| `r` | Rescan with a fresh snapshot |
| `q`, `ctrl+c` | Quit |

Search matches names, IDs, aliases, categories, descriptions, versions,
managers, packages, paths, and service states. If a rescan fails, the previous
snapshot stays visible and the status line reports that it is stale.

The Tools view shows only installed tools by default. The Overview highlights
duplicate/multiple installations, stopped services, and probe warnings.
Detail pages show every installation's stable identity, version, manager,
method, scope, paths, package name, evidence, and service state. The Issues
view lists each probe run with its evidence status (`complete`, `partial`,
`failed`, or `skipped`), duration, error, and notes.

## What gets scanned

| Probe | What it reads |
| --- | --- |
| macOS host metadata | `/usr/bin/sw_vers -productVersion` and `/usr/bin/uname -r` |
| RPM packages (Linux) | `rpm -qa` and catalog package-name patterns |
| Debian packages (Linux) | `dpkg-query -W` for installed packages, including APT installs and local `.deb` files. Preserves Debian epochs and revisions. |
| Flatpak apps (Linux) | `flatpak list --app` for catalog application IDs |
| Global binaries and PATH | Searches known global locations including `~/.local/bin`, `~/.opencode/bin`, `~/.pi/agent/bin`, `~/.claude/local`, `~/.dotnet`, SDKMAN candidates, and JetBrains Toolbox scripts. `PATH` prioritizes known locations; arbitrary extra directories are ignored. `rpm -qf` and `dpkg-query -S` identify package owners. Global Node links, Corepack launchers, version-manager shims, and JetBrains Toolbox launchers are recognized. Remaining executables are reported as standalone installs. |
| JetBrains Toolbox and IDE directories | Reads JetBrains `product-info.json` metadata under Toolbox apps, `~/Applications`, `/opt`, and `/usr/local`. Detects Toolbox-managed and manually installed JetBrains IDEs without launching them. |
| Node ecosystem | nvm/fnm/asdf/mise/Volta Node runtime directories, each runtime's `lib/node_modules`, plus npm, pnpm, Yarn, and Bun user-global package roots |
| Services | On Linux, `systemctl is-active` (system, then `--user` fallback) for Docker and Ollama; Podman is marked `daemonless`. On macOS, the probe is skipped and service states are `unknown`. |

On macOS, PATH discovery includes `bin` and `sbin` under both `/opt/homebrew`
and `/usr/local`. Discovered executables are not run for version checks. The
Node probe also checks npm's global package directories under both prefixes,
`~/Library/pnpm`, and fnm runtimes in `~/Library/Application Support/fnm`.

On Debian-based systems, the **Debian package database (dpkg)** probe reports
only packages in the `installed` state, including held packages. It ignores
residual configuration files and unfinished installs. The PATH probe checks
both launchers and resolved targets so it can identify the selected Java
alternative, for example. ToolDex groups split packages and prefers concrete
runtimes over default selectors such as `python3` and `golang-go`. No APT
index refresh, network access, or elevated privileges are needed.

Version-manager runtimes are discovered from conventional locations and
environment variables (`NVM_DIR`, `FNM_DIR`, `ASDF_DATA_DIR`, `MISE_DATA_DIR`,
`VOLTA_HOME`, `NPM_CONFIG_PREFIX`, `PNPM_HOME`, `BUN_INSTALL`, etc.). These
settings should point to global installations.

User-installed binaries are inventoried without executing them. Their versions
may be empty when metadata is unavailable. System commands must come from
approved directories under `/usr`, with root-owned targets and directories
that are not group- or world-writable. Version commands must also be declared
in the catalog. Node package managers use metadata to avoid launching Corepack
shims. Commands run from `/` with a fixed search path, a limited environment,
timeouts and output limits. RPM, dpkg, and Flatpak failures omit raw stderr.

Probes run concurrently and never abort the whole scan. A failure is recorded
as a failed/partial probe with its error rather than hiding other results.

## Snapshot contract

The JSON output has `schema_version: 1` and is self-contained:

```json
{
  "schema_version": 1,
  "snapshot_id": "snap_…",
  "scanned_at": "2026-12-24T12:00:00Z",
  "duration_ms": 412,
  "host": {
    "hostname": "…",
    "distro": "Fedora Linux 45 (Workstation Edition)",
    "distro_id": "fedora",
    "version_id": "45",
    "architecture": "amd64",
    "kernel": "…",
    "package_managers": [
      {"id": "rpm", "name": "RPM", "available": true, "native": true}
    ]
  },
  "tools": [
    {
      "id": "node",
      "name": "Node.js",
      "category": "Runtime",
      "description": "…",
      "aliases": ["nodejs", "node"],
      "installations": [
        {
          "tool_id": "node",
          "key": "rpm:node:nodejs",
          "version": "22.14.0-1.fc45",
          "manager": "rpm",
          "method": "rpm-package",
          "package": "nodejs",
          "path": "/usr/bin/node",
          "scope": "system",
          "evidence": "Provided by RPM package nodejs (/usr/bin/node)"
        }
      ]
    }
  ],
  "probe_runs": [
    {
      "id": "rpm-packages",
      "name": "RPM package database",
      "status": "complete",
      "duration_ms": 12
    }
  ]
}
```

Design rules that keep future history/diffing possible:

- `installation.key` is a stable installation identity; **version is not part
  of the key**, so an in-place upgrade keeps the same key. Examples:
  `rpm:<tool>:<package>`, `dpkg:<tool>:<binary-package>` (including the
  `:architecture` qualifier when supplied by dpkg), `flatpak:<tool>:<app-id>:<installation>`,
  `node-runtime:<manager>:<canonical root>`,
  `node-global:<canonical package dir>`, `binary:<canonical path>`,
  `shim:<tool>:<manager>:<canonical shim>`, `corepack-shim:<canonical target>`,
  `jetbrains:<tool>:<canonical app dir>`,
  `jetbrains-toolbox:<tool>:<canonical channel dir>`. On macOS, executables
  linked from a standard Homebrew `bin` or `sbin` directory into the same
  prefix's `Cellar` use `binary:<link path>` so keg upgrades keep the same key.
- `probe_runs` records whether a probe's evidence was complete. A future diff
  must only infer that an installation disappeared when both snapshots have
  complete evidence for the relevant source; failed probes are not
  uninstalls.
- Empty lists are encoded as `[]`, not `null`, and `tools` is always the full
  catalog in stable order.
- `scope` is `system` or `user`. `method` is one of `rpm-package`, `dpkg-package`, `flatpak`,
  `version-manager`, `global-package`, `standalone`, or `shim`.
- Service state is attached to installations for Docker, Ollama, and Podman
  (`running`, `stopped`, `unknown`, `daemonless`).

## Architecture

```
cmd/tooldex          CLI entrypoint: flags, JSON mode, TUI bootstrap
internal/model       Snapshot, Tool, Installation, ProbeRun contracts
internal/catalog     Declarative tool definitions and matching helpers
internal/platform    /etc/os-release and package-manager detection
internal/probe       Injectable command runner and concrete probes
internal/scan        Orchestration, correlation, coalescing, snapshot building
internal/tui         Bubble Tea model, search/filter/scroll, Lip Gloss views
```

`probe.Runner` abstracts command execution, and `platform.Detect` takes
injectable inputs, so tests run without touching the host. Tests use fake
runners and temporary filesystem fixtures to cover RPM/dpkg/Flatpak mapping,
PATH/node_modules/corepack detection, version-manager runtime scanning,
JetBrains metadata, service state, scan correlation, and TUI behavior.

The TUI follows Bubble Tea's Elm-style architecture: `Init` starts the first
scan, `Update` handles messages and returns commands for side effects, and
`View` renders state without mutation or I/O. Scans run through an injected
`ScanFunc`, which keeps the UI testable and preserves the previous snapshot if
a rescan fails.

## Development

- Keep discovery declarative: catalog entries live in
  `internal/catalog/definitions.go`; probes live in `internal/probe`.
- Use `probe.Runner` for all command execution and `context.Context` timeouts;
  never invoke package-manager mutating commands.
- Keep tests hermetic with temp directories and fake runners.
- Stable installation keys must not include versions.
- Run `gofmt`, `go vet ./...`, and `go test ./...` before finishing changes.

See [`AGENTS.md`](AGENTS.md) for detailed contributor and coding-agent
instructions, including Go and Bubble Tea conventions.

## Known limits

- Package-database probes cover RPM, dpkg, and Flatpak. Other managers such
  as Snap are detected on the host but their databases are not queried.
- Project-local installations, container images, and non-Node language
  ecosystem package directories (e.g. `pip --user` site-packages, Cargo
  registry crates) are intentionally out of scope. Language runtimes and
  their command-line tools are detected when present globally/PATH.
- A missing version command result leaves `version` empty; detection is still
  reported because the binary/package evidence is present.
- History, diffs, persistence, and mutation actions are reserved for later
  versions; v1 only collects and displays the current snapshot.
