package ui

import (
	"fmt"
	"strings"

	tea "charm.land/bubbletea/v2"

	"github.com/tortoise10h/avo/internal/store"
	"github.com/tortoise10h/avo/internal/template"
)

// Screen identifies the currently active view inside the inline avo TUI.
type Screen int

const (
	// ScreenSearch is the fuzzy command search and preview screen.
	ScreenSearch Screen = iota
	// ScreenForm is the dynamic typed parameter form and live preview screen.
	ScreenForm
	// ScreenConfirm is the pre-execution confirmation preview screen.
	ScreenConfirm
)

// Result holds the final outcome of an inline avo TUI session.
type Result struct {
	Selected        *store.Command
	Input           template.Input
	RenderedCommand string
	Cancelled       bool
}

// Model is the root inline Bubble Tea model for avo.
// AltScreen is intentionally never enabled so the UI renders inline below the prompt.
type Model struct {
	styles    Styles
	width     int
	height    int
	screen    Screen
	search    searchModel
	form      formModel
	confirm   confirmModel
	fileRoot  string
	loadFiles fileLoader
	result    Result
	quitting  bool
}

// NewModel constructs an inline avo Model initialized on the fuzzy search screen
// with the default Avocado palette styles.
func NewModel(commands []store.Command) Model {
	return Model{
		styles:    NewStyles(initialDarkBackground()),
		width:     defaultOuterWidth,
		screen:    ScreenSearch,
		search:    newSearchModel(commands),
		fileRoot:  ".",
		loadFiles: defaultFileLoader,
	}
}

// Run executes the inline Bubble Tea program for commands and returns the final
// selection or cancellation outcome after Bubble Tea exits cleanly.
func Run(commands []store.Command, opts ...tea.ProgramOption) (Result, error) {
	p := tea.NewProgram(NewModel(commands), opts...)
	finalModel, err := p.Run()
	if err != nil {
		return Result{}, fmt.Errorf("run inline TUI: %w", err)
	}

	m, ok := finalModel.(Model)
	if !ok {
		return Result{}, fmt.Errorf("unexpected final model type %T", finalModel)
	}
	return m.Result(), nil
}

// Result returns the selection or cancellation outcome once the session finishes.
func (m Model) Result() Result {
	return m.result
}

// Screen returns the currently active screen.
func (m Model) Screen() Screen {
	return m.screen
}

// Query returns the current search query string.
func (m Model) Query() string {
	return m.search.Query()
}

// Init implements tea.Model.
func (m Model) Init() tea.Cmd {
	return tea.RequestBackgroundColor
}

// Update implements tea.Model.
func (m Model) Update(msg tea.Msg) (tea.Model, tea.Cmd) {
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
		m.search.clampOffset(m.height)
		if m.screen == ScreenForm {
			m.form.clampOffset(m.height)
		}
		return m, nil
	}

	switch m.screen {
	case ScreenSearch:
		selected, withPipe, quit := m.search.Update(msg, m.height)
		if quit {
			m.quitting = true
			m.result = Result{Cancelled: true}
			return m, tea.Quit
		}
		if selected != nil {
			if len(selected.Params) == 0 {
				in := template.NewInput(*selected)
				if selected.Confirm || withPipe {
					m.confirm = newConfirmModel(*selected, in, ScreenSearch)
					if withPipe {
						m.confirm.beginPipeEdit()
						m.confirm.runOnApply = !selected.Confirm
					}
					m.screen = ScreenConfirm
					return m, nil
				}
				rendered := template.Render(*selected, in)
				m.quitting = true
				m.result = Result{
					Selected:        selected,
					Input:           in,
					RenderedCommand: rendered.Command,
				}
				return m, tea.Quit
			}
			m.form = newFormModel(*selected, m.fileRoot, m.loadFiles)
			m.form.pipeEnabled = withPipe
			m.form.clampOffset(m.height)
			m.screen = ScreenForm
			return m, nil
		}

	case ScreenForm:
		switch m.form.Update(msg, m.height) {
		case formActionQuit:
			m.quitting = true
			m.result = Result{Cancelled: true}
			return m, tea.Quit

		case formActionBack:
			m.confirm = confirmModel{}
			m.screen = ScreenSearch
			return m, nil

		case formActionSubmit:
			in, rendered := m.form.RenderResult()
			cmdCopy := m.form.cmd
			if cmdCopy.Confirm {
				if !m.form.pipeEnabled && m.confirm.cmd.ID == cmdCopy.ID && m.confirm.returnTo == ScreenForm {
					in.Suffix = m.confirm.input.Suffix
				}
				m.confirm = newConfirmModel(cmdCopy, in, ScreenForm)
				m.screen = ScreenConfirm
				return m, nil
			}
			m.quitting = true
			m.result = Result{
				Selected:        &cmdCopy,
				Input:           in,
				RenderedCommand: rendered.Command,
			}
			return m, tea.Quit
		}

	case ScreenConfirm:
		switch m.confirm.Update(msg) {
		case confirmActionQuit:
			m.quitting = true
			m.result = Result{Cancelled: true}
			return m, tea.Quit

		case confirmActionBack:
			m.screen = m.confirm.returnTo
			if m.screen == ScreenForm {
				if m.form.pipeEnabled {
					m.form.pipeInput.SetValue(strings.TrimSpace(m.confirm.input.Suffix))
				}
				m.form.clampOffset(m.height)
			}
			return m, nil

		case confirmActionRun:
			in, rendered := m.confirm.RenderResult()
			cmdCopy := m.confirm.cmd
			m.quitting = true
			m.result = Result{
				Selected:        &cmdCopy,
				Input:           in,
				RenderedCommand: rendered.Command,
			}
			return m, tea.Quit
		}
	}

	return m, nil
}

// View implements tea.Model, rendering inline (AltScreen=false).
func (m Model) View() tea.View {
	if m.quitting {
		return tea.NewView("")
	}

	outer := clampOuterWidth(m.width)
	inner := innerWidth(m.styles.Frame, outer)

	var body string
	switch m.screen {
	case ScreenSearch:
		body = m.search.View(m.styles, inner, m.height)
	case ScreenForm:
		body = m.form.View(m.styles, inner, m.height)
	case ScreenConfirm:
		body = m.confirm.View(m.styles, inner)
	}

	box := m.styles.Frame.Width(outer).Render(body)
	return tea.NewView(box + "\n")
}
