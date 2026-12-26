package tui

import (
	"fmt"
	"sort"
	"strings"

	"github.com/charmbracelet/lipgloss"

	"tooldex/internal/catalog"
	"tooldex/internal/model"
)

var (
	styleBrand    = lipgloss.NewStyle().Bold(true).Foreground(lipgloss.Color("39"))
	styleSubtitle = lipgloss.NewStyle().Foreground(lipgloss.Color("245"))
	styleText     = lipgloss.NewStyle().Foreground(lipgloss.Color("252"))
	styleBold     = lipgloss.NewStyle().Bold(true).Foreground(lipgloss.Color("255"))
	styleMuted    = lipgloss.NewStyle().Foreground(lipgloss.Color("244"))
	styleAccent   = lipgloss.NewStyle().Foreground(lipgloss.Color("39"))
	styleAccentB  = lipgloss.NewStyle().Foreground(lipgloss.Color("39")).Bold(true)
	styleGreen    = lipgloss.NewStyle().Foreground(lipgloss.Color("78"))
	styleGreenB   = lipgloss.NewStyle().Foreground(lipgloss.Color("78")).Bold(true)
	styleAmber    = lipgloss.NewStyle().Foreground(lipgloss.Color("214"))
	styleAmberB   = lipgloss.NewStyle().Foreground(lipgloss.Color("214")).Bold(true)
	styleRed      = lipgloss.NewStyle().Foreground(lipgloss.Color("203"))
	styleRedB     = lipgloss.NewStyle().Foreground(lipgloss.Color("203")).Bold(true)
	styleTab      = lipgloss.NewStyle().Padding(0, 1).Foreground(lipgloss.Color("250"))
	styleTabOn    = lipgloss.NewStyle().Padding(0, 1).Bold(true).Foreground(lipgloss.Color("16")).Background(lipgloss.Color("39"))
	styleBox      = lipgloss.NewStyle().Border(lipgloss.RoundedBorder()).BorderForeground(lipgloss.Color("240")).Padding(0, 1)
	styleTitle    = lipgloss.NewStyle().Bold(true).Foreground(lipgloss.Color("39"))
)

var spinnerFrames = []string{"⠋", "⠙", "⠹", "⠸", "⠼", "⠴", "⠦", "⠧", "⠇", "⠏"}

func (m *Model) spinnerFrame() string {
	return spinnerFrames[m.spinner%len(spinnerFrames)]
}

// View renders the whole screen. It never mutates model state.
func (m *Model) View() string {
	w := max(20, m.width)
	h := max(10, m.height)
	cH := max(1, h-5)

	brand := m.brandLine(w)
	tabs := ""
	var content []string
	if !m.hasSnap {
		tabs = ""
		content = m.splashLines(w, cH)
	} else {
		tabs = m.tabsLine()
		content = m.bodyLines(w, cH)
	}
	content = fitContent(content, cH)
	help := m.helpText()

	lines := make([]string, 0, cH+5)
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
		if m.hasSnap {
			text = "rescanning…"
		}
		return styleAmber.Render(m.spinnerFrame() + " " + text)
	case m.scanErr != "" && m.hasSnap:
		return styleRed.Render("rescan failed · showing previous snapshot")
	case m.hasSnap:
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

func (m *Model) bodyLines(w, cH int) []string {
	if m.detail {
		tool := m.toolByID(m.detailID)
		if tool == nil {
			return fitContent([]string{styleAmber.Render("That tool is no longer in the catalog.")}, cH)
		}
		lines := m.buildDetailLines(*tool)
		return windowLines(lines, m.detailOffset, cH)
	}
	switch m.view {
	case viewOverview:
		return windowLines(m.buildOverviewLines(w), m.overviewOffset, cH)
	case viewTools:
		return m.buildToolsLines(w, cH)
	case viewIssues:
		return windowLines(m.buildIssueLines(), m.issueOffset, cH)
	}
	return fitContent(nil, cH)
}

func (m *Model) helpText() string {
	switch {
	case m.searchMode:
		return "type to filter · enter apply · esc clear · backspace delete"
	case !m.hasSnap:
		if m.loading {
			return "q quit"
		}
		return "r retry · q quit"
	case m.detail:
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
		block = append(block, styleMuted.Render("RPM · Flatpak · PATH · version managers · global packages"))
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

// ---------- Overview ----------

func (m *Model) overviewCounts() (installedTools, totalInstallations, issueProbes int) {
	for _, t := range m.snapshot.Tools {
		if len(t.Installations) > 0 {
			installedTools++
		}
		totalInstallations += len(t.Installations)
	}
	for _, r := range m.snapshot.ProbeRuns {
		if r.Status == model.StatusPartial || r.Status == model.StatusFailed {
			issueProbes++
		}
	}
	return
}

func (m *Model) buildOverviewLines(w int) []string {
	installed, totalInstalls, issues := m.overviewCounts()
	totalTools := len(m.snapshot.Tools)
	var lines []string
	add := func(ls ...string) { lines = append(lines, ls...) }

	// Host box.
	host := m.snapshot.Host
	arch := host.Architecture
	if arch == "" {
		arch = "unknown arch"
	}
	parts := []string{arch}
	if host.Kernel != "" {
		parts = append(parts, "kernel "+host.Kernel)
	}
	pms := make([]string, 0, len(host.PackageManagers))
	for _, pm := range host.PackageManagers {
		if pm.Available {
			pms = append(pms, pm.Name)
		}
	}
	if len(pms) > 0 {
		parts = append(parts, strings.Join(pms, " · "))
	} else {
		parts = append(parts, "no package manager detected")
	}
	if w >= 60 {
		inner := max(10, w-4)
		hostName := host.Distro
		if hostName == "" {
			hostName = "Unknown Linux"
		}
		hostLines := []string{
			styleAccentB.Render(truncatePlain(hostName, inner)),
			styleMuted.Render(truncatePlain(strings.Join(parts, " · "), inner)),
		}
		add(m.boxLines(hostLines, inner)...)
	} else {
		add(styleAccentB.Render(truncatePlain(host.Distro, w)))
		add(styleMuted.Render(truncatePlain(strings.Join(parts, " · "), w)))
	}

	add("")

	// Stats row.
	if w >= 78 {
		total := w - 2 // two one-space gaps
		w1 := total / 3
		w2 := w1
		w3 := total - w1 - w2
		issueStyle := styleGreenB
		issueSuffix := "all clean"
		if issues > 0 {
			issueStyle = styleAmberB
			issueSuffix = "need attention"
		}
		c1 := m.cardLines("TOOLS PRESENT", fmt.Sprint(installed), fmt.Sprintf("/ %d cataloged", totalTools), styleAccentB, w1)
		c2 := m.cardLines("INSTALLATIONS", fmt.Sprint(totalInstalls), "records", styleAccentB, w2)
		c3 := m.cardLines("SCAN ISSUES", fmt.Sprint(issues), issueSuffix, issueStyle, w3)
		joined := lipgloss.JoinHorizontal(lipgloss.Top,
			strings.Join(c1, "\n"), " ", strings.Join(c2, "\n"), " ", strings.Join(c3, "\n"))
		add(strings.Split(joined, "\n")...)
	} else {
		inner := max(8, w-4)
		plain := fmt.Sprintf("Tools %d/%d · Installations %d · Scan issues %d", installed, totalTools, totalInstalls, issues)
		add(m.boxLines([]string{styleText.Render(truncatePlain(plain, inner))}, inner)...)
	}

	add("")
	add(styleTitle.Render("CATEGORIES") + styleMuted.Render("  installed / cataloged"))

	// Category grid in catalog order.
	type catCount struct {
		name      string
		installed int
		total     int
	}
	counts := map[string]*catCount{}
	for _, c := range catalog.Categories() {
		counts[c] = &catCount{name: c}
	}
	for _, t := range m.snapshot.Tools {
		cc := counts[t.Category]
		if cc == nil {
			cc = &catCount{name: t.Category}
			counts[t.Category] = cc
		}
		cc.total++
		if len(t.Installations) > 0 {
			cc.installed++
		}
	}
	var cats []catCount
	seenCat := map[string]bool{}
	for _, c := range catalog.Categories() {
		seenCat[c] = true
		if cc := counts[c]; cc != nil && cc.total > 0 {
			cats = append(cats, *cc)
		}
	}
	var extras []string
	for c, cc := range counts {
		if !seenCat[c] && cc.total > 0 {
			extras = append(extras, c)
		}
	}
	sort.Strings(extras)
	for _, c := range extras {
		cats = append(cats, *counts[c])
	}

	cols := 1
	if w >= 72 {
		cols = 2
	}
	colW := (w - 2*(cols-1)) / cols
	if colW < 12 {
		cols = 1
		colW = w
	}
	nameW := max(3, colW-6)
	countW := 5
	for i := 0; i < len(cats); i += cols {
		cells := make([]string, 0, cols)
		for j := 0; j < cols && i+j < len(cats); j++ {
			cc := cats[i+j]
			namePlain := padRight(truncatePlain(cc.name, nameW), nameW)
			countPlain := padLeft(truncatePlain(fmt.Sprintf("%d/%d", cc.installed, cc.total), countW), countW)
			nameStyled := styleMuted.Render(namePlain)
			countStyled := styleMuted.Render(countPlain)
			if cc.installed > 0 {
				nameStyled = styleText.Render(namePlain)
				countStyled = styleAccent.Render(countPlain)
			}
			cells = append(cells, nameStyled+" "+countStyled)
		}
		add(strings.Join(cells, "  "))
	}

	add("")
	add(styleTitle.Render("NEEDS A LOOK"))

	// Duplicate installations.
	multi := make([]struct {
		name  string
		count int
	}, 0)
	for _, t := range m.snapshot.Tools {
		if len(t.Installations) > 1 {
			multi = append(multi, struct {
				name  string
				count int
			}{t.Name, len(t.Installations)})
		}
	}
	sort.SliceStable(multi, func(i, j int) bool {
		if multi[i].count != multi[j].count {
			return multi[i].count > multi[j].count
		}
		return multi[i].name < multi[j].name
	})
	var multiParts []string
	for i, mlt := range multi {
		if i == 4 {
			multiParts = append(multiParts, fmt.Sprintf("+%d more", len(multi)-4))
			break
		}
		multiParts = append(multiParts, fmt.Sprintf("%s ×%d", mlt.name, mlt.count))
	}
	if len(multi) > 0 {
		addWrappedStyled(&lines, "● ", fmt.Sprintf("Multiple installations (%d): %s", len(multi), strings.Join(multiParts, ", ")), w, styleText)
	}

	// Stopped services.
	var stopped []string
	for _, t := range m.snapshot.Tools {
		for _, in := range t.Installations {
			if in.ServiceState == model.ServiceStopped {
				stopped = append(stopped, t.Name)
				break
			}
		}
	}
	sort.Strings(stopped)
	if len(stopped) > 0 {
		addWrappedStyled(&lines, "● ", "Service stopped: "+strings.Join(stopped, ", ")+" (see tool details)", w, styleAmber)
	}

	if issues > 0 {
		addWrappedStyled(&lines, "● ", fmt.Sprintf("%d probe warning(s) — see Issues (3)", issues), w, styleAmber)
	}
	if len(multi) == 0 && len(stopped) == 0 && issues == 0 {
		addWrappedStyled(&lines, "● ", "No multiple installations, stopped services, or probe problems detected.", w, styleGreen)
	}
	return lines
}

func (m *Model) boxLines(content []string, innerW int) []string {
	innerW = max(1, innerW)
	rendered := styleBox.Width(innerW).Render(strings.Join(content, "\n"))
	return strings.Split(rendered, "\n")
}

func (m *Model) cardLines(label, number, suffix string, numberStyle lipgloss.Style, outerW int) []string {
	innerW := max(4, outerW-4)
	labelPlain := truncatePlain(strings.ToUpper(label), innerW)
	numPlain := truncatePlain(number, innerW)
	maxSuffix := innerW - lipgloss.Width(numPlain) - 1
	var value string
	if maxSuffix > 0 && suffix != "" {
		value = numberStyle.Render(numPlain) + " " + styleMuted.Render(truncatePlain(suffix, maxSuffix))
	} else {
		value = numberStyle.Render(numPlain)
	}
	content := styleMuted.Render(labelPlain) + "\n" + value
	return strings.Split(styleBox.Width(innerW).Render(content), "\n")
}

// ---------- Tools list ----------

func (m *Model) buildToolsLines(w, h int) []string {
	lines := make([]string, 0, h)
	lines = append(lines, clipANSI(m.toolsControlsLine(), w))

	nameW, verW, methW := toolColumns(w)
	headerPlain := "  " + padRight("TOOL", nameW) + "  " + padRight("VERSION", verW) + "  " + padRight("INSTALLED VIA", methW)
	headerPlain = truncatePlain(headerPlain, w)
	lines = append(lines, styleMuted.Render(headerPlain))

	avail := h - 2
	if avail < 1 {
		return fitContent(lines, h)
	}
	if len(m.filtered) == 0 {
		var msg, hint string
		if m.query != "" || m.category != "" {
			msg = "No tools match the current search or category filter."
			hint = "Press esc to clear filters, / to search again, or f to change category."
		} else if !m.showAll {
			msg = "No catalog tools detected in system or user-global locations."
			hint = "Press a to show the whole catalog, or r to rescan."
		} else {
			msg = "The catalog is empty."
			hint = ""
		}
		lines = append(lines, "")
		for _, l := range wrapPlain(msg, w-2) {
			lines = append(lines, "  "+styleText.Render(l))
		}
		if hint != "" {
			for _, l := range wrapPlain(hint, w-2) {
				lines = append(lines, "  "+styleMuted.Render(l))
			}
		}
		return fitContent(lines, h)
	}

	start := clampInt(m.listOffset, 0, max(0, len(m.filtered)-avail))
	rows := 0
	for i := start; i < len(m.filtered) && rows < avail; i++ {
		t := m.snapshot.Tools[m.filtered[i]]
		lines = append(lines, clipANSI(m.toolRow(t, i == m.cursor, nameW, verW, methW), w))
		rows++
	}
	return fitContent(lines, h)
}

func (m *Model) toolsControlsLine() string {
	search := "—"
	if m.query != "" {
		search = `"` + m.query + `"`
	}
	if m.searchMode {
		search = m.query + "█"
	}
	cat := "all"
	if m.category != "" {
		cat = m.category
	}
	showing := "installed"
	if m.showAll {
		showing = "all catalog"
	}
	plain := fmt.Sprintf("Search: %s   Category: %s   Showing: %s   %d visible", search, cat, showing, len(m.filtered))
	if m.searchMode {
		return styleAmberB.Render("Search: "+search) + styleMuted.Render(fmt.Sprintf("   Category: %s   Showing: %s   %d visible", cat, showing, len(m.filtered)))
	}
	return styleMuted.Render(plain)
}

func toolColumns(w int) (nameW, verW, methW int) {
	usable := max(6, w-6) // cursor (2) + two two-space gaps (4)
	if usable < 30 {
		nameW = max(4, usable*55/100)
		verW = max(3, usable*29/100)
		methW = usable - nameW - verW
		if methW < 0 {
			methW = 0
		}
		return
	}
	nameW = clampInt(usable*28/100, 14, 26)
	verW = clampInt(usable*28/100, 12, 22)
	methW = usable - nameW - verW
	if methW < 8 {
		deficit := 8 - methW
		if nameW-14 >= deficit {
			nameW -= deficit
		} else {
			deficit -= nameW - 14
			nameW = 14
			if verW-12 >= deficit {
				verW -= deficit
			} else {
				verW = 12
			}
		}
		methW = max(0, usable-nameW-verW)
	}
	return
}

func (m *Model) toolRow(t model.Tool, selected bool, nameW, verW, methW int) string {
	cursor := "  "
	nameCell := padRight(truncatePlain(t.Name, nameW), nameW)
	verPlain := truncatePlain(versionSummary(t.Installations), verW)
	verCell := padRight(verPlain, verW)
	methPlain := truncatePlain(managerSummary(t.Installations), methW)
	methCell := padRight(methPlain, methW)

	nameStyled := styleText.Render(nameCell)
	verStyled := styleText.Render(verCell)
	if verPlain == "—" {
		verStyled = styleMuted.Render(verCell)
	}
	methStyled := styleMuted.Render(methCell)
	if selected {
		cursor = styleAccentB.Render("▸ ")
		nameStyled = styleAccentB.Render(nameCell)
		verStyled = styleBold.Render(verCell)
	}
	return cursor + nameStyled + "  " + verStyled + "  " + methStyled
}

func versionSummary(ins []model.Installation) string {
	var out []string
	seen := map[string]bool{}
	for _, in := range ins {
		v := strings.TrimSpace(in.Version)
		if v == "" || seen[v] {
			continue
		}
		seen[v] = true
		out = append(out, v)
	}
	if len(out) == 0 {
		return "—"
	}
	return strings.Join(out, ", ")
}

func managerSummary(ins []model.Installation) string {
	counts := map[string]int{}
	var order []string
	for _, in := range ins {
		name := in.Manager
		if name == "" {
			name = "unknown"
		}
		if counts[name] == 0 {
			order = append(order, name)
		}
		counts[name]++
	}
	sort.Strings(order)
	parts := make([]string, 0, len(order))
	for _, name := range order {
		if counts[name] > 1 {
			parts = append(parts, fmt.Sprintf("%s×%d", name, counts[name]))
		} else {
			parts = append(parts, name)
		}
	}
	return strings.Join(parts, ", ")
}

// ---------- Detail ----------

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

// ---------- Issues ----------

func (m *Model) buildIssueLines() []string {
	w := max(20, m.width)
	var lines []string
	complete, partial, failed, skipped := 0, 0, 0, 0
	for _, r := range m.snapshot.ProbeRuns {
		switch r.Status {
		case model.StatusComplete:
			complete++
		case model.StatusPartial:
			partial++
		case model.StatusFailed:
			failed++
		case model.StatusSkipped:
			skipped++
		}
	}
	lines = append(lines, styleMuted.Render(fmt.Sprintf("%d probes · %d complete · %d partial · %d failed · %d skipped",
		len(m.snapshot.ProbeRuns), complete, partial, failed, skipped)))
	lines = append(lines, "")

	if len(m.snapshot.ProbeRuns) == 0 {
		lines = append(lines, styleMuted.Render("No probe runs were recorded."))
		return lines
	}
	for _, r := range m.snapshot.ProbeRuns {
		bullet, st := statusBadge(r.Status)
		headPlain := bullet + " " + r.Status + "  " + r.Name
		if lipgloss.Width(headPlain) <= w {
			lines = append(lines, st.Render(bullet+" "+r.Status)+"  "+styleBold.Render(r.Name))
		} else {
			for i, l := range wrapPlain(headPlain, w) {
				if i == 0 {
					lines = append(lines, st.Render(l))
				} else {
					lines = append(lines, styleBold.Render(l))
				}
			}
		}
		lines = append(lines, styleMuted.Render("  "+r.ID+" · "+fmt.Sprintf("%d ms", r.DurationMS)))
		if r.Error != "" {
			addWrappedStyled(&lines, "  Error: ", r.Error, w, styleRed)
		}
		for _, note := range r.Notes {
			style := styleMuted
			if r.Status == model.StatusPartial || r.Status == model.StatusFailed {
				style = styleAmber
			}
			addWrappedStyled(&lines, "  • ", note, w, style)
		}
		lines = append(lines, "")
	}
	return lines
}

func statusBadge(status string) (bullet string, st lipgloss.Style) {
	switch status {
	case model.StatusComplete:
		return "●", styleGreen
	case model.StatusPartial:
		return "◐", styleAmber
	case model.StatusFailed:
		return "✗", styleRed
	case model.StatusSkipped:
		return "○", styleMuted
	default:
		return "○", styleMuted
	}
}

// ---------- Layout and text helpers ----------

func addWrappedStyled(lines *[]string, prefix, body string, width int, st lipgloss.Style) {
	width = max(4, width)
	full := prefix + body
	for _, l := range wrapPlain(full, width) {
		*lines = append(*lines, st.Render(l))
	}
}

func wrapPlain(s string, width int) []string {
	width = max(1, width)
	var out []string
	for _, para := range strings.Split(strings.ReplaceAll(s, "\t", "    "), "\n") {
		if para == "" {
			out = append(out, "")
			continue
		}
		var b strings.Builder
		lineW := 0
		for _, r := range para {
			rw := lipgloss.Width(string(r))
			if lineW+rw > width && lineW > 0 {
				out = append(out, b.String())
				b.Reset()
				lineW = 0
			}
			b.WriteRune(r)
			lineW += rw
		}
		if b.Len() > 0 {
			out = append(out, b.String())
		}
	}
	if len(out) == 0 {
		return []string{""}
	}
	return out
}

func truncatePlain(s string, width int) string {
	if width <= 0 {
		return ""
	}
	if lipgloss.Width(s) <= width {
		return s
	}
	if width == 1 {
		return "…"
	}
	var b strings.Builder
	used := 0
	for _, r := range s {
		rw := lipgloss.Width(string(r))
		if used+rw > width-1 {
			break
		}
		b.WriteRune(r)
		used += rw
	}
	return b.String() + "…"
}

func padRight(s string, width int) string {
	if width <= 0 {
		return ""
	}
	s = truncatePlain(s, width)
	if d := width - lipgloss.Width(s); d > 0 {
		return s + strings.Repeat(" ", d)
	}
	return s
}

func padLeft(s string, width int) string {
	if width <= 0 {
		return ""
	}
	s = truncatePlain(s, width)
	if d := width - lipgloss.Width(s); d > 0 {
		return strings.Repeat(" ", d) + s
	}
	return s
}

// clipANSI truncates styled lines without counting ANSI escapes as width.
func clipANSI(s string, width int) string {
	width = max(1, width)
	return lipgloss.NewStyle().MaxWidth(width).Render(s)
}

func fitContent(lines []string, h int) []string {
	h = max(1, h)
	out := make([]string, h)
	for i := 0; i < h && i < len(lines); i++ {
		out[i] = lines[i]
	}
	return out
}

func windowLines(lines []string, offset, h int) []string {
	h = max(1, h)
	maxOff := max(0, len(lines)-h)
	offset = clampInt(offset, 0, maxOff)
	end := min(len(lines), offset+h)
	if offset > len(lines) {
		offset = len(lines)
	}
	return fitContent(append([]string(nil), lines[offset:end]...), h)
}
