package tui

import (
	"fmt"

	"github.com/charmbracelet/lipgloss"

	"tooldex/internal/model"
)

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
