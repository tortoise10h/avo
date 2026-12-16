package ui

import tea "charm.land/bubbletea/v2"

// Model is the root inline Bubble Tea model for avo.
// AltScreen is intentionally never enabled so the UI renders inline below the prompt.
type Model struct {
	styles Styles
	width  int
}

// NewModel returns a base inline Model initialized with the default Avocado styles.
func NewModel() Model {
	return Model{
		styles: DefaultStyles(),
	}
}

// Init implements tea.Model.
func (m Model) Init() tea.Cmd {
	return nil
}

// Update implements tea.Model.
func (m Model) Update(msg tea.Msg) (tea.Model, tea.Cmd) {
	switch msg := msg.(type) {
	case tea.WindowSizeMsg:
		m.width = msg.Width
	case tea.KeyPressMsg:
		switch msg.String() {
		case "ctrl+c", "esc", "q":
			return m, tea.Quit
		}
	}
	return m, nil
}

// View implements tea.Model, rendering inline (AltScreen=false).
func (m Model) View() tea.View {
	content := m.styles.Brand.Render("avo")
	return tea.NewView(m.styles.Frame.Render(content))
}
