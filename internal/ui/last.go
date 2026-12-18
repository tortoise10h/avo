package ui

import (
	"fmt"
	"slices"
	"strings"
	"time"

	tea "charm.land/bubbletea/v2"
	"charm.land/lipgloss/v2"

	"github.com/tortoise10h/avo/internal/history"
)

const (
	defaultMaxLastRows = 10
	minLastRows        = 3
	lastAgeColWidth    = 5
)

// LastScreen identifies the active view inside the inline `avo last` TUI.
type LastScreen int

const (
	// LastScreenSelect lists recently executed commands for inline selection.
	LastScreenSelect LastScreen = iota
	// LastScreenConfirm previews a single history command before execution.
	LastScreenConfirm
)

// LastResult holds the outcome of an inline `avo last` TUI session.
type LastResult struct {
	Selected  *history.Entry
	Cancelled bool
}

// LastModel is the inline Bubble Tea model for `avo last <N>` and `avo last --confirm`.
// AltScreen is intentionally never enabled so the UI renders inline below the prompt.
type LastModel struct {
	styles            Styles
	width             int
	height            int
	screen            LastScreen
	entries           []history.Entry
	cursor            int
	offset            int
	confirm           bool
	confirmStandalone bool
	now               func() time.Time
	result            LastResult
	quitting          bool
}

// NewLastModel constructs an inline selector model for the given recent history entries.
// When confirm is true, selecting an entry opens a pre-execution confirmation preview.
func NewLastModel(entries []history.Entry, confirm bool) LastModel {
	return LastModel{
		styles:  NewStyles(initialDarkBackground()),
		width:   defaultOuterWidth,
		screen:  LastScreenSelect,
		entries: slices.Clone(entries),
		confirm: confirm,
		now:     time.Now,
	}
}

// NewLastConfirmModel constructs an inline confirmation preview model for a
// single history entry (used by `avo last --confirm`).
func NewLastConfirmModel(entry history.Entry) LastModel {
	return LastModel{
		styles:            NewStyles(initialDarkBackground()),
		width:             defaultOuterWidth,
		screen:            LastScreenConfirm,
		entries:           []history.Entry{entry},
		confirm:           true,
		confirmStandalone: true,
		now:               time.Now,
	}
}

// RunLast executes the inline selector Bubble Tea program for recent history entries.
func RunLast(entries []history.Entry, confirm bool, opts ...tea.ProgramOption) (LastResult, error) {
	return runLastProgram(NewLastModel(entries, confirm), opts...)
}

// RunLastConfirm executes the inline confirmation preview Bubble Tea program
// for a single history entry.
func RunLastConfirm(entry history.Entry, opts ...tea.ProgramOption) (LastResult, error) {
	return runLastProgram(NewLastConfirmModel(entry), opts...)
}

func runLastProgram(model LastModel, opts ...tea.ProgramOption) (LastResult, error) {
	p := tea.NewProgram(model, opts...)
	finalModel, err := p.Run()
	if err != nil {
		return LastResult{}, fmt.Errorf("run inline last TUI: %w", err)
	}

	m, ok := finalModel.(LastModel)
	if !ok {
		return LastResult{}, fmt.Errorf("unexpected final model type %T", finalModel)
	}
	return m.Result(), nil
}

// Result returns the selection or cancellation outcome once the session finishes.
func (m LastModel) Result() LastResult {
	return m.result
}

// Screen returns the currently active screen.
func (m LastModel) Screen() LastScreen {
	return m.screen
}

// Init implements tea.Model.
func (m LastModel) Init() tea.Cmd {
	return tea.RequestBackgroundColor
}

// Update implements tea.Model.
func (m LastModel) Update(msg tea.Msg) (tea.Model, tea.Cmd) {
	switch msg := msg.(type) {
	case tea.BackgroundColorMsg:
		isDark := msg.IsDark()
		setDetectedDarkBackground(isDark)
		m.styles = NewStyles(isDark)
		return m, nil

	case tea.WindowSizeMsg:
		if msg.Width > 0 {
			m.width = msg.Width
		}
		if msg.Height > 0 {
			m.height = msg.Height
		}
		m.clampOffset()
		return m, nil

	case tea.KeyPressMsg:
		switch m.screen {
		case LastScreenSelect:
			return m.updateSelect(msg)
		case LastScreenConfirm:
			return m.updateConfirm(msg)
		}
	}

	return m, nil
}

func (m LastModel) updateSelect(kp tea.KeyPressMsg) (tea.Model, tea.Cmd) {
	switch kp.String() {
	case "ctrl+c", "esc", "q":
		m.quitting = true
		m.result = LastResult{Cancelled: true}
		return m, tea.Quit

	case "up", "k", "ctrl+p":
		m.moveCursor(-1)
		return m, nil

	case "down", "j", "ctrl+n":
		m.moveCursor(1)
		return m, nil

	case "pgup":
		m.pageCursor(-m.visibleRows())
		return m, nil

	case "pgdown":
		m.pageCursor(m.visibleRows())
		return m, nil

	case "enter":
		entry, ok := m.selectedEntry()
		if !ok {
			return m, nil
		}
		if m.confirm {
			m.screen = LastScreenConfirm
			return m, nil
		}
		m.quitting = true
		m.result = LastResult{Selected: &entry}
		return m, tea.Quit
	}

	return m, nil
}

func (m LastModel) updateConfirm(kp tea.KeyPressMsg) (tea.Model, tea.Cmd) {
	switch kp.String() {
	case "ctrl+c", "q":
		m.quitting = true
		m.result = LastResult{Cancelled: true}
		return m, tea.Quit

	case "esc":
		if m.confirmStandalone {
			m.quitting = true
			m.result = LastResult{Cancelled: true}
			return m, tea.Quit
		}
		m.screen = LastScreenSelect
		m.clampOffset()
		return m, nil

	case "enter":
		entry, ok := m.selectedEntry()
		if !ok {
			m.quitting = true
			m.result = LastResult{Cancelled: true}
			return m, tea.Quit
		}
		m.quitting = true
		m.result = LastResult{Selected: &entry}
		return m, tea.Quit
	}

	return m, nil
}

func (m LastModel) selectedEntry() (history.Entry, bool) {
	if len(m.entries) == 0 || m.cursor < 0 || m.cursor >= len(m.entries) {
		return history.Entry{}, false
	}
	return m.entries[m.cursor], true
}

func (m *LastModel) moveCursor(delta int) {
	n := len(m.entries)
	if n == 0 {
		m.cursor = 0
		m.offset = 0
		return
	}
	m.cursor = (m.cursor + delta%n + n) % n
	m.clampOffset()
}

func (m *LastModel) pageCursor(delta int) {
	n := len(m.entries)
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
	m.clampOffset()
}

func (m LastModel) visibleRows() int {
	limit := defaultMaxLastRows
	if m.height > 0 {
		// Reserve space for frame borders (2), header, divider, blank+help (2).
		avail := m.height - 6
		if avail < minLastRows {
			avail = minLastRows
		}
		if avail < limit {
			limit = avail
		}
	}
	return limit
}

func (m *LastModel) clampOffset() {
	vis := m.visibleRows()
	if m.cursor < m.offset {
		m.offset = m.cursor
	}
	if m.cursor >= m.offset+vis {
		m.offset = m.cursor - vis + 1
	}
	maxOffset := len(m.entries) - vis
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

// View implements tea.Model, rendering inline (AltScreen=false).
func (m LastModel) View() tea.View {
	if m.quitting {
		return tea.NewView("")
	}

	outer := clampOuterWidth(m.width)
	inner := innerWidth(m.styles.Frame, outer)

	var body string
	switch m.screen {
	case LastScreenSelect:
		body = m.viewSelect(inner)
	case LastScreenConfirm:
		body = m.viewConfirm(inner)
	}

	box := m.styles.Frame.Width(outer).Render(body)
	return tea.NewView(box + "\n")
}

func (m LastModel) viewSelect(inner int) string {
	s := m.styles
	header := s.Brand.Render("avo") + s.Dim.Render(" / ") + s.Bright.Render("last")

	clock := m.now
	if clock == nil {
		clock = time.Now
	}
	now := clock()

	sections := []string{
		header,
		dividerLine(s, inner),
	}

	if len(m.entries) == 0 {
		sections = append(sections, "  "+s.Dim.Render(truncatePlain("No recent runs yet.", max(inner-2, 1))))
	} else {
		vis := m.visibleRows()
		offset := m.offset
		if m.cursor < offset {
			offset = m.cursor
		}
		if m.cursor >= offset+vis {
			offset = m.cursor - vis + 1
		}
		end := offset + vis
		if end > len(m.entries) {
			end = len(m.entries)
		}

		rows := make([]string, 0, end-offset)
		for i := offset; i < end; i++ {
			entry := m.entries[i]
			sel := i == m.cursor

			age := padRight(formatRelativeAge(now.Sub(entry.RanAt)), lastAgeColWidth)
			ageW := lipgloss.Width(age)
			cmdMax := inner - 2 - ageW - 1
			cmd := truncatePlain(collapseSingleLine(entry.Command), cmdMax)

			if sel {
				rows = append(rows, s.GreenBold.Render("❯ ")+s.Cream.Render(age)+" "+s.Bright.Render(cmd))
			} else {
				rows = append(rows, "  "+s.Dim.Render(age)+" "+s.Muted.Render(cmd))
			}
		}
		sections = append(sections, strings.Join(rows, "\n"))
	}

	enterLabel := "run"
	if m.confirm {
		enterLabel = "confirm"
	}
	help := renderHelp(s, [][2]string{
		{"↑↓", "select"},
		{"↵", enterLabel},
		{"esc", "quit"},
	}, inner)

	sections = append(sections, "", help)
	return strings.Join(sections, "\n")
}

func (m LastModel) viewConfirm(inner int) string {
	s := m.styles
	header := s.Brand.Render("avo") + s.Dim.Render(" / ") + s.CreamBold.Render("confirm")

	entry, _ := m.selectedEntry()
	cmdPreview := wrapText(s.Dim.Render("$ ")+highlightRawCommand(entry.Command, s), inner)

	escLabel := "back"
	if m.confirmStandalone {
		escLabel = "quit"
	}
	help := renderHelp(s, [][2]string{
		{"↵", "run"},
		{"esc", escLabel},
	}, inner)

	return strings.Join([]string{
		header,
		dividerLine(s, inner),
		cmdPreview,
		"",
		help,
	}, "\n")
}

func formatRelativeAge(d time.Duration) string {
	if d < time.Second {
		return "now"
	}
	if d < time.Minute {
		return fmt.Sprintf("%ds", int(d/time.Second))
	}
	if d < time.Hour {
		return fmt.Sprintf("%dm", int(d/time.Minute))
	}
	if d < 24*time.Hour {
		return fmt.Sprintf("%dh", int(d/time.Hour))
	}
	days := int(d / (24 * time.Hour))
	if days < 365 {
		return fmt.Sprintf("%dd", days)
	}
	return fmt.Sprintf("%dy", days/365)
}

func collapseSingleLine(s string) string {
	return strings.Join(strings.Fields(s), " ")
}
