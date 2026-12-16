package ui

import (
	"strings"
	"testing"

	tea "charm.land/bubbletea/v2"
)

func TestModelRendersInline(t *testing.T) {
	m := NewModel()
	updated, _ := m.Update(tea.WindowSizeMsg{Width: 80, Height: 24})
	view := updated.View()

	if view.AltScreen {
		t.Fatal("View().AltScreen = true, want false (avo must render inline)")
	}
	if !strings.Contains(view.Content, "avo") {
		t.Fatalf("View().Content = %q, want brand text", view.Content)
	}
}
