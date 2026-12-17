package ui

import (
	"slices"
	"strings"
	"unicode"

	tea "charm.land/bubbletea/v2"
	"charm.land/lipgloss/v2"
)

// lineInput manages single-line rune editing with cursor navigation, word
// deletion, paste sanitization, and horizontal windowing for narrow viewports.
type lineInput struct {
	runes  []rune
	cursor int
}

func newLineInput(initial string) lineInput {
	rs := sanitizeSingleLine(initial)
	return lineInput{
		runes:  rs,
		cursor: len(rs),
	}
}

func (in lineInput) Value() string {
	return string(in.runes)
}

func (in lineInput) Len() int {
	return len(in.runes)
}

func (in *lineInput) SetValue(v string) {
	in.runes = sanitizeSingleLine(v)
	in.cursor = len(in.runes)
}

func (in *lineInput) Insert(rs []rune) {
	if len(rs) == 0 {
		return
	}
	in.runes = slices.Insert(in.runes, in.cursor, rs...)
	in.cursor += len(rs)
}

// HandleMsg processes standard single-line editing messages (paste, cursor
// movement, deletions, and printable text). When allowSpace is false, space
// keys are left unhandled so callers (e.g. toggleable fields) can bind space.
// When allowHorizNav is false, left/right arrow keys are left unhandled so
// callers (e.g. combobox option cycling) can bind left/right.
func (in *lineInput) HandleMsg(msg tea.Msg, allowSpace bool, allowHorizNav bool) (handled bool, changed bool) {
	switch msg := msg.(type) {
	case tea.PasteMsg:
		if sanitized := sanitizeSingleLine(msg.Content); len(sanitized) > 0 {
			in.Insert(sanitized)
			return true, true
		}
		return true, false

	case tea.KeyPressMsg:
		switch msg.String() {
		case "left":
			if !allowHorizNav {
				return false, false
			}
			if in.cursor > 0 {
				in.cursor--
			}
			return true, false

		case "right":
			if !allowHorizNav {
				return false, false
			}
			if in.cursor < len(in.runes) {
				in.cursor++
			}
			return true, false

		case "home", "ctrl+a":
			in.cursor = 0
			return true, false

		case "end", "ctrl+e":
			in.cursor = len(in.runes)
			return true, false

		case "backspace":
			if in.cursor > 0 {
				in.runes = slices.Delete(in.runes, in.cursor-1, in.cursor)
				in.cursor--
				return true, true
			}
			return true, false

		case "delete":
			if in.cursor < len(in.runes) {
				in.runes = slices.Delete(in.runes, in.cursor, in.cursor+1)
				return true, true
			}
			return true, false

		case "ctrl+u":
			if in.cursor > 0 {
				in.runes = slices.Delete(in.runes, 0, in.cursor)
				in.cursor = 0
				return true, true
			}
			return true, false

		case "ctrl+w":
			return true, in.deletePrevWord()

		case "space":
			if !allowSpace {
				return false, false
			}
			in.Insert([]rune{' '})
			return true, true
		}

		key := msg.Key()
		if key.Text != "" && key.Mod&(tea.ModCtrl|tea.ModAlt|tea.ModSuper|tea.ModMeta) == 0 {
			if !allowSpace && key.Text == " " {
				return false, false
			}
			if sanitized := sanitizeSingleLine(key.Text); len(sanitized) > 0 {
				in.Insert(sanitized)
				return true, true
			}
		}
	}

	return false, false
}

func (in *lineInput) deletePrevWord() bool {
	if in.cursor == 0 {
		return false
	}
	end := in.cursor
	start := end
	for start > 0 && unicode.IsSpace(in.runes[start-1]) {
		start--
	}
	for start > 0 && !unicode.IsSpace(in.runes[start-1]) {
		start--
	}
	in.runes = slices.Delete(in.runes, start, end)
	in.cursor = start
	return true
}

// RenderFocused renders the windowed input value with the green vertical cursor
// guaranteed to fit within maxWidth display cells.
func (in lineInput) RenderFocused(s Styles, maxWidth int) string {
	before, after := windowQuery(in.runes, in.cursor, maxWidth)
	return s.Bright.Render(before) + s.GreenBold.Render("▏") + s.Bright.Render(after)
}

// windowQuery returns the visible before-cursor and after-cursor slices of query
// so that displayWidth(before) + 1 (cursor) + displayWidth(after) <= maxWidth.
func windowQuery(query []rune, cursor int, maxWidth int) (string, string) {
	if cursor < 0 {
		cursor = 0
	}
	if cursor > len(query) {
		cursor = len(query)
	}
	budget := maxWidth - 1 // reserve 1 cell for cursor "▏"
	if budget <= 0 {
		return "", ""
	}

	widths := make([]int, len(query))
	totalW := 0
	for i, r := range query {
		w := lipgloss.Width(string(r))
		widths[i] = w
		totalW += w
	}
	if totalW <= budget {
		return string(query[:cursor]), string(query[cursor:])
	}

	// Keep cursor visible: pack as many runes before cursor as fit, then fill after.
	start := cursor
	usedBefore := 0
	for start > 0 && usedBefore+widths[start-1] <= budget {
		start--
		usedBefore += widths[start]
	}

	end := cursor
	usedAfter := 0
	for end < len(query) && usedBefore+usedAfter+widths[end] <= budget {
		usedAfter += widths[end]
		end++
	}

	return string(query[start:cursor]), string(query[cursor:end])
}

func sanitizeSingleLine(s string) []rune {
	var out []rune
	for _, r := range s {
		switch {
		case r == '\n' || r == '\r' || r == '\t':
			out = append(out, ' ')
		case unicode.IsControl(r):
			continue
		default:
			out = append(out, r)
		}
	}
	return out
}

// hasPrintableNonSpaceText reports whether a KeyPressMsg carries printable
// non-space text (used to auto-enable disabled optional text/combobox/file fields).
func hasPrintableNonSpaceText(msg tea.KeyPressMsg) bool {
	if msg.String() == "space" {
		return false
	}
	key := msg.Key()
	if key.Text == "" || key.Mod&(tea.ModCtrl|tea.ModAlt|tea.ModSuper|tea.ModMeta) != 0 {
		return false
	}
	return strings.TrimSpace(key.Text) != ""
}
