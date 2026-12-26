package tui

import (
	"fmt"
	"sort"
	"strings"

	"tooldex/internal/model"
)

func (m *Model) buildToolsLines(w, h int) []string {
	lines := make([]string, 0, h)
	lines = append(lines, clipANSI(m.toolsControlsLine(), w))

	nameWidth, versionWidth, managerWidth := toolColumns(w)
	headerPlain := "  " + padRight("TOOL", nameWidth) + "  " + padRight("VERSION", versionWidth) + "  " + padRight("INSTALLED VIA", managerWidth)
	headerPlain = truncatePlain(headerPlain, w)
	lines = append(lines, styleMuted.Render(headerPlain))

	avail := h - 2
	if avail < 1 {
		return fitContent(lines, h)
	}
	if len(m.filteredIndices) == 0 {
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

	start := clampInt(m.listOffset, 0, max(0, len(m.filteredIndices)-avail))
	rows := 0
	for i := start; i < len(m.filteredIndices) && rows < avail; i++ {
		t := m.snapshot.Tools[m.filteredIndices[i]]
		lines = append(lines, clipANSI(m.toolRow(t, i == m.cursor, nameWidth, versionWidth, managerWidth), w))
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
	plain := fmt.Sprintf("Search: %s   Category: %s   Showing: %s   %d visible", search, cat, showing, len(m.filteredIndices))
	if m.searchMode {
		return styleAmberB.Render("Search: "+search) + styleMuted.Render(fmt.Sprintf("   Category: %s   Showing: %s   %d visible", cat, showing, len(m.filteredIndices)))
	}
	return styleMuted.Render(plain)
}

func toolColumns(w int) (nameWidth, versionWidth, managerWidth int) {
	usable := max(6, w-6) // cursor (2) + two two-space gaps (4)
	if usable < 30 {
		nameWidth = max(4, usable*55/100)
		versionWidth = max(3, usable*29/100)
		managerWidth = usable - nameWidth - versionWidth
		if managerWidth < 0 {
			managerWidth = 0
		}
		return
	}
	nameWidth = clampInt(usable*28/100, 14, 26)
	versionWidth = clampInt(usable*28/100, 12, 22)
	managerWidth = usable - nameWidth - versionWidth
	if managerWidth < 8 {
		deficit := 8 - managerWidth
		if nameWidth-14 >= deficit {
			nameWidth -= deficit
		} else {
			deficit -= nameWidth - 14
			nameWidth = 14
			if versionWidth-12 >= deficit {
				versionWidth -= deficit
			} else {
				versionWidth = 12
			}
		}
		managerWidth = max(0, usable-nameWidth-versionWidth)
	}
	return
}

func (m *Model) toolRow(t model.Tool, selected bool, nameWidth, versionWidth, managerWidth int) string {
	cursor := "  "
	nameCell := padRight(truncatePlain(t.Name, nameWidth), nameWidth)
	verPlain := truncatePlain(versionSummary(t.Installations), versionWidth)
	verCell := padRight(verPlain, versionWidth)
	managerPlain := truncatePlain(managerSummary(t.Installations), managerWidth)
	managerCell := padRight(managerPlain, managerWidth)

	nameStyled := styleText.Render(nameCell)
	verStyled := styleText.Render(verCell)
	if verPlain == "—" {
		verStyled = styleMuted.Render(verCell)
	}
	managerStyled := styleMuted.Render(managerCell)
	if selected {
		cursor = styleAccentB.Render("▸ ")
		nameStyled = styleAccentB.Render(nameCell)
		verStyled = styleBold.Render(verCell)
	}
	return cursor + nameStyled + "  " + verStyled + "  " + managerStyled
}

func versionSummary(installations []model.Installation) string {
	var out []string
	seen := map[string]bool{}
	for _, in := range installations {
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

func managerSummary(installations []model.Installation) string {
	counts := map[string]int{}
	var order []string
	for _, in := range installations {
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
