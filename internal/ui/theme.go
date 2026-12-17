// Package ui implements the inline Bubble Tea v2 TUI for avo using the Avocado palette.
package ui

import "charm.land/lipgloss/v2"

// Avocado palette tokens defined in STYLE_GUIDE.md.
var (
	ColorGreen     = lipgloss.Color("#83C092") // Primary avocado green
	ColorGreenDark = lipgloss.Color("#151C18") // Ink on green accent
	ColorCream     = lipgloss.Color("#E8D4A2") // Secondary creamy avocado
	ColorCreamDark = lipgloss.Color("#1A160E") // Ink on cream accent
	ColorBorder    = lipgloss.Color("#3A4740") // Subtle moss divider
	ColorBright    = lipgloss.Color("#F2EFE6") // Emphasized text
	ColorText      = lipgloss.Color("#D9D5C9") // Default readable body text
	ColorMuted     = lipgloss.Color("#7F8F84") // Secondary text
	ColorDim       = lipgloss.Color("#5A685F") // Quiet hints & dividers
)

// Styles holds the shared Lipgloss v2 styles for all avo TUI screens.
type Styles struct {
	Frame       lipgloss.Style
	Brand       lipgloss.Style
	Divider     lipgloss.Style
	Prompt      lipgloss.Style
	Bright      lipgloss.Style
	Text        lipgloss.Style
	Muted       lipgloss.Style
	Dim         lipgloss.Style
	Green       lipgloss.Style
	GreenBold   lipgloss.Style
	Cream       lipgloss.Style
	CreamBold   lipgloss.Style
	OptActive   lipgloss.Style
	OptInactive lipgloss.Style
	TokActive   lipgloss.Style
	ChipCursor  lipgloss.Style
}

// DefaultStyles constructs the Avocado theme styles without opaque background fills.
func DefaultStyles() Styles {
	return Styles{
		Frame: lipgloss.NewStyle().
			Border(lipgloss.RoundedBorder()).
			BorderForeground(ColorGreen).
			Padding(0, 2),

		Brand: lipgloss.NewStyle().
			Foreground(ColorGreen).
			Bold(true),

		Divider: lipgloss.NewStyle().
			Foreground(ColorBorder),

		Prompt: lipgloss.NewStyle().
			Foreground(ColorGreen).
			Bold(true),

		Bright: lipgloss.NewStyle().
			Foreground(ColorBright).
			Bold(true),

		Text: lipgloss.NewStyle().
			Foreground(ColorText),

		Muted: lipgloss.NewStyle().
			Foreground(ColorMuted),

		Dim: lipgloss.NewStyle().
			Foreground(ColorDim),

		Green: lipgloss.NewStyle().
			Foreground(ColorGreen),

		GreenBold: lipgloss.NewStyle().
			Foreground(ColorGreen).
			Bold(true),

		Cream: lipgloss.NewStyle().
			Foreground(ColorCream),

		CreamBold: lipgloss.NewStyle().
			Foreground(ColorCream).
			Bold(true),

		OptActive: lipgloss.NewStyle().
			Background(ColorGreen).
			Foreground(ColorGreenDark).
			Bold(true).
			Padding(0, 1),

		OptInactive: lipgloss.NewStyle().
			Foreground(ColorMuted).
			Padding(0, 1),

		TokActive: lipgloss.NewStyle().
			Background(ColorCream).
			Foreground(ColorCreamDark).
			Bold(true),

		ChipCursor: lipgloss.NewStyle().
			Background(ColorGreen).
			Foreground(ColorGreenDark).
			Bold(true).
			Padding(0, 1),
	}
}

// FormatCommandEcho styles the single-line command echo printed to stderr
// before command execution using quiet Avocado tones (dim "$ " + muted text).
func FormatCommandEcho(command string) string {
	s := DefaultStyles()
	return s.Dim.Render("$ ") + s.Muted.Render(command)
}
