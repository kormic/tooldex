package scan

import (
	"path/filepath"
	"strings"

	"tooldex/internal/catalog"
	"tooldex/internal/model"
)

// mergeInstallations deduplicates records with the same tool + stable key.
// The first record wins for descriptive fields (package evidence, package name,
// authoritative version); later records only fill gaps such as the binary path
// discovered by the PATH probe.
func mergeInstallations(in []model.Installation) []model.Installation {
	type identity struct{ tool, key string }
	index := map[identity]int{}
	out := make([]model.Installation, 0, len(in))
	for _, rec := range in {
		if rec.ToolID == "" || rec.Key == "" {
			continue
		}
		id := identity{rec.ToolID, rec.Key}
		if at, ok := index[id]; ok {
			cur := &out[at]
			if cur.Version == "" {
				cur.Version = rec.Version
			}
			if cur.Manager == "" {
				cur.Manager = rec.Manager
			}
			if cur.Method == "" {
				cur.Method = rec.Method
			}
			if cur.Package == "" {
				cur.Package = rec.Package
			}
			if cur.Path == "" {
				cur.Path = rec.Path
			}
			if cur.Scope == "" {
				cur.Scope = rec.Scope
			}
			if cur.Evidence == "" {
				cur.Evidence = rec.Evidence
			}
			if cur.ServiceState == "" {
				cur.ServiceState = rec.ServiceState
			}
			continue
		}
		index[id] = len(out)
		out = append(out, rec)
	}
	return out
}

// dpkg-query -S can report files from an unpacked, unconfigured package.
// After a complete -W query every confirmed package has a version. Retain
// unmatched executables as file evidence only.
func reconcileDPKGOwners(installs []model.Installation) {
	for i, rec := range installs {
		if rec.Manager == "dpkg" && rec.Version == "" && rec.Path != "" {
			installs[i] = model.Installation{
				ToolID:   rec.ToolID,
				Key:      "binary:" + canonical(rec.Path),
				Manager:  "standalone",
				Method:   model.MethodStandalone,
				Path:     rec.Path,
				Scope:    rec.Scope,
				Evidence: "Executable without a fully installed Debian package: " + rec.Path,
			}
		}
	}
}

// removeRedundantStandalones drops a standalone binary record when another,
// more specific probe already claims the same canonical executable path for
// the same tool. Example: the active nvm `node` appears in PATH as a standalone
// binary, while the Node probe already describes it as an nvm runtime.
func removeRedundantStandalones(in []model.Installation) []model.Installation {
	claimed := map[string]map[string]bool{} // tool -> canonical paths
	for _, rec := range in {
		if rec.Method == model.MethodStandalone || rec.Method == model.MethodShim || rec.Path == "" {
			continue
		}
		canon := canonical(rec.Path)
		if canon == "" {
			continue
		}
		if claimed[rec.ToolID] == nil {
			claimed[rec.ToolID] = map[string]bool{}
		}
		claimed[rec.ToolID][canon] = true
	}
	out := in[:0]
	for _, rec := range in {
		if rec.Method == model.MethodStandalone && rec.Manager == "standalone" && rec.Path != "" {
			if claimed[rec.ToolID][canonical(rec.Path)] {
				continue
			}
		}
		out = append(out, rec)
	}
	return out
}

// coalescePackageInstallations groups split packages of the same version
// (e.g. git/git-core on Fedora or openjdk-21-jre/-headless on Debian).
// Prefer the shortest stable key and keep any discovered binary path.
func coalescePackageInstallations(in []model.Installation) []model.Installation {
	type group struct {
		manager, tool, version, scope, arch string
		selector                            bool
	}
	winners := map[group]int{}
	out := make([]model.Installation, 0, len(in))
	for _, rec := range in {
		if (rec.Manager != "rpm" && rec.Manager != "dpkg") || rec.Version == "" {
			out = append(out, rec)
			continue
		}
		_, arch, _ := strings.Cut(rec.Package, ":")
		var selector, split bool
		if rec.Manager == "dpkg" {
			selector, split = catalog.DEBPackageRole(rec.ToolID, rec.Package)
			if !selector && !split {
				out = append(out, rec)
				continue
			}
		}
		g := group{rec.Manager, rec.ToolID, rec.Version, rec.Scope, arch, selector}
		if at, ok := winners[g]; ok {
			cur := &out[at]
			if len(rec.Key) < len(cur.Key) || (len(rec.Key) == len(cur.Key) && rec.Key < cur.Key) {
				// Replace the winner but retain any path already found.
				if cur.Path != "" && rec.Path == "" {
					rec.Path = cur.Path
				}
				if cur.ServiceState != "" && rec.ServiceState == "" {
					rec.ServiceState = cur.ServiceState
				}
				*cur = rec
			} else if cur.Path == "" && rec.Path != "" {
				cur.Path = rec.Path
			}
			continue
		}
		winners[g] = len(out)
		out = append(out, rec)
	}
	return out
}

// Debian's default selector (e.g. golang-go) often has a different version
// from its implementation (golang-1.24-go). Keep the selector as evidence
// when no implementation was found.
func removeRedundantDEBDefaults(in []model.Installation) []model.Installation {
	type group struct{ tool, arch string }
	count := map[group]int{}
	paths := map[group]string{}
	for _, rec := range in {
		if rec.Manager != "dpkg" {
			continue
		}
		_, arch, _ := strings.Cut(rec.Package, ":")
		g := group{rec.ToolID, arch}
		if selector, _ := catalog.DEBPackageRole(rec.ToolID, rec.Package); selector {
			if rec.Path != "" {
				paths[g] = rec.Path
			}
		} else {
			count[g]++
		}
	}
	out := in[:0]
	for _, rec := range in {
		if rec.Manager == "dpkg" {
			_, arch, _ := strings.Cut(rec.Package, ":")
			g := group{rec.ToolID, arch}
			if selector, _ := catalog.DEBPackageRole(rec.ToolID, rec.Package); count[g] > 0 && selector {
				continue
			}
			if count[g] == 1 && rec.Path == "" {
				rec.Path = paths[g]
			}
		}
		out = append(out, rec)
	}
	return out
}

// removeSupersededShims drops launcher shims when the same manager's runtime
// installations are already listed for that tool (for example an asdf node
// shim next to the asdf-managed Node versions it can select between). Shims for
// tools not otherwise exhausted, such as a Corepack pnpm shim, are kept.
func removeSupersededShims(in []model.Installation) []model.Installation {
	type managerTool struct{ manager, tool string }
	runtimes := map[managerTool]bool{}
	for _, rec := range in {
		if rec.Method == model.MethodVersionMgr {
			runtimes[managerTool{rec.Manager, rec.ToolID}] = true
		}
	}
	out := in[:0]
	for _, rec := range in {
		if rec.Method == model.MethodShim && runtimes[managerTool{rec.Manager, rec.ToolID}] {
			continue
		}
		out = append(out, rec)
	}
	return out
}

func canonical(path string) string {
	if resolved, err := filepath.EvalSymlinks(path); err == nil {
		return filepath.Clean(resolved)
	}
	return filepath.Clean(path)
}
