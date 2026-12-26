// Package model contains the serializable data shared by the scanner and TUI.
package model

import "time"

// SchemaVersion is bumped whenever the snapshot JSON shape changes.
const SchemaVersion = 1

// Probe statuses. A probe is only skipped when its underlying manager is not
// present on the host; that is different from a probe that ran and failed.
const (
	StatusComplete = "complete"
	StatusPartial  = "partial"
	StatusFailed   = "failed"
	StatusSkipped  = "skipped"
)

// Installation methods.
const (
	MethodRPMPackage  = "rpm-package"
	MethodDPKGPackage = "dpkg-package"
	MethodFlatpak     = "flatpak"
	MethodVersionMgr  = "version-manager"
	MethodGlobalPkg   = "global-package"
	MethodStandalone  = "standalone"
	MethodShim        = "shim"
)

// Installation scopes.
const (
	ScopeSystem = "system"
	ScopeUser   = "user"
)

// Service states.
const (
	ServiceRunning    = "running"
	ServiceStopped    = "stopped"
	ServiceUnknown    = "unknown"
	ServiceDaemonless = "daemonless"
)

// Snapshot is the complete, self-contained result of one scan. It is designed
// so a future version can persist snapshots and diff them without changing the
// scanner: identity lives in Installation.Key and every probe reports whether
// its evidence was complete.
type Snapshot struct {
	SchemaVersion int        `json:"schema_version"`
	SnapshotID    string     `json:"snapshot_id"`
	ScannedAt     time.Time  `json:"scanned_at"`
	DurationMS    int64      `json:"duration_ms"`
	Host          Host       `json:"host"`
	Tools         []Tool     `json:"tools"`
	ProbeRuns     []ProbeRun `json:"probe_runs"`
}

// Host describes the machine the snapshot was taken on.
type Host struct {
	Hostname        string           `json:"hostname,omitempty"`
	Distro          string           `json:"distro"`
	DistroID        string           `json:"distro_id"`
	VersionID       string           `json:"version_id,omitempty"`
	VersionCode     string           `json:"version_codename,omitempty"`
	IDLike          []string         `json:"id_like,omitempty"`
	Architecture    string           `json:"architecture"`
	Kernel          string           `json:"kernel,omitempty"`
	PackageManagers []PackageManager `json:"package_managers"`
}

// PackageManager is a package source detected on the host. Native means it is
// the distro's own package manager family; Flatpak/Snap/Homebrew are typically
// cross-distro.
type PackageManager struct {
	ID        string `json:"id"`
	Name      string `json:"name"`
	Available bool   `json:"available"`
	Native    bool   `json:"native"`
}

// Tool is a catalog entry plus every installation found for it. Catalog tools
// with no installations are still included, so consumers can compute coverage
// and a future "all tools" view needs no second data source.
type Tool struct {
	ID            string         `json:"id"`
	Name          string         `json:"name"`
	Category      string         `json:"category"`
	Description   string         `json:"description"`
	Aliases       []string       `json:"aliases,omitempty"`
	Installations []Installation `json:"installations"`
}

// Installation is one concrete installation of a tool. Version is deliberately
// absent from Key so an in-place upgrade keeps the same identity.
type Installation struct {
	ToolID       string `json:"tool_id"`
	Key          string `json:"key"`
	Version      string `json:"version,omitempty"`
	Manager      string `json:"manager"`
	Method       string `json:"method"`
	Package      string `json:"package,omitempty"`
	Path         string `json:"path,omitempty"`
	Scope        string `json:"scope"`
	Evidence     string `json:"evidence,omitempty"`
	ServiceState string `json:"service_state,omitempty"`
}

// ProbeRun records what a probe did, including incomplete evidence. Future
// history diffing must only infer removals from probes that completed on both
// sides of the comparison.
type ProbeRun struct {
	ID         string   `json:"id"`
	Name       string   `json:"name"`
	Status     string   `json:"status"`
	DurationMS int64    `json:"duration_ms"`
	Error      string   `json:"error,omitempty"`
	Notes      []string `json:"notes,omitempty"`
}
