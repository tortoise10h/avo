package ui

import (
	"maps"
	"strings"

	tea "charm.land/bubbletea/v2"

	"github.com/tortoise10h/avo/internal/store"
	"github.com/tortoise10h/avo/internal/template"
)

const (
	pipePrefix      = "+ pipe  "
	pipePlaceholder = "e.g. | jq ., --dry-run"
)

type confirmAction int

const (
	confirmActionNone confirmAction = iota
	confirmActionRun
	confirmActionBack
	confirmActionQuit
)

type confirmModel struct {
	cmd         store.Command
	input       template.Input
	returnTo    Screen
	pipe        lineInput
	editing     bool
	runOnApply  bool
	savedSuffix string
}

func newConfirmModel(cmd store.Command, input template.Input, returnTo Screen) confirmModel {
	cloned := template.Input{
		Suffix: input.Suffix,
	}
	if input.Values != nil {
		cloned.Values = maps.Clone(input.Values)
	}
	if input.Enabled != nil {
		cloned.Enabled = maps.Clone(input.Enabled)
	}

	return confirmModel{
		cmd:      cmd,
		input:    cloned,
		returnTo: returnTo,
		pipe:     newLineInput(cloned.Suffix),
	}
}

func (m confirmModel) RenderResult() (template.Input, template.Result) {
	return m.input, template.Render(m.cmd, m.input)
}

func (m *confirmModel) beginPipeEdit() {
	m.savedSuffix = m.pipe.Value()
	m.editing = true
}

func (m *confirmModel) Update(msg tea.Msg) confirmAction {
	if m.editing {
		if kp, ok := msg.(tea.KeyPressMsg); ok {
			switch kp.String() {
			case "ctrl+c":
				return confirmActionQuit
			case "esc":
				if m.runOnApply {
					return confirmActionBack
				}
				m.pipe.SetValue(m.savedSuffix)
				m.input.Suffix = m.savedSuffix
				m.editing = false
				return confirmActionNone
			case "enter":
				trimmed := strings.TrimSpace(m.pipe.Value())
				m.pipe.SetValue(trimmed)
				m.input.Suffix = trimmed
				m.editing = false
				if m.runOnApply {
					return confirmActionRun
				}
				return confirmActionNone
			}
		}

		if _, changed := m.pipe.HandleMsg(msg, true, true); changed {
			m.input.Suffix = m.pipe.Value()
		}
		return confirmActionNone
	}

	kp, ok := msg.(tea.KeyPressMsg)
	if !ok {
		return confirmActionNone
	}

	switch kp.String() {
	case "ctrl+c":
		return confirmActionQuit
	case "esc":
		return confirmActionBack
	case "enter":
		return confirmActionRun
	case "p":
		m.beginPipeEdit()
		return confirmActionNone
	case "|":
		m.beginPipeEdit()
		if m.pipe.Value() == "" {
			m.pipe.Insert([]rune{'|'})
			m.input.Suffix = m.pipe.Value()
		}
		return confirmActionNone
	default:
		return confirmActionNone
	}
}

func (m confirmModel) View(s Styles, inner int) string {
	header := s.Brand.Render("avo") + s.Dim.Render(" / ") + s.CreamBold.Render("confirm")

	in, res := m.RenderResult()
	focusedKey := ""
	if m.editing {
		focusedKey = focusedSuffixKey
	}
	cmdPreview := wrapText(s.Dim.Render("$ ")+highlightRendered(m.cmd, res, in, focusedKey, s), inner)

	pipeBudget := max(inner-len(pipePrefix), 1)
	var pipeRow string
	if m.editing {
		pipeRow = s.CreamBold.Render("+ pipe") + "  " + m.pipe.RenderFocused(s, pipeBudget)
	} else if suffix := strings.TrimSpace(m.input.Suffix); suffix != "" {
		pipeRow = s.Dim.Render(pipePrefix) + s.Text.Render(truncatePlain(suffix, pipeBudget))
	} else {
		pipeRow = s.Dim.Render(pipePrefix) + s.Dim.Render(truncatePlain(pipePlaceholder, pipeBudget))
	}

	var helpPairs [][2]string
	if m.editing {
		if m.runOnApply {
			helpPairs = [][2]string{
				{"↵", "run"},
				{"esc", "back"},
			}
		} else {
			helpPairs = [][2]string{
				{"↵", "apply"},
				{"esc", "cancel"},
			}
		}
	} else {
		helpPairs = [][2]string{
			{"↵", "run"},
			{"p", "pipe"},
			{"esc", "back"},
		}
	}
	help := renderHelp(s, helpPairs, inner)

	return strings.Join([]string{
		header,
		dividerLine(s, inner),
		cmdPreview,
		"",
		pipeRow,
		"",
		help,
	}, "\n")
}
