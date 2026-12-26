package tui

import (
	"fmt"

	"github.com/charmbracelet/lipgloss"
	"strings"

	"tooldex/internal/model"
)

func (m *Model) buildDetailLines(t model.Tool) []string {
	w := max(20, m.width)
	var lines []string
	add := func(ls ...string) { lines = append(lines, ls...) }

	add(styleAccentB.Render("◆ "+t.Name) + "  " + styleMuted.Render(t.Category))
	if t.Description != "" {
		for _, l := range wrapPlain(t.Description, w-2) {
			add("  " + styleText.Render(l))
		}
	}
	if len(t.Aliases) > 0 {
		for _, l := range wrapPlain("Also known as: "+strings.Join(t.Aliases, ", "), w-2) {
			add("  " + styleMuted.Render(l))
		}
	}
	add("")

	if len(t.Installations) == 0 {
		add(styleAmber.Render("  Not detected in system or user-global locations."))
		add("")
		for _, l := range wrapPlain("Project-local packages, node_modules, and container images are intentionally out of scope in v1.", w-2) {
			add("  " + styleMuted.Render(l))
		}
		add("")
		add("  " + styleMuted.Render("Press r to rescan or esc to go back."))
		return lines
	}

	for i, in := range t.Installations {
		add(styleTitle.Render(fmt.Sprintf("● Installation %d of %d", i+1, len(t.Installations))))
		version := strings.TrimSpace(in.Version)
		verStyled := styleAccentB.Render(version)
		if version == "" {
			version = "version unknown"
			verStyled = styleMuted.Render(version)
		}
		metaPlain := strings.Join(nonEmpty(managerLabel(in.Manager), methodLabel(in.Method), scopeLabel(in.Scope)), " · ")
		plainLine := "  " + version + "  " + metaPlain
		if lipgloss.Width(plainLine) <= w {
			add("  " + verStyled + "  " + styleMuted.Render(metaPlain))
		} else {
			for _, l := range wrapPlain("  "+version+"  "+metaPlain, w) {
				add(styleText.Render(l))
			}
		}
		if in.Path != "" {
			appendField(&lines, "Path", in.Path, w, styleText)
		}
		if in.Package != "" {
			appendField(&lines, "Package", in.Package, w, styleText)
		}
		if in.ServiceState != "" {
			appendStyledField(&lines, "Service", serviceLabel(in.ServiceState), serviceStyle(in.ServiceState), w)
		}
		if in.Evidence != "" {
			appendField(&lines, "Evidence", in.Evidence, w, styleMuted)
		}
		appendField(&lines, "Key", in.Key, w, styleMuted)
		add("")
	}
	return lines
}

// appendField adds an indented label/value pair, wrapping long values such as
// paths and stable keys with a hanging indent.
func appendField(lines *[]string, label, value string, width int, valStyle lipgloss.Style) {
	indent := "  "
	labelW := 10
	prefix := indent + padRight(label, labelW) + "  "
	prefixW := lipgloss.Width(prefix)
	valW := max(8, width-prefixW)
	chunks := wrapPlain(value, valW)
	if len(chunks) == 0 {
		chunks = []string{""}
	}
	for i, ch := range chunks {
		if i == 0 {
			*lines = append(*lines, styleMuted.Render(prefix)+valStyle.Render(ch))
		} else {
			*lines = append(*lines, strings.Repeat(" ", prefixW)+valStyle.Render(ch))
		}
	}
}

func appendStyledField(lines *[]string, label, value string, valStyle lipgloss.Style, width int) {
	indent := "  "
	labelW := 10
	prefix := indent + padRight(label, labelW) + "  "
	plain := prefix + value
	if lipgloss.Width(plain) <= width {
		*lines = append(*lines, styleMuted.Render(prefix)+valStyle.Render(value))
		return
	}
	appendField(lines, label, value, width, valStyle)
}

func nonEmpty(items ...string) []string {
	var out []string
	for _, it := range items {
		if it != "" {
			out = append(out, it)
		}
	}
	return out
}

func managerLabel(m string) string {
	switch m {
	case "rpm":
		return "RPM"
	case "yarn":
		return "Yarn"
	case "flatpak":
		return "Flatpak"
	case "corepack":
		return "Corepack"
	case "nvm":
		return "nvm"
	case "fnm":
		return "fnm"
	case "volta":
		return "Volta"
	case "asdf":
		return "asdf"
	case "mise":
		return "mise"
	case "pyenv":
		return "pyenv"
	case "rustup":
		return "rustup"
	case "standalone", "":
		return "standalone"
	default:
		return m
	}
}

func methodLabel(method string) string {
	switch method {
	case model.MethodRPMPackage:
		return "RPM package"
	case model.MethodDPKGPackage:
		return "Debian package"
	case model.MethodFlatpak:
		return "Flatpak app"
	case model.MethodVersionMgr:
		return "version-manager runtime"
	case model.MethodGlobalPkg:
		return "global Node package"
	case model.MethodShim:
		return "shim"
	case model.MethodStandalone:
		return "standalone install"
	default:
		return method
	}
}

func scopeLabel(scope string) string {
	switch scope {
	case model.ScopeSystem:
		return "system"
	case model.ScopeUser:
		return "user"
	default:
		return scope
	}
}

func serviceLabel(state string) string {
	switch state {
	case model.ServiceRunning:
		return "running"
	case model.ServiceStopped:
		return "stopped"
	case model.ServiceUnknown:
		return "unknown"
	case model.ServiceDaemonless:
		return "daemonless"
	default:
		return state
	}
}

func serviceStyle(state string) lipgloss.Style {
	switch state {
	case model.ServiceRunning:
		return styleGreenB
	case model.ServiceStopped:
		return styleRedB
	case model.ServiceDaemonless:
		return styleAccent
	case model.ServiceUnknown:
		return styleAmber
	default:
		return styleMuted
	}
}
