// Command tooldex inventories globally installed development tools on Linux.
package main

import (
	"context"
	"encoding/json"
	"flag"
	"fmt"
	"os"
	"os/signal"
	"syscall"

	tea "github.com/charmbracelet/bubbletea"

	"tooldex/internal/model"
	"tooldex/internal/scan"
	"tooldex/internal/tui"
)

// version is overridden at build time with -ldflags "-X main.version=...".
var version = "dev"

func main() {
	jsonOut := flag.Bool("json", false, "print the inventory snapshot as JSON and exit")
	showVersion := flag.Bool("version", false, "print the version and exit")
	flag.Usage = func() {
		fmt.Fprintf(flag.CommandLine.Output(), `ToolDex %s — read-only inventory of globally installed dev tools

Usage:
  tooldex            launch the interactive TUI
  tooldex --json     print the current snapshot as JSON
  tooldex --version  print the version

ToolDex scans system and user-global installations only. It never installs,
removes, or upgrades tools, and it scans no project folders.
`, version)
		flag.PrintDefaults()
	}
	flag.Parse()

	if *showVersion {
		fmt.Printf("tooldex %s\n", version)
		return
	}
	if flag.NArg() > 0 {
		fmt.Fprintf(os.Stderr, "tooldex: unexpected argument %q (try --help)\n", flag.Arg(0))
		os.Exit(2)
	}

	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer stop()

	opts := scan.DefaultOptions()

	if *jsonOut {
		if err := writeJSON(ctx, opts); err != nil {
			fmt.Fprintln(os.Stderr, "tooldex:", err)
			os.Exit(1)
		}
		return
	}

	scanFn := func() (model.Snapshot, error) {
		return scan.Scan(ctx, opts), nil
	}
	program := tea.NewProgram(tui.New(scanFn), tea.WithAltScreen())
	if _, err := program.Run(); err != nil {
		stop()
		fmt.Fprintf(os.Stderr, "tooldex: interactive UI failed: %v\n(try --json for non-interactive output)\n", err)
		os.Exit(1)
	}
}

func writeJSON(ctx context.Context, opts scan.Options) error {
	snap := scan.Scan(ctx, opts)
	enc := json.NewEncoder(os.Stdout)
	enc.SetIndent("", "  ")
	enc.SetEscapeHTML(false)
	return enc.Encode(snap)
}
