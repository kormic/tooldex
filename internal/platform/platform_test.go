package platform

import (
	"fmt"
	"slices"
	"testing"

	"tooldex/internal/model"
)

func TestParseOSRelease(t *testing.T) {
	data := []byte(`# comment
NAME="Fedora Linux"
PRETTY_NAME="Fedora Linux 45 (Workstation Edition)"
ID=fedora
VERSION_ID=45
ID_LIKE="rhel centos fedora"
VERSION_CODENAME=''
EMPTY=
QUOTED_ESCAPE="a \"quoted\" value"
`)
	got := ParseOSRelease(data)
	if got["NAME"] != "Fedora Linux" || got["PRETTY_NAME"] != "Fedora Linux 45 (Workstation Edition)" {
		t.Errorf("name fields = %q / %q", got["NAME"], got["PRETTY_NAME"])
	}
	if got["ID"] != "fedora" || got["VERSION_ID"] != "45" || got["VERSION_CODENAME"] != "" {
		t.Errorf("simple fields = %+v", got)
	}
	if got["ID_LIKE"] != "rhel centos fedora" {
		t.Errorf("ID_LIKE = %q", got["ID_LIKE"])
	}
	if got["QUOTED_ESCAPE"] != `a "quoted" value` {
		t.Errorf("quoted value = %q", got["QUOTED_ESCAPE"])
	}
	if _, ok := got["# comment"]; ok {
		t.Errorf("comment was parsed as a key")
	}
}

func lookPathFor(names ...string) func(string) (string, error) {
	set := map[string]bool{}
	for _, n := range names {
		set[n] = true
	}
	return func(name string) (string, error) {
		if set[name] {
			return "/usr/bin/" + name, nil
		}
		return "", fmt.Errorf("not found: %s", name)
	}
}

func findManager(h model.Host, id string) (model.PackageManager, bool) {
	for _, pm := range h.PackageManagers {
		if pm.ID == id {
			return pm, true
		}
	}
	return model.PackageManager{}, false
}

func TestDetectFedora(t *testing.T) {
	host := Detect(Options{
		LookPath:     lookPathFor("rpm", "dnf", "flatpak"),
		OSRelease:    []byte("NAME=\"Fedora Linux\"\nPRETTY_NAME=\"Fedora Linux 45 (Workstation Edition)\"\nID=fedora\nVERSION_ID=45\n"),
		Hostname:     "workstation",
		Architecture: "amd64",
		Kernel:       "7.3.0-test",
	})
	if host.Distro != "Fedora Linux 45 (Workstation Edition)" || host.DistroID != "fedora" || host.VersionID != "45" {
		t.Errorf("host identity = %+v", host)
	}
	if host.Architecture != "amd64" || host.Kernel != "7.3.0-test" || host.Hostname != "workstation" {
		t.Errorf("host runtime fields = %+v", host)
	}
	if len(host.PackageManagers) != 3 {
		t.Fatalf("managers = %+v", host.PackageManagers)
	}
	for _, tc := range []struct {
		id     string
		native bool
	}{
		{"rpm", true},
		{"dnf", true},
		{"flatpak", false},
	} {
		pm, ok := findManager(host, tc.id)
		if !ok {
			t.Errorf("missing manager %q", tc.id)
			continue
		}
		if !pm.Available || pm.Native != tc.native {
			t.Errorf("%s manager = %+v, want native=%v", tc.id, pm, tc.native)
		}
	}
	if got := NativeManagerNames(host); !slices.Equal(got, []string{"RPM", "DNF"}) {
		t.Errorf("native manager names = %v", got)
	}
	if _, ok := findManager(host, "apt"); ok {
		t.Errorf("apt should not be present")
	}
}

func TestDetectDerivativeAndMissingOSRelease(t *testing.T) {
	host := Detect(Options{
		LookPath:     lookPathFor("rpm", "apt", "flatpak", "snap"),
		OSRelease:    []byte("ID=linuxmint\nID_LIKE=\"ubuntu debian\"\n"),
		Architecture: "arm64",
	})
	if host.Distro != "Unknown Linux" || host.DistroID != "linuxmint" {
		t.Errorf("fallback host = %+v", host)
	}
	if pm, ok := findManager(host, "apt"); !ok || !pm.Native {
		t.Errorf("apt should be native through ID_LIKE: %+v", pm)
	}
	if pm, ok := findManager(host, "rpm"); !ok || pm.Native {
		t.Errorf("rpm should be available but not native on mint: %+v", pm)
	}
	if pm, ok := findManager(host, "snap"); !ok || pm.Native {
		t.Errorf("snap should be available and cross-distro: %+v", pm)
	}
	if pm, ok := findManager(host, "flatpak"); !ok || pm.Native {
		t.Errorf("flatpak should be available and cross-distro: %+v", pm)
	}
}

func TestDetectNoManagers(t *testing.T) {
	host := Detect(Options{LookPath: lookPathFor(), OSRelease: []byte("ID=nixos\nPRETTY_NAME=\"NixOS 26.05\""), Architecture: "amd64"})
	if host.PackageManagers == nil || len(host.PackageManagers) != 0 {
		t.Errorf("PackageManagers should be an empty non-nil slice: %#v", host.PackageManagers)
	}
}
