// Package platform detects the Linux distribution and available package
// managers. Probing is separated from policy: the host records what exists,
// and catalog/probe code decides what it can query.
package platform

import (
	"bufio"
	"bytes"
	"strconv"
	"strings"

	"tooldex/internal/model"
)

// Options supplies the host-dependent operations so Detect is testable.
type Options struct {
	OS             string
	ProductVersion string
	LookPath       func(string) (string, error)
	OSRelease      []byte
	Hostname       string
	Architecture   string
	Kernel         string
}

type managerDef struct {
	id, name, command string
}

// Order is also the presentation order in the TUI.
var managerDefs = []managerDef{
	{"rpm", "RPM", "rpm"},
	{"dnf", "DNF", "dnf"},
	{"apt", "APT", "apt"},
	{"dpkg", "dpkg", "dpkg"},
	{"pacman", "pacman", "pacman"},
	{"zypper", "zypper", "zypper"},
	{"apk", "apk", "apk"},
	{"flatpak", "Flatpak", "flatpak"},
	{"snap", "Snap", "snap"},
	{"nix", "Nix", "nix"},
	{"brew", "Homebrew", "brew"},
}

// Detect builds host metadata from os-release and available commands.
func Detect(opts Options) model.Host {
	if opts.OS == "darwin" {
		return model.Host{Hostname: opts.Hostname, Distro: "macOS", DistroID: "macos", VersionID: opts.ProductVersion, Architecture: opts.Architecture, Kernel: opts.Kernel, PackageManagers: []model.PackageManager{}}
	}
	fields := ParseOSRelease(opts.OSRelease)
	id := fields["ID"]
	pretty := fields["PRETTY_NAME"]
	if pretty == "" {
		pretty = fields["NAME"]
	}
	if pretty == "" {
		pretty = "Unknown Linux"
	}
	idLike := strings.Fields(fields["ID_LIKE"])

	h := model.Host{
		Hostname:        opts.Hostname,
		Distro:          pretty,
		DistroID:        id,
		VersionID:       fields["VERSION_ID"],
		VersionCode:     fields["VERSION_CODENAME"],
		IDLike:          idLike,
		Architecture:    opts.Architecture,
		Kernel:          opts.Kernel,
		PackageManagers: []model.PackageManager{},
	}

	native := nativeManagers(id, idLike)
	for _, def := range managerDefs {
		if opts.LookPath == nil {
			continue
		}
		if _, err := opts.LookPath(def.command); err != nil {
			continue
		}
		h.PackageManagers = append(h.PackageManagers, model.PackageManager{
			ID:        def.id,
			Name:      def.name,
			Available: true,
			Native:    native[def.id],
		})
	}
	return h
}

// ParseOSRelease parses the KEY=VALUE format used by /etc/os-release.
func ParseOSRelease(data []byte) map[string]string {
	out := map[string]string{}
	sc := bufio.NewScanner(bytes.NewReader(data))
	for sc.Scan() {
		line := strings.TrimSpace(sc.Text())
		if line == "" || strings.HasPrefix(line, "#") {
			continue
		}
		key, val, ok := strings.Cut(line, "=")
		if !ok {
			continue
		}
		key = strings.TrimSpace(key)
		val = strings.TrimSpace(val)
		if len(val) >= 2 && (val[0] == '"' || val[0] == '\'') && val[len(val)-1] == val[0] {
			if val[0] == '"' {
				if unquoted, err := strconv.Unquote(val); err == nil {
					val = unquoted
				} else {
					val = val[1 : len(val)-1]
				}
			} else {
				val = val[1 : len(val)-1]
			}
		}
		out[key] = val
	}
	return out
}

func nativeManagers(id string, idLike []string) map[string]bool {
	family := map[string]bool{strings.ToLower(id): true}
	for _, v := range idLike {
		family[strings.ToLower(v)] = true
	}
	native := map[string]bool{}
	add := func(ids ...string) {
		for _, v := range ids {
			native[v] = true
		}
	}
	for fam := range family {
		switch fam {
		case "fedora", "rhel", "centos", "rocky", "almalinux", "ol", "amzn":
			add("rpm", "dnf")
		case "debian", "ubuntu", "linuxmint", "pop", "raspbian":
			add("apt", "dpkg")
		case "arch", "archlinux", "manjaro", "endeavouros":
			add("pacman")
		case "opensuse", "suse", "sles", "opensuse-leap", "opensuse-tumbleweed":
			add("zypper", "rpm")
		case "alpine":
			add("apk")
		case "nixos":
			add("nix")
		}
	}
	return native
}

// Manager returns the package-manager record for id, if available.
func Manager(h model.Host, id string) (model.PackageManager, bool) {
	for _, pm := range h.PackageManagers {
		if pm.ID == id && pm.Available {
			return pm, true
		}
	}
	return model.PackageManager{}, false
}

// NativeManagerNames returns the native package managers in display order.
func NativeManagerNames(h model.Host) []string {
	var out []string
	for _, pm := range h.PackageManagers {
		if pm.Native {
			out = append(out, pm.Name)
		}
	}
	return out
}
