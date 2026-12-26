package catalog

import (
	"regexp"
	"slices"
	"strings"
)

// ToolForRPM returns every catalog tool that claims an installed RPM package.
func ToolForRPM(pkg string) []string {
	return toolsForPackage(pkg, compiledRPM)
}

// ToolForDEB accepts dpkg's architecture-qualified binary package names.
func ToolForDEB(pkg string) []string {
	name, _, _ := strings.Cut(pkg, ":")
	return toolsForPackage(name, compiledDEB)
}

func toolsForPackage(pkg string, patterns map[string][]*regexp.Regexp) []string {
	var ids []string
	for _, d := range definitions {
		for _, re := range patterns[d.ID] {
			if re.MatchString(pkg) {
				ids = append(ids, d.ID)
				break
			}
		}
	}
	return ids
}

// DEBPackageRole distinguishes default selectors and split components from
// independent installations such as code and code-insiders.
func DEBPackageRole(toolID, pkg string) (selector, split bool) {
	name, _, _ := strings.Cut(pkg, ":")
	for _, d := range definitions {
		if d.ID == toolID {
			return slices.Contains(d.DEBDefaults, name), d.DEBSplit
		}
	}
	return false, false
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
