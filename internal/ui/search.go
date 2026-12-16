package ui

import (
	"fmt"
	"slices"
	"strings"
	"unicode"

	tea "charm.land/bubbletea/v2"
	"charm.land/lipgloss/v2"

	"github.com/tortoise10h/avo/internal/store"
)

const (
	defaultMaxSearchRows = 8
	minSearchRows        = 3
	searchNameMaxWidth   = 20
	searchNameColWidth   = 22
	searchPlaceholder    = "search commands..."
)

type searchModel struct {
	commands    []store.Command
	matches     []SearchMatch
	query       []rune
	queryCursor int
	cursor      int
	offset      int
}

func newSearchModel(commands []store.Command) searchModel {
	copied := slices.Clone(commands)
	m := searchModel{
		commands: copied,
	}
	m.refilter()
	return m
}

func (m searchModel) Query() string {
	return string(m.query)
}

func (m searchModel) MatchCount() int {
	return len(m.matches)
}

func (m searchModel) TotalCount() int {
	return len(m.commands)
}

func (m searchModel) Selected() (store.Command, bool) {
	if len(m.matches) == 0 || m.cursor < 0 || m.cursor >= len(m.matches) {
		return store.Command{}, false
	}
	return m.matches[m.cursor].Command, true
}

func (m *searchModel) Update(msg tea.Msg, termHeight int) (selected *store.Command, quit bool) {
	switch msg := msg.(type) {
	case tea.PasteMsg:
		if sanitized := sanitizeSingleLine(msg.Content); len(sanitized) > 0 {
			m.insertRunes(sanitized)
		}
		return nil, false

	case tea.KeyPressMsg:
		switch msg.String() {
		case "ctrl+c", "esc":
			return nil, true

		case "enter":
			if cmd, ok := m.Selected(); ok {
				return &cmd, false
			}
			return nil, false

		case "up", "ctrl+p":
			m.moveCursor(-1, termHeight)
			return nil, false

		case "down", "ctrl+n":
			m.moveCursor(1, termHeight)
			return nil, false

		case "pgup":
			m.pageCursor(-m.visibleRows(termHeight), termHeight)
			return nil, false

		case "pgdown":
			m.pageCursor(m.visibleRows(termHeight), termHeight)
			return nil, false

		case "left":
			if m.queryCursor > 0 {
				m.queryCursor--
			}
			return nil, false

		case "right":
			if m.queryCursor < len(m.query) {
				m.queryCursor++
			}
			return nil, false

		case "home", "ctrl+a":
			m.queryCursor = 0
			return nil, false

		case "end", "ctrl+e":
			m.queryCursor = len(m.query)
			return nil, false

		case "backspace":
			if m.queryCursor > 0 {
				m.query = slices.Delete(m.query, m.queryCursor-1, m.queryCursor)
				m.queryCursor--
				m.refilter()
			}
			return nil, false

		case "delete":
			if m.queryCursor < len(m.query) {
				m.query = slices.Delete(m.query, m.queryCursor, m.queryCursor+1)
				m.refilter()
			}
			return nil, false

		case "ctrl+u":
			if m.queryCursor > 0 {
				m.query = slices.Delete(m.query, 0, m.queryCursor)
				m.queryCursor = 0
				m.refilter()
			}
			return nil, false

		case "ctrl+w":
			m.deletePrevWord()
			return nil, false

		case "space":
			m.insertRunes([]rune{' '})
			return nil, false
		}

		key := msg.Key()
		if key.Text != "" && key.Mod&(tea.ModCtrl|tea.ModAlt|tea.ModSuper|tea.ModMeta) == 0 {
			if sanitized := sanitizeSingleLine(key.Text); len(sanitized) > 0 {
				m.insertRunes(sanitized)
			}
		}
	}

	return nil, false
}

func (m *searchModel) insertRunes(rs []rune) {
	m.query = slices.Insert(m.query, m.queryCursor, rs...)
	m.queryCursor += len(rs)
	m.refilter()
}

func (m *searchModel) deletePrevWord() {
	if m.queryCursor == 0 {
		return
	}
	end := m.queryCursor
	start := end
	for start > 0 && unicode.IsSpace(m.query[start-1]) {
		start--
	}
	for start > 0 && !unicode.IsSpace(m.query[start-1]) {
		start--
	}
	m.query = slices.Delete(m.query, start, end)
	m.queryCursor = start
	m.refilter()
}

func (m *searchModel) refilter() {
	m.matches = FilterCommands(m.commands, string(m.query))
	m.cursor = 0
	m.offset = 0
}

func (m *searchModel) moveCursor(delta int, termHeight int) {
	n := len(m.matches)
	if n == 0 {
		m.cursor = 0
		m.offset = 0
		return
	}
	m.cursor = (m.cursor + delta%n + n) % n
	m.clampOffset(termHeight)
}

func (m *searchModel) pageCursor(delta int, termHeight int) {
	n := len(m.matches)
	if n == 0 {
		m.cursor = 0
		m.offset = 0
		return
	}
	m.cursor += delta
	if m.cursor < 0 {
		m.cursor = 0
	}
	if m.cursor >= n {
		m.cursor = n - 1
	}
	m.clampOffset(termHeight)
}

func (m searchModel) visibleRows(termHeight int) int {
	limit := defaultMaxSearchRows
	if termHeight > 0 {
		// Reserve space for frame borders (2), header, divider, blank+preview (2-3), blank+help (2).
		avail := termHeight - 10
		if avail < minSearchRows {
			avail = minSearchRows
		}
		if avail < limit {
			limit = avail
		}
	}
	return limit
}

func (m *searchModel) clampOffset(termHeight int) {
	vis := m.visibleRows(termHeight)
	if m.cursor < m.offset {
		m.offset = m.cursor
	}
	if m.cursor >= m.offset+vis {
		m.offset = m.cursor - vis + 1
	}
	maxOffset := len(m.matches) - vis
	if maxOffset < 0 {
		maxOffset = 0
	}
	if m.offset > maxOffset {
		m.offset = maxOffset
	}
	if m.offset < 0 {
		m.offset = 0
	}
}

func (m searchModel) View(s Styles, inner int, termHeight int) string {
	// Counter on right edge: "1/5" when matching, "0/5" or "0/0" when empty.
	var counterText string
	if len(m.matches) > 0 {
		counterText = fmt.Sprintf("%d/%d", m.cursor+1, len(m.matches))
	} else {
		counterText = fmt.Sprintf("0/%d", len(m.commands))
	}

	prefixStyled := s.Brand.Render("avo") + "  " + s.Prompt.Render("❯") + " "
	prefixW := lipgloss.Width(prefixStyled)
	counterW := lipgloss.Width(counterText)

	// Keep at least 1 space gap between query and counter.
	maxInputW := inner - prefixW - counterW - 1
	if maxInputW < 1 {
		maxInputW = 1
	}

	var inputStyled string
	if len(m.query) == 0 {
		inputStyled = s.Dim.Render(truncatePlain(searchPlaceholder, maxInputW))
	} else {
		before, after := windowQuery(m.query, m.queryCursor, maxInputW)
		inputStyled = s.Bright.Render(before) + s.GreenBold.Render("▏") + s.Bright.Render(after)
	}

	header := joinLR(prefixStyled+inputStyled, s.Dim.Render(counterText), inner)

	sections := []string{
		header,
		dividerLine(s, inner),
	}

	switch {
	case len(m.commands) == 0:
		sections = append(sections, "  "+s.Dim.Render(truncatePlain("No saved commands yet.", max(inner-2, 1))))

	case len(m.matches) == 0:
		msg := fmt.Sprintf("No commands matching %q", string(m.query))
		sections = append(sections, "  "+s.Dim.Render(truncatePlain(msg, max(inner-2, 1))))

	default:
		vis := m.visibleRows(termHeight)
		offset := m.offset
		if m.cursor < offset {
			offset = m.cursor
		}
		if m.cursor >= offset+vis {
			offset = m.cursor - vis + 1
		}
		end := offset + vis
		if end > len(m.matches) {
			end = len(m.matches)
		}

		descMax := inner - 2 - searchNameColWidth - 1
		rows := make([]string, 0, end-offset)
		for i := offset; i < end; i++ {
			cmd := m.matches[i].Command
			sel := i == m.cursor

			name := padRight(truncatePlain(cmd.Name, searchNameMaxWidth), searchNameColWidth)
			desc := ""
			if descMax > 0 && cmd.Description != "" {
				desc = truncatePlain(cmd.Description, descMax)
			}

			if sel {
				row := s.GreenBold.Render("❯ ") + s.GreenBold.Render(name)
				if desc != "" {
					row += " " + s.Text.Render(desc)
				}
				rows = append(rows, row)
			} else {
				row := "  " + s.Text.Render(name)
				if desc != "" {
					row += " " + s.Dim.Render(desc)
				}
				rows = append(rows, row)
			}
		}

		sections = append(sections, strings.Join(rows, "\n"))

		active := m.matches[m.cursor].Command
		preview := wrapText(s.Dim.Render("$ ")+highlightTemplate(active, s), inner)
		sections = append(sections, "", preview)
	}

	help := renderHelp(s, [][2]string{
		{"↑↓", "move"},
		{"↵", "select"},
		{"esc", "quit"},
	}, inner)

	sections = append(sections, "", help)
	return strings.Join(sections, "\n")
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
