package tui

import (
	"github.com/charmbracelet/lipgloss"
	"strings"
)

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
