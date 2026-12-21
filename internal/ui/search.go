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
	searchPlaceholder    = "search commands..."
)

type searchAction int

const (
	searchActionNone searchAction = iota
	searchActionSelect
	searchActionPipe
	searchActionEdit
	searchActionQuit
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

// updateCommand replaces the command matching updated.ID in place, refreshes
// fuzzy matches, and keeps focus on the updated command when it still matches.
func (m *searchModel) updateCommand(updated store.Command) {
	replaced := false
	for i := range m.commands {
		if m.commands[i].ID == updated.ID {
			m.commands[i] = updated
			replaced = true
			break
		}
	}
	if !replaced {
		m.commands = append(m.commands, updated)
	}
	m.matches = FilterCommands(m.commands, m.input.Value())
	if idx := slices.IndexFunc(m.matches, func(match SearchMatch) bool {
		return match.Command.ID == updated.ID
	}); idx >= 0 {
		m.cursor = idx
	} else if m.cursor >= len(m.matches) {
		m.cursor = max(len(m.matches)-1, 0)
	}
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

func isAltPipeKey(kp tea.KeyPressMsg) bool {
	s := kp.String()
	return s == "alt+|" || s == `alt+shift+\`
}

func isAltEditKey(kp tea.KeyPressMsg) bool {
	return kp.String() == "alt+e"
}

func (m *searchModel) Update(msg tea.Msg, termHeight int) (*store.Command, searchAction) {
	if kp, ok := msg.(tea.KeyPressMsg); ok {
		if isAltPipeKey(kp) {
			if cmd, ok := m.Selected(); ok {
				return &cmd, searchActionPipe
			}
			return nil, searchActionNone
		}
		if isAltEditKey(kp) {
			if cmd, ok := m.Selected(); ok {
				return &cmd, searchActionEdit
			}
			return nil, searchActionNone
		}

		switch kp.String() {
		case "ctrl+c", "esc":
			return nil, searchActionQuit

		case "enter":
			if cmd, ok := m.Selected(); ok {
				return &cmd, searchActionSelect
			}
			return nil, searchActionNone

		case "up", "ctrl+p":
			m.moveCursor(-1, termHeight)
			return nil, searchActionNone

		case "down", "ctrl+n":
			m.moveCursor(1, termHeight)
			return nil, searchActionNone

		case "pgup":
			m.pageCursor(-m.visibleRows(termHeight), termHeight)
			return nil, searchActionNone

		case "pgdown":
			m.pageCursor(m.visibleRows(termHeight), termHeight)
			return nil, searchActionNone
		}
	}

	if _, changed := m.input.HandleMsg(msg, true, true); changed {
		m.refilter()
	}

	return nil, searchActionNone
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
		// Reserve space for frame borders (2), header, top divider, bottom divider,
		// optional description + preview (2-3), blank + help (2).
		avail := termHeight - 11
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

		nameMax := max(inner-2, 1)
		rows := make([]string, 0, end-offset)
		for i := offset; i < end; i++ {
			cmd := m.matches[i].Command
			sel := i == m.cursor

			name := truncatePlain(collapseSingleLine(cmd.Name), nameMax)
			if sel {
				rows = append(rows, s.GreenBold.Render("❯ ")+s.GreenBold.Render(name))
			} else {
				rows = append(rows, "  "+s.Text.Render(name))
			}
		}

		sections = append(sections, strings.Join(rows, "\n"))
		sections = append(sections, dividerLine(s, inner))

		active := m.matches[m.cursor].Command
		if desc := collapseSingleLine(active.Description); desc != "" {
			sections = append(sections, wrapText(s.Muted.Render(desc), inner))
		}
		preview := wrapText(s.Dim.Render("$ ")+highlightTemplate(active, s), inner)
		sections = append(sections, preview)
	}

	help := renderHelp(s, [][2]string{
		{"↑↓", "move"},
		{"↵", "select"},
		{"alt+e", "edit"},
		{"alt+|", "pipe"},
		{"esc", "quit"},
	}, inner)

	sections = append(sections, "", help)
	return strings.Join(sections, "\n")
}
