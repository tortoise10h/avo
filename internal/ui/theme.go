// Package ui implements the inline Bubble Tea v2 TUI for avo using the Avocado palette.
package ui

import (
	"os"
	"strconv"
	"strings"
	"sync/atomic"

	"charm.land/lipgloss/v2"
)

// Avocado dark palette tokens defined in STYLE_GUIDE.md.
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

// Avocado light palette tokens for light-background terminals.
var (
	ColorLightGreen    = lipgloss.Color("#3B7A50") // Rich avocado green on light bg
	ColorLightGreenInk = lipgloss.Color("#F7FAF7") // Ink on green accent fill
	ColorLightCream    = lipgloss.Color("#9A6B16") // Warm ochre accent on light bg
	ColorLightTokBG    = lipgloss.Color("#EFE0B6") // Soft cream highlight for focused preview token
	ColorLightTokInk   = lipgloss.Color("#2A2112") // Ink on cream preview highlight
	ColorLightBorder   = lipgloss.Color("#C8D1CA") // Subtle light moss divider
	ColorLightBright   = lipgloss.Color("#1A221D") // Deep ink-charcoal emphasized text
	ColorLightText     = lipgloss.Color("#2E3832") // Readable dark slate-moss body text
	ColorLightMuted    = lipgloss.Color("#5E6E64") // Secondary sage text (descriptions, flags)
	ColorLightDim      = lipgloss.Color("#8C9A91") // Quiet sage-gray hints & placeholders
)

var detectedBGState atomic.Int32 // 0 = unknown, 1 = dark, 2 = light

func setDetectedDarkBackground(isDark bool) {
	if isDark {
		detectedBGState.Store(1)
	} else {
		detectedBGState.Store(2)
	}
}

func initialDarkBackground() bool {
	switch detectedBGState.Load() {
	case 1:
		return true
	case 2:
		return false
	default:
		return darkBackgroundFromEnv(os.Getenv("COLORFGBG"))
	}
}

func darkBackgroundFromEnv(colorfgbg string) bool {
	s := strings.TrimSpace(colorfgbg)
	if s == "" {
		return true
	}
	parts := strings.Split(s, ";")
	bg, err := strconv.Atoi(strings.TrimSpace(parts[len(parts)-1]))
	if err != nil {
		return true
	}
	// Standard ANSI 16-color background indices: 0-6 and 8 are dark; 7 and 9-15 are light.
	return bg < 7 || bg == 8
}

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

// DefaultStyles constructs the dark Avocado theme styles without opaque background fills.
func DefaultStyles() Styles {
	return NewStyles(true)
}

// NewStyles constructs the Avocado theme styles adapted for either a dark or
// light terminal background without opaque frame background fills.
func NewStyles(hasDarkBG bool) Styles {
	ld := lipgloss.LightDark(hasDarkBG)

	green := ld(ColorLightGreen, ColorGreen)
	greenInk := ld(ColorLightGreenInk, ColorGreenDark)
	cream := ld(ColorLightCream, ColorCream)
	tokBG := ld(ColorLightTokBG, ColorCream)
	tokInk := ld(ColorLightTokInk, ColorCreamDark)
	border := ld(ColorLightBorder, ColorBorder)
	bright := ld(ColorLightBright, ColorBright)
	text := ld(ColorLightText, ColorText)
	muted := ld(ColorLightMuted, ColorMuted)
	dim := ld(ColorLightDim, ColorDim)

	return Styles{
		Frame: lipgloss.NewStyle().
			Border(lipgloss.RoundedBorder()).
			BorderForeground(green).
			Padding(0, 2),

		Brand: lipgloss.NewStyle().
			Foreground(green).
			Bold(true),

		Divider: lipgloss.NewStyle().
			Foreground(border),

		Prompt: lipgloss.NewStyle().
			Foreground(green).
			Bold(true),

		Bright: lipgloss.NewStyle().
			Foreground(bright).
			Bold(true),

		Text: lipgloss.NewStyle().
			Foreground(text),

		Muted: lipgloss.NewStyle().
			Foreground(muted),

		Dim: lipgloss.NewStyle().
			Foreground(dim),

		Green: lipgloss.NewStyle().
			Foreground(green),

		GreenBold: lipgloss.NewStyle().
			Foreground(green).
			Bold(true),

		Cream: lipgloss.NewStyle().
			Foreground(cream),

		CreamBold: lipgloss.NewStyle().
			Foreground(cream).
			Bold(true),

		OptActive: lipgloss.NewStyle().
			Background(green).
			Foreground(greenInk).
			Bold(true).
			Padding(0, 1),

		OptInactive: lipgloss.NewStyle().
			Foreground(muted).
			Padding(0, 1),

		TokActive: lipgloss.NewStyle().
			Background(tokBG).
			Foreground(tokInk).
			Bold(true),

		ChipCursor: lipgloss.NewStyle().
			Background(green).
			Foreground(greenInk).
			Bold(true).
			Padding(0, 1),
	}
}

// FormatCommandEcho styles the single-line command echo printed to stderr
// before command execution using quiet Avocado tones (dim "$ " + muted text)
// adapted to the detected terminal background.
func FormatCommandEcho(command string) string {
	s := NewStyles(initialDarkBackground())
	return s.Dim.Render("$ ") + s.Muted.Render(command)
}
