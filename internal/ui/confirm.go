package ui

import (
	"maps"
	"strings"

	tea "charm.land/bubbletea/v2"

	"github.com/tortoise10h/avo/internal/store"
	"github.com/tortoise10h/avo/internal/template"
)

type confirmAction int

const (
	confirmActionNone confirmAction = iota
	confirmActionRun
	confirmActionBack
	confirmActionQuit
)

type confirmModel struct {
	cmd      store.Command
	input    template.Input
	returnTo Screen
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
	}
}

func (m confirmModel) RenderResult() (template.Input, template.Result) {
	return m.input, template.Render(m.cmd, m.input)
}

func (m *confirmModel) Update(msg tea.Msg) confirmAction {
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
	default:
		return confirmActionNone
	}
}

func (m confirmModel) View(s Styles, inner int) string {
	header := s.Brand.Render("avo") + s.Dim.Render(" / ") + s.CreamBold.Render("confirm")

	in, res := m.RenderResult()
	cmdPreview := wrapText(s.Dim.Render("$ ")+highlightRendered(m.cmd, res, in, "", s), inner)

	help := renderHelp(s, [][2]string{
		{"↵", "run"},
		{"esc", "back"},
	}, inner)

	return strings.Join([]string{
		header,
		dividerLine(s, inner),
		cmdPreview,
		"",
		help,
	}, "\n")
}
