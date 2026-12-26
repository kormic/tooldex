package tui

import (
	"fmt"

	"github.com/charmbracelet/lipgloss"
	"strings"
)

var spinnerFrames = []string{"⠋", "⠙", "⠹", "⠸", "⠼", "⠴", "⠦", "⠧", "⠇", "⠏"}

func (m *Model) spinnerFrame() string {
	return spinnerFrames[m.spinner%len(spinnerFrames)]
}

// View renders the whole screen. It never mutates model state.
func (m *Model) View() string {
	w := max(20, m.width)
	h := max(10, m.height)
	contentHeight := max(1, h-5)

	brand := m.brandLine(w)
	tabs := ""
	var content []string
	if !m.hasSnapshot {
		tabs = ""
		content = m.splashLines(w, contentHeight)
	} else {
		tabs = m.tabsLine()
		content = m.bodyLines(w, contentHeight)
	}
	content = fitContent(content, contentHeight)
	help := m.helpText()

	lines := make([]string, 0, contentHeight+5)
	lines = append(lines, clipANSI(brand, w))
	lines = append(lines, clipANSI(tabs, w))
	lines = append(lines, "")
	lines = append(lines, content...)
	lines = append(lines, "")
	lines = append(lines, styleMuted.Render(truncatePlain(help, w)))
	return strings.Join(lines, "\n")
}

func (m *Model) brandLine(w int) string {
	left := styleBrand.Render("◆ ToolDex") + " " + styleSubtitle.Render("global dev tool inventory")
	right := m.statusLine()
	gap := w - lipgloss.Width(left) - lipgloss.Width(right)
	if gap < 2 {
		return left
	}
	return left + strings.Repeat(" ", gap) + right
}

func (m *Model) statusLine() string {
	switch {
	case m.loading:
		text := "scanning global locations…"
		if m.hasSnapshot {
			text = "rescanning…"
		}
		return styleAmber.Render(m.spinnerFrame() + " " + text)
	case m.scanErr != "" && m.hasSnapshot:
		return styleRed.Render("rescan failed · showing previous snapshot")
	case m.hasSnapshot:
		return styleMuted.Render(fmt.Sprintf("scanned %s · %d ms", m.snapshot.ScannedAt.Local().Format("15:04:05"), m.snapshot.DurationMS))
	case m.scanErr != "":
		return styleRed.Render("scan failed")
	default:
		return ""
	}
}

func (m *Model) tabsLine() string {
	installed, _, issues := m.overviewCounts()
	items := []struct {
		v     viewKind
		label string
	}{
		{viewOverview, "1 Overview"},
		{viewTools, fmt.Sprintf("2 Tools %d", installed)},
		{viewIssues, fmt.Sprintf("3 Issues %d", issues)},
	}
	parts := make([]string, 0, len(items))
	for _, it := range items {
		st := styleTab
		if m.view == it.v {
			st = styleTabOn
		}
		parts = append(parts, st.Render(it.label))
	}
	return strings.Join(parts, " ")
}

func (m *Model) bodyLines(w, contentHeight int) []string {
	if m.showDetail {
		tool := m.toolByID(m.detailToolID)
		if tool == nil {
			return fitContent([]string{styleAmber.Render("That tool is no longer in the catalog.")}, contentHeight)
		}
		lines := m.buildDetailLines(*tool)
		return windowLines(lines, m.detailOffset, contentHeight)
	}
	switch m.view {
	case viewOverview:
		return windowLines(m.buildOverviewLines(w), m.overviewOffset, contentHeight)
	case viewTools:
		return m.buildToolsLines(w, contentHeight)
	case viewIssues:
		return windowLines(m.buildIssueLines(), m.issueOffset, contentHeight)
	}
	return fitContent(nil, contentHeight)
}

func (m *Model) helpText() string {
	switch {
	case m.searchMode:
		return "type to filter · enter apply · esc clear · backspace delete"
	case !m.hasSnapshot:
		if m.loading {
			return "q quit"
		}
		return "r retry · q quit"
	case m.showDetail:
		return "esc back · j/k scroll · 1-3 views · r rescan · q quit"
	case m.view == viewTools:
		return "↑↓/jk move · enter details · / search · f category · a all · 1-3 views · r rescan · q quit"
	case m.view == viewOverview:
		return "j/k scroll · enter tools · 1-3 views · r rescan · q quit"
	case m.view == viewIssues:
		return "j/k scroll · 1-3 views · r rescan · q quit"
	default:
		return "1-3 views · enter tools · r rescan · q quit"
	}
}

func (m *Model) splashLines(w, h int) []string {
	var block []string
	block = append(block, styleBrand.Render("◆ ToolDex"))
	block = append(block, styleMuted.Render("global dev tool inventory"))
	block = append(block, "")
	if m.scanErr != "" && !m.loading {
		block = append(block, styleRedB.Render("Scan failed"))
		for _, line := range wrapPlain(m.scanErr, max(20, intMin(w-6, 70))) {
			block = append(block, styleText.Render(line))
		}
		block = append(block, "")
		block = append(block, styleMuted.Render("Press r to retry, or q to quit."))
	} else {
		block = append(block, styleAmber.Render(m.spinnerFrame()+" Scanning installed dev tools…"))
		block = append(block, styleMuted.Render("RPM · dpkg · Flatpak · PATH · version managers · global packages"))
		block = append(block, "")
		block = append(block, styleMuted.Render("Project folders, node_modules, and container images are out of scope."))
	}

	if len(block) > h {
		block = block[:h]
	}
	out := make([]string, h)
	for i := range out {
		out[i] = ""
	}
	top := (h - len(block)) / 2
	for i, line := range block {
		lw := lipgloss.Width(line)
		left := (w - lw) / 2
		if left < 0 {
			left = 0
		}
		if top+i < len(out) {
			out[top+i] = strings.Repeat(" ", left) + line
		}
	}
	return out
}
