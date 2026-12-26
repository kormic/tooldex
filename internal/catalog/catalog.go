// Package catalog holds the declarative ToolDex tool definitions.
//
// The catalog is intentionally data, not detection logic. Adding a tool should
// normally only require adding a Definition here; the probes consume package
// patterns, binary names, and global package names generically.
package catalog

import (
	"regexp"
)

// Definition describes a development tool and every known way it is installed.
type Definition struct {
	ID          string
	Name        string
	Category    string
	Description string
	Aliases     []string

	// Binaries are looked up in PATH and standard global binary directories.
	Binaries []Binary

	// RPMPatterns are matched against installed RPM package names. Patterns
	// are anchored by the author (^...$). This covers versioned package names
	// such as nodejs22 without listing every release forever.
	RPMPatterns []string

	// DEBPatterns match Debian binary package names without a :architecture
	// qualifier. DEBDefaults names packages that select the distro default
	// and are redundant when the concrete runtime is also installed.
	DEBPatterns []string
	DEBDefaults []string

	// DEBSplit groups same-version components of one installation.
	DEBSplit bool

	// DEBConflicts provide unrelated executables with the same name.
	DEBConflicts []string

	// FlatpakIDs are application IDs reported by `flatpak list`.
	FlatpakIDs []string

	// NPMPackages are package names that can be installed globally with npm,
	// pnpm, Yarn, or Bun.
	NPMPackages []NPMPackage

	// JetBrainsCodes are product codes from JetBrains product-info.json
	// (for example "IU" for IntelliJ IDEA Ultimate or "PC" for PyCharm
	// Community).
	JetBrainsCodes []string

	// VersionRegex overrides the default version-number regex for all binaries
	// of this tool unless a Binary specifies its own.
	VersionRegex string
}

// Binary describes an executable that identifies a tool.
type Binary struct {
	Name        string
	VersionArgs []string
	// VersionRegex overrides the default version-number regex when set.
	VersionRegex string
	// TimeoutMS overrides the default version-command timeout when > 0.
	TimeoutMS int
}

// NPMPackage maps a globally installed Node package to a tool.
type NPMPackage struct {
	Name string
	// Binaries are optional hints used only for tests/documentation; discovery
	// reads the package's own package.json "bin" field where possible.
	Binaries []string
}

// CategoryOrder controls category presentation in the TUI and reports.
var CategoryOrder = []string{
	"Runtime",
	"Package manager",
	"Version manager",
	"JavaScript tooling",
	"Language toolchain",
	"Container",
	"AI",
	"Version control",
	"Editor / IDE",
	"API client",
}

const defaultVersionPattern = `(\d+\.\d+(?:\.\d+)?(?:[-.+~][0-9A-Za-z]+)*)`

var (
	definitions []Definition
	compiledRPM map[string][]*regexp.Regexp
	compiledDEB map[string][]*regexp.Regexp
)

func init() {
	definitions = append([]Definition(nil), rawDefinitions...)
	compiledRPM = make(map[string][]*regexp.Regexp, len(definitions))
	compiledDEB = make(map[string][]*regexp.Regexp, len(definitions))
	for _, d := range definitions {
		for _, pattern := range d.RPMPatterns {
			compiledRPM[d.ID] = append(compiledRPM[d.ID], regexp.MustCompile(pattern))
		}
		for _, pattern := range d.DEBPatterns {
			compiledDEB[d.ID] = append(compiledDEB[d.ID], regexp.MustCompile(pattern))
		}
		for _, name := range d.DEBDefaults {
			compiledDEB[d.ID] = append(compiledDEB[d.ID], regexp.MustCompile("^"+regexp.QuoteMeta(name)+"$"))
		}
	}
}

// All returns the catalog in stable presentation order.
func All() []Definition {
	out := make([]Definition, len(definitions))
	copy(out, definitions)
	return out
}

// Categories returns category names in display order.
func Categories() []string {
	out := make([]string, len(CategoryOrder))
	copy(out, CategoryOrder)
	return out
}
