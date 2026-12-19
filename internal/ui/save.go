package ui

import (
	"fmt"
	"strings"

	tea "charm.land/bubbletea/v2"
	"charm.land/lipgloss/v2"

	"github.com/tortoise10h/avo/internal/store"
)

const (
	saveLabelColWidth      = 10
	savePrefixWidth        = 2 + saveLabelColWidth // "❯ " + padded label
	saveCommandPlaceholder = "paste or type a command..."
	saveNamePlaceholder    = "optional"
)

type saveField int

const (
	saveFieldCommand saveField = iota
	saveFieldName
)

// SaveResult holds the final outcome of an inline `avo save` TUI session.
type SaveResult struct {
	Command   string
	Name      string
	Cancelled bool
}

// SaveModel is the minimal inline Bubble Tea model for `avo save`, allowing the
// user to paste/type a raw shell command and an optional display name.
// AltScreen is intentionally never enabled so the UI renders inline below the prompt.
type SaveModel struct {
	styles         Styles
	width          int
	height         int
	focus          saveField
	command        lineInput
	name           lineInput
	missingCommand bool
	result         SaveResult
	quitting       bool
}

// NewSaveModel constructs a minimal inline save TUI focused on the command input.
func NewSaveModel() SaveModel {
	return SaveModel{
		styles: NewStyles(initialDarkBackground()),
		width:  defaultOuterWidth,
		focus:  saveFieldCommand,
	}
}

// RunSave runs the inline `avo save` TUI to completion and returns the captured
// command/name or cancellation state.
func RunSave(opts ...tea.ProgramOption) (SaveResult, error) {
	p := tea.NewProgram(NewSaveModel(), opts...)
	finalModel, err := p.Run()
	if err != nil {
		return SaveResult{}, fmt.Errorf("run inline save TUI: %w", err)
	}

	m, ok := finalModel.(SaveModel)
	if !ok {
		return SaveResult{}, fmt.Errorf("unexpected final model type %T", finalModel)
	}
	return m.Result(), nil
}

// Result returns the captured command/name or cancellation outcome once finished.
func (m SaveModel) Result() SaveResult {
	return m.result
}

// Init implements tea.Model.
func (m SaveModel) Init() tea.Cmd {
	return tea.RequestBackgroundColor
}

// Update implements tea.Model.
func (m SaveModel) Update(msg tea.Msg) (tea.Model, tea.Cmd) {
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
		return m, nil

	case tea.PasteMsg:
		if m.focus == saveFieldCommand {
			normalized := normalizePastedCommand(msg.Content)
			if _, changed := m.command.HandleMsg(tea.PasteMsg{Content: normalized}, true, true); changed {
				m.missingCommand = false
			}
			return m, nil
		}
		m.name.HandleMsg(msg, true, true)
		return m, nil

	case tea.KeyPressMsg:
		switch msg.String() {
		case "ctrl+c", "esc":
			m.quitting = true
			m.result = SaveResult{Cancelled: true}
			return m, tea.Quit

		case "tab", "shift+tab", "up", "down", "ctrl+p", "ctrl+n":
			if m.focus == saveFieldCommand {
				m.focus = saveFieldName
			} else {
				m.focus = saveFieldCommand
			}
			return m, nil

		case "enter":
			cmd := strings.TrimSpace(m.command.Value())
			if cmd == "" {
				m.missingCommand = true
				m.focus = saveFieldCommand
				return m, nil
			}
			m.quitting = true
			m.result = SaveResult{
				Command: cmd,
				Name:    strings.TrimSpace(m.name.Value()),
			}
			return m, tea.Quit
		}

		if m.focus == saveFieldCommand {
			if _, changed := m.command.HandleMsg(msg, true, true); changed {
				m.missingCommand = false
			}
		} else {
			m.name.HandleMsg(msg, true, true)
		}
	}

	return m, nil
}

// View implements tea.Model, rendering inline (AltScreen=false).
func (m SaveModel) View() tea.View {
	if m.quitting {
		return tea.NewView("")
	}

	outer := clampOuterWidth(m.width)
	inner := innerWidth(m.styles.Frame, outer)
	body := m.viewSave(inner)

	box := m.styles.Frame.Width(outer).Render(body)
	return tea.NewView(box + "\n")
}

func (m SaveModel) viewSave(inner int) string {
	s := m.styles
	header := s.Brand.Render("avo") + s.Dim.Render(" / ") + s.Bright.Render("save")

	sections := []string{
		header,
		dividerLine(s, inner),
	}

	trimmedCmd := strings.TrimSpace(m.command.Value())
	if trimmedCmd != "" {
		preview := wrapText(s.Dim.Render("$ ")+highlightRawCommand(trimmedCmd, s), inner)
		sections = append(sections, preview, "")
	}

	ctrlMax := max(inner-savePrefixWidth, 1)

	cmdRow := m.renderFieldRow(
		"command",
		m.focus == saveFieldCommand,
		m.renderCommandControl(s, ctrlMax),
		s,
	)
	nameRow := m.renderFieldRow(
		"name",
		m.focus == saveFieldName,
		m.renderNameControl(trimmedCmd, s, ctrlMax),
		s,
	)

	help := renderHelp(s, [][2]string{
		{"↵", "save"},
		{"↑↓", "field"},
		{"esc", "cancel"},
	}, inner)

	sections = append(sections, cmdRow+"\n"+nameRow, "", help)
	return strings.Join(sections, "\n")
}

func (m SaveModel) renderFieldRow(labelText string, focused bool, control string, s Styles) string {
	ptr := "  "
	labelPad := strings.Repeat(" ", max(saveLabelColWidth-lipgloss.Width(labelText), 0))
	var label string
	if focused {
		ptr = s.GreenBold.Render("❯ ")
		label = s.CreamBold.Render(labelText) + labelPad
	} else {
		label = s.Muted.Render(labelText) + labelPad
	}
	return ptr + label + control
}

func (m SaveModel) renderCommandControl(s Styles, maxWidth int) string {
	if m.focus == saveFieldCommand {
		if m.command.Len() == 0 {
			if m.missingCommand && maxWidth >= 10 {
				return s.GreenBold.Render("▏") + " " + s.Cream.Render("required")
			}
			if maxWidth >= 2 {
				return s.GreenBold.Render("▏") + s.Dim.Render(truncatePlain(saveCommandPlaceholder, maxWidth-1))
			}
			return s.GreenBold.Render("▏")
		}
		return m.command.RenderFocused(s, maxWidth)
	}

	if val := m.command.Value(); val != "" {
		return s.Text.Render(truncatePlain(val, maxWidth))
	}
	return s.Dim.Render(truncatePlain(saveCommandPlaceholder, maxWidth))
}

func (m SaveModel) renderNameControl(trimmedCmd string, s Styles, maxWidth int) string {
	hint := saveNamePlaceholder
	if derived := store.DeriveName(trimmedCmd); derived != "" {
		hint = derived
	}

	if m.focus == saveFieldName {
		if m.name.Len() == 0 {
			if maxWidth >= 2 {
				return s.GreenBold.Render("▏") + s.Dim.Render(truncatePlain(hint, maxWidth-1))
			}
			return s.GreenBold.Render("▏")
		}
		return m.name.RenderFocused(s, maxWidth)
	}

	if val := m.name.Value(); val != "" {
		return s.Text.Render(truncatePlain(val, maxWidth))
	}
	return s.Dim.Render(truncatePlain(hint, maxWidth))
}

// normalizePastedCommand trims outer line breaks and collapses shell
// backslash-newline continuations into single spaces so multi-line snippets
// pasted from docs or terminals stay valid single-line commands.
func normalizePastedCommand(raw string) string {
	s := strings.Trim(raw, "\r\n")
	if s == "" {
		return ""
	}

	var b strings.Builder
	b.Grow(len(s))

	for i := 0; i < len(s); i++ {
		if s[i] == '\\' {
			j := i + 1
			if j < len(s) && s[j] == '\r' {
				j++
			}
			if j < len(s) && s[j] == '\n' {
				j++
				for j < len(s) && (s[j] == ' ' || s[j] == '\t') {
					j++
				}
				if b.Len() > 0 && b.String()[b.Len()-1] != ' ' {
					b.WriteByte(' ')
				}
				i = j - 1
				continue
			}
		}
		b.WriteByte(s[i])
	}

	return b.String()
}
