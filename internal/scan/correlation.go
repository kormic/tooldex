package scan

import (
	"path/filepath"

	"tooldex/internal/model"
)

// mergeInstallations deduplicates records with the same tool + stable key.
// The first record wins for descriptive fields (RPM evidence, package name,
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

// coalesceRPMInstallations collapses package records that describe the same
// installed RPM version through different package names. Fedora commonly
// splits a metapackage (git) from the package that owns the binary (git-core);
// both are real RPM packages, but for an inventory of tools they are one
// installation. The winner is chosen deterministically by the shortest stable
// key, and its path/evidence fields are filled from the other records.
func coalesceRPMInstallations(in []model.Installation) []model.Installation {
	type group struct {
		tool, version, scope string
	}
	winners := map[group]int{}
	out := make([]model.Installation, 0, len(in))
	for _, rec := range in {
		if rec.Manager != "rpm" || rec.Version == "" {
			out = append(out, rec)
			continue
		}
		g := group{rec.ToolID, rec.Version, rec.Scope}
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
