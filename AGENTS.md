# AGENTS.md

Instructions for coding agents working on **ToolDex**.

## Project at a glance

ToolDex is a read-only Go CLI and Bubble Tea TUI that inventories development
tools installed system-wide or user-globally on Linux, with Fedora/RPM,
Debian/Ubuntu/Linux Mint (dpkg), and Flatpak as first-class package sources.
Experimental macOS support covers host metadata, global binaries, and the Node
ecosystem. Homebrew package inventory, app bundles, and launchd service checks
are not implemented yet.

The single static binary supports:

- an interactive Bubble Tea TUI (`tooldex`)
- a self-contained JSON snapshot (`tooldex --json`)
- `--version` and `--help`

The product is intentionally narrow: **inventory only, current state only,
system/user-global only**. Do not add install, uninstall, upgrade, or version
switching actions.

## Non-negotiable invariants

- **Read-only.** Never install, remove, or upgrade software. Never call package
  manager commands that mutate system state. Never query remote registries or
  network endpoints.
- **No project-local scanning.** Do not scan project manifests, lockfiles,
  `node_modules`, container images, or project folders. Only system and
  user-global locations are in scope.
- **Current snapshot only.** Do not add SQLite, history persistence, timers,
  background daemons, or log backfill. The snapshot model is designed to be
  history-ready for a later version.
- **Stable installation identity.** `Installation.Key` must not contain a
  version. Upgrades should keep the same key. Keep keys deterministic and
  document new key formats in `README.md`.
- **Honest probe evidence.** A probe is `complete`, `partial`, `failed`, or
  `skipped`. A failed or skipped probe must never imply an uninstall. Service
  state values are `running`, `stopped`, `unknown`, and `daemonless`.
- **No accidental execution.** Version commands must be catalog-declared and
  run with a hard timeout. Corepack shims must never be executed. Prefer reading
  package/install metadata over running a tool. On macOS, PATH discovery is
  metadata-only; never execute Apple tool launchers or discovered binaries.
- **Empty JSON slices, not `null`.** `tools`, `installations`, `package_managers`,
  and other list fields must remain stable and self-contained.
- **Catalog is data, not discovery logic.** Add tools to
  `internal/catalog/definitions.go`; only add probe logic when existing generic
  discovery mechanisms cannot cover a new install method.

## Repository map

```
cmd/tooldex          CLI flags, JSON mode, TUI bootstrap
internal/model       Snapshot, Tool, Installation, ProbeRun contracts
internal/catalog     Declarative tool definitions and matching helpers
internal/platform    /etc/os-release and package-manager detection
internal/probe       Injectable runner and filesystem/command probes
internal/scan        Probe orchestration, correlation, coalescing, snapshots
internal/tui         Bubble Tea model, search/filter/scroll, Lip Gloss views
```

Key design boundaries:

- `internal/probe` is the only layer that executes external commands, and only
  through `probe.Runner`.
- `internal/scan` is the only layer that knows about all probe kinds and builds
  the final correlated snapshot.
- `internal/tui` consumes `model.Snapshot` through an injected `ScanFunc`; it
  owns no discovery logic.
- `internal/catalog` is declarative data plus pure matching helpers.

## Commands

Requires Go 1.24 or newer.

```sh
gofmt -w cmd internal
go vet ./...
go test ./...
CGO_ENABLED=0 go build -ldflags "-s -w -X main.version=0.1.0" -o bin/tooldex ./cmd/tooldex
```

The `Makefile` provides optional `make build`, `make test`, `make vet`,
`make fmt`, and `make clean` targets. If `go` or `make` is unavailable on the
environment's default `PATH`, locate the existing toolchain rather than
installing a new one. Builds must work with `CGO_ENABLED=0`.

## Go best practices

- Write idiomatic Go and keep packages small and focused.
- Run `gofmt` on changed files; keep code formatted before handing off.
- Prefer the standard library. Add dependencies only when they clearly earn
  their place; current TUI dependencies are Bubble Tea and Lip Gloss.
- Return errors with context using `fmt.Errorf("...: %w", err)` internally;
  at CLI boundaries print concise user-facing errors and exit non-zero.
- Pass `context.Context` through command execution and respect cancellation and
  timeouts. Never let a probe hang the scan.
- Never call `exec.Command` directly from a probe; go through `probe.Runner` so
  tests can inject a fake runner.
- Keep tests hermetic. Use temporary directories and `probe.Runner` fakes;
  tests must not depend on tools installed on the host.
- Use `t.TempDir()`, `t.Helper()`, table-driven tests where useful, and assert
  structured fields rather than fragile full-string output when possible.
- Preserve deterministic ordering of tools, installations, and probe runs.
- Avoid mutable package-level state. Declarative catalog data and compiled
  regex metadata are acceptable initialization-time state.
- Keep JSON field names and schema behavior stable unless the task explicitly
  requires a schema change and update to `schema_version`.

## Bubble Tea and TUI best practices

- Follow the Elm architecture: `Init` returns initial commands, `Update`
  handles messages and returns the next model plus commands, and `View` renders
  current state only.
- Keep `Update` fast and non-blocking. Perform scans and other I/O inside
  `tea.Cmd` functions; never run blocking scans or filesystem probes directly in
  `Update` or `View`.
- Keep `View` pure: never mutate model state, run commands, read files, or write
  output inside it.
- Use `tea.Batch` for independent commands and return the correct follow-up
  commands (for example, rescan plus spinner tick). Do not spawn raw goroutines
  when a `tea.Cmd` is the right mechanism.
- Handle `tea.WindowSizeMsg` explicitly, clamp tiny sizes to a safe minimum, and
  keep scrolling/cursor offsets valid after resize or filter changes.
- Make layout width-aware. Use `lipgloss.Width` and the existing truncation or
  wrapping helpers; do not assume `len(string)` equals terminal cell width.
- Treat key presses via `msg.String()` and preserve existing key bindings unless
  the task asks to change them. Keep `q` and `ctrl+c` quitting cleanly.
- Preserve the previous snapshot when an initial scan or rescan fails; show a
  clear stale/error status instead of pretending the machine is empty. Keep
  selection, filters, and safe scroll positions when rebuilding filtered lists.
- Use Lip Gloss styles consistently and keep color usage readable in both
  terminal and simple test output. Avoid ANSI-sensitive string slicing.
- Test `Update` synchronously by sending `tea.KeyMsg` and `tea.WindowSizeMsg`
  values; reserve pseudo-terminal smoke tests for real terminal integration.
- Do not introduce TUI-side filesystem or package-manager calls. The TUI gets
  everything from the injected `ScanFunc` snapshot.

## Adding or changing a tool

1. Add or update a `Definition` in `internal/catalog/definitions.go`:
   - stable unique `ID`, display `Name`, valid `Category` from `CategoryOrder`
   - concise `Aliases` for search
   - `Binaries` with safe version arguments and regex when needed
   - `RPMPatterns`, `DEBPatterns`, `FlatpakIDs`, `NPMPackages`, or `JetBrainsCodes` as relevant
2. Use existing generic probes first: PATH/binaries, RPM, dpkg, Flatpak, Node global
   packages, and JetBrains `product-info.json` metadata cover most tools.
3. If a new install layout truly requires probe code, add it under
   `internal/probe`, use injectable inputs, register it in `internal/scan/scan.go`,
   and update expected probe-run tests.
4. Add tests for positive detection and false positives:
   - catalog mapping/version-regex tests in `internal/catalog`
   - fixture tests in `internal/probe` using fake runners and temp dirs
   - end-to-end correlation tests in `internal/scan` when relevant
5. Update the catalog and probe tables in `README.md`.

Example key formats are documented in `README.md`; keep new formats stable and
version-free.

## Working with the TUI

- After changing list behavior, test search, category filtering, show-all,
  detail navigation, scrolling, resize, and failed-rescan behavior.
- Keep the TUI responsive while `loading` is true; show the spinner/status and
  allow quit, but do not launch overlapping rescans.
- If you add a new TUI action, update the help line, key table in `README.md`,
  and tests in `internal/tui/model_test.go`.

## Definition of done

Before finishing a change:

- run `gofmt -w` on changed Go files
- run `go vet ./...`
- run `go test ./...`
- build the static binary with `CGO_ENABLED=0`
- update `README.md` and tests when behavior, catalog coverage, keys, CLI
  flags, or TUI controls change
- confirm the change preserves the v1 read-only and global-only scope
