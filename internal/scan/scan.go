// Package scan orchestrates probes, correlates their evidence, and produces a
// single immutable inventory snapshot. It is the only package that knows about
// all probe kinds; the TUI consumes only model.Snapshot.
package scan

import (
	"context"
	"crypto/rand"
	"encoding/hex"
	"os"
	"sort"
	"sync"
	"time"

	"tooldex/internal/catalog"
	"tooldex/internal/model"
	"tooldex/internal/platform"
	"tooldex/internal/probe"
)

// Scan runs every applicable probe and returns one snapshot. Probe failures are
// represented in the snapshot (with partial/failed ProbeRuns) rather than
// aborting the whole scan, so one broken package manager cannot hide every
// other result.
func Scan(ctx context.Context, opts Options) model.Snapshot {
	started := time.Now()
	if opts.Runner == nil {
		opts.Runner = probe.ExecRunner{}
	}
	if opts.Getenv == nil {
		opts.Getenv = os.Getenv
	}
	if opts.Now == nil {
		opts.Now = time.Now
	}
	scannedAt := opts.Now()
	if opts.PathDirs == nil {
		opts.PathDirs = defaultPathDirsForOS(opts.Home, opts.Getenv, opts.IncludeSystem, opts.OS)
	}

	env := &probe.Env{
		OS:            opts.OS,
		Home:          opts.Home,
		Getenv:        opts.Getenv,
		Runner:        opts.Runner,
		PathDirs:      opts.PathDirs,
		IncludeSystem: opts.IncludeSystem,
	}
	productVersion := ""
	var hostResult probe.Result
	if opts.OS == "darwin" {
		productVersion, opts.Kernel, hostResult = probe.RunDarwinHost(ctx, env)
	}
	host := platform.Detect(platform.Options{
		OS:             opts.OS,
		ProductVersion: productVersion,
		LookPath:       opts.Runner.LookPath,
		OSRelease:      opts.OSRelease,
		Hostname:       opts.Hostname,
		Architecture:   opts.Architecture,
		Kernel:         opts.Kernel,
	})

	type probeDef struct {
		id   string
		name string
		fn   func() probe.Result
	}
	defs := []probeDef{}
	if opts.OS == "darwin" {
		defs = append(defs, probeDef{"host-metadata", "macOS host metadata", func() probe.Result { return hostResult }})
	} else {
		defs = append(defs,
			probeDef{"rpm-packages", "RPM package database", func() probe.Result { return probe.RunRPM(ctx, env, host) }},
			probeDef{"dpkg-packages", "Debian package database (dpkg)", func() probe.Result { return probe.RunDPKG(ctx, env, host) }},
			probeDef{"flatpak-apps", "Flatpak applications", func() probe.Result { return probe.RunFlatpak(ctx, env, host) }})
	}
	defs = append(defs,
		probeDef{"path-binaries", "Global binaries and PATH", func() probe.Result { return probe.RunPathBinaries(ctx, env, host) }},
		probeDef{"jetbrains-ides", "JetBrains Toolbox and IDE directories", func() probe.Result { return probe.RunJetBrains(env) }},
		probeDef{"node-ecosystem", "Node runtimes, version managers, and global packages", func() probe.Result { return probe.RunNodeEcosystem(env) }},
	)

	results := make([]probe.Result, len(defs))
	runs := make([]model.ProbeRun, len(defs))
	var wg sync.WaitGroup
	for i, def := range defs {
		i, def := i, def
		wg.Add(1)
		go func() {
			defer wg.Done()
			pStart := time.Now()
			res := def.fn()
			if res.Status == "" {
				if res.Error != "" || len(res.Notes) > 0 {
					res.Status = model.StatusPartial
				} else {
					res.Status = model.StatusComplete
				}
			}
			results[i] = res
			runs[i] = model.ProbeRun{
				ID:         def.id,
				Name:       def.name,
				Status:     res.Status,
				DurationMS: time.Since(pStart).Milliseconds(),
				Error:      res.Error,
				Notes:      res.Notes,
			}
		}()
	}
	wg.Wait()

	var all []model.Installation
	var dpkgComplete bool
	for i, res := range results {
		if defs[i].id == "dpkg-packages" {
			dpkgComplete = res.Status == model.StatusComplete
		}
		all = append(all, res.Installations...)
	}
	installs := mergeInstallations(all)
	if dpkgComplete {
		reconcileDPKGOwners(installs)
	}
	installs = removeRedundantStandalones(installs)
	installs = removeSupersededShims(installs)
	if opts.OS != "darwin" {
		installs = coalescePackageInstallations(installs)
		installs = removeRedundantDEBDefaults(installs)
	}
	installs = mergeInstallations(installs)

	// Service state is checked only after correlation so Docker/Ollama
	// installations found by any probe are annotated exactly once.
	svcStart := time.Now()
	svcRes, annotated := probe.RunServices(ctx, env, host, installs)
	if svcRes.Status == "" {
		svcRes.Status = model.StatusComplete
	}
	installs = annotated
	runs = append(runs, model.ProbeRun{
		ID:         "services",
		Name:       "Service state (Docker, Ollama)",
		Status:     svcRes.Status,
		DurationMS: time.Since(svcStart).Milliseconds(),
		Error:      svcRes.Error,
		Notes:      svcRes.Notes,
	})

	byTool := map[string][]model.Installation{}
	knownTools := map[string]bool{}
	for _, def := range catalog.All() {
		knownTools[def.ID] = true
	}
	for _, in := range installs {
		if !knownTools[in.ToolID] {
			continue
		}
		byTool[in.ToolID] = append(byTool[in.ToolID], in)
	}
	for id := range byTool {
		sort.SliceStable(byTool[id], func(i, j int) bool {
			a, b := byTool[id][i], byTool[id][j]
			if a.Key != b.Key {
				return a.Key < b.Key
			}
			return a.Path < b.Path
		})
	}

	tools := make([]model.Tool, 0)
	for _, def := range catalog.All() {
		ins := byTool[def.ID]
		if ins == nil {
			ins = []model.Installation{}
		}
		tools = append(tools, model.Tool{
			ID:            def.ID,
			Name:          def.Name,
			Category:      def.Category,
			Description:   def.Description,
			Aliases:       append([]string(nil), def.Aliases...),
			Installations: ins,
		})
	}

	if host.PackageManagers == nil {
		host.PackageManagers = []model.PackageManager{}
	}
	return model.Snapshot{
		SchemaVersion: model.SchemaVersion,
		SnapshotID:    newSnapshotID(scannedAt),
		ScannedAt:     scannedAt,
		DurationMS:    time.Since(started).Milliseconds(),
		Host:          host,
		Tools:         tools,
		ProbeRuns:     runs,
	}
}

func newSnapshotID(t time.Time) string {
	var b [6]byte
	if _, err := rand.Read(b[:]); err == nil {
		return "snap_" + hex.EncodeToString(b[:])
	}
	return "snap_" + t.UTC().Format("20060102T150405")
}
