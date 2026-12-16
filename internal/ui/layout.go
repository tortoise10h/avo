package ui

import (
	"strings"

	"charm.land/lipgloss/v2"
)

const (
	minOuterWidth     = 60
	defaultOuterWidth = 80
)

// clampOuterWidth enforces the STYLE_GUIDE.md minimum floor of 60 columns
// while defaulting to 80 columns before the first tea.WindowSizeMsg arrives.
func clampOuterWidth(w int) int {
	if w <= 0 {
		return defaultOuterWidth
	}
	if w < minOuterWidth {
		return minOuterWidth
	}
	return w
}

// innerWidth computes the usable content width inside Frame's border and padding.
func innerWidth(frame lipgloss.Style, outer int) int {
	w := outer - frame.GetHorizontalFrameSize()
	if w < 1 {
		return 1
	}
	return w
}

// dividerLine renders a single subtle horizontal divider matching inner width.
func dividerLine(s Styles, width int) string {
	if width <= 0 {
		return ""
	}
	return s.Divider.Render(strings.Repeat("─", width))
}

// renderHelp renders a single quiet footer line of keybinding hints within maxWidth.
func renderHelp(s Styles, pairs [][2]string, maxWidth int) string {
	const sep = "   "
	sepW := lipgloss.Width(sep)

	var b strings.Builder
	used := 0
	for _, p := range pairs {
		item := s.Cream.Render(p[0]) + " " + s.Dim.Render(p[1])
		itemW := lipgloss.Width(item)

		need := itemW
		if used > 0 {
			need += sepW
		}
		if maxWidth > 0 && used > 0 && used+need > maxWidth {
			break
		}
		if used > 0 {
			b.WriteString(sep)
		}
		b.WriteString(item)
		used += need
	}
	return b.String()
}

// joinLR aligns left and right strings onto a single line of target width.
// Callers should ensure left and right fit within width; if they do not, a
// single space separates them without negative padding.
func joinLR(left, right string, width int) string {
	lw := lipgloss.Width(left)
	rw := lipgloss.Width(right)
	gap := width - lw - rw
	if gap < 1 {
		return left + " " + right
	}
	return left + strings.Repeat(" ", gap) + right
}

// truncatePlain truncates an unstyled string to at most maxWidth display cells,
// appending an ellipsis ("…") when truncated.
func truncatePlain(str string, maxWidth int) string {
	if maxWidth <= 0 {
		return ""
	}
	if lipgloss.Width(str) <= maxWidth {
		return str
	}
	if maxWidth == 1 {
		return "…"
	}

	limit := maxWidth - 1 // reserve 1 cell for "…"
	var b strings.Builder
	used := 0
	for _, r := range str {
		rw := lipgloss.Width(string(r))
		if used+rw > limit {
			break
		}
		b.WriteRune(r)
		used += rw
	}
	b.WriteRune('…')
	return b.String()
}

// padRight pads str with trailing spaces until its display width reaches width.
func padRight(str string, width int) string {
	w := lipgloss.Width(str)
	if w >= width {
		return str
	}
	return str + strings.Repeat(" ", width-w)
}

// wrapText wraps styled or plain text to width cells while preserving ANSI escapes.
func wrapText(str string, width int) string {
	if width <= 0 {
		return str
	}
	return lipgloss.NewStyle().Width(width).Render(str)
}
