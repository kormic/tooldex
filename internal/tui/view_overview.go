package tui

import (
	"fmt"

	"github.com/charmbracelet/lipgloss"
	"sort"
	"strings"

	"tooldex/internal/catalog"
	"tooldex/internal/model"
)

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
	nameWidth := max(3, colW-6)
	countW := 5
	for i := 0; i < len(cats); i += cols {
		cells := make([]string, 0, cols)
		for j := 0; j < cols && i+j < len(cats); j++ {
			cc := cats[i+j]
			namePlain := padRight(truncatePlain(cc.name, nameWidth), nameWidth)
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
