package ui

import (
	"fmt"
	"slices"
	"strings"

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
	commands []store.Command
	matches  []SearchMatch
	input    lineInput
	cursor   int
	offset   int
}

func newSearchModel(commands []store.Command) searchModel {
	copied := slices.Clone(commands)
	sortCommandsByLastRun(copied)
	m := searchModel{
		commands: copied,
	}
	m.refilter()
	return m
}

// sortCommandsByLastRun stably orders commands so those with a non-zero
// LastRunAt appear first (most recent first), while never-run commands preserve
// their original order from commands.json.
func sortCommandsByLastRun(commands []store.Command) {
	slices.SortStableFunc(commands, func(a, b store.Command) int {
		aZero := a.LastRunAt.IsZero()
		bZero := b.LastRunAt.IsZero()
		switch {
		case aZero && bZero:
			return 0
		case aZero:
			return 1
		case bZero:
			return -1
		case a.LastRunAt.After(b.LastRunAt):
			return -1
		case b.LastRunAt.After(a.LastRunAt):
			return 1
		default:
			return 0
		}
	})
}

func (m searchModel) Query() string {
	return m.input.Value()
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
	if kp, ok := msg.(tea.KeyPressMsg); ok {
		switch kp.String() {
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
		}
	}

	if _, changed := m.input.HandleMsg(msg, true, true); changed {
		m.refilter()
	}

	return nil, false
}

func (m *searchModel) refilter() {
	m.matches = FilterCommands(m.commands, m.input.Value())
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
	if m.input.Len() == 0 {
		inputStyled = s.Dim.Render(truncatePlain(searchPlaceholder, maxInputW))
	} else {
		inputStyled = m.input.RenderFocused(s, maxInputW)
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
		msg := fmt.Sprintf("No commands matching %q", m.input.Value())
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
