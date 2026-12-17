package ui

import (
	"strings"
	"testing"

	tea "charm.land/bubbletea/v2"
	"charm.land/lipgloss/v2"

	"github.com/tortoise10h/avo/internal/store"
)

func TestConfirmScreenFlowAndBackPreservesFormState(t *testing.T) {
	cmd := newFormTestCommand() // Confirm: true
	var tm tea.Model = NewModel([]store.Command{cmd})
	tm, _ = tm.Update(tea.WindowSizeMsg{Width: 140, Height: 28})

	// Open form from search.
	tm, teaCmd := tm.Update(tea.KeyPressMsg{Code: tea.KeyEnter})
	if teaCmd != nil || tm.(Model).Screen() != ScreenForm {
		t.Fatalf("expected ScreenForm, got screen=%v cmd=%v", tm.(Model).Screen(), teaCmd)
	}

	// Form footer should advertise "↵ confirm" when Confirm=true.
	if plain := stripANSI(tm.View().Content); !strings.Contains(plain, "↵ confirm") {
		t.Fatalf("expected form footer to show '↵ confirm' when Confirm=true:\n%s", plain)
	}

	// Edit name to "mysql-confirm".
	tm, _ = tm.Update(tea.KeyPressMsg{Code: 'u', Mod: tea.ModCtrl})
	for _, r := range "mysql-confirm" {
		tm, _ = tm.Update(keyText(string(r)))
	}

	// Submit form -> enters ScreenConfirm.
	tm, teaCmd = tm.Update(tea.KeyPressMsg{Code: tea.KeyEnter})
	if teaCmd != nil {
		t.Fatal("Enter on Confirm=true form should open ScreenConfirm, not quit")
	}
	m := tm.(Model)
	if m.Screen() != ScreenConfirm {
		t.Fatalf("Screen() = %v, want ScreenConfirm", m.Screen())
	}

	view := m.View()
	if view.AltScreen {
		t.Fatal("View().AltScreen = true, want false on ScreenConfirm")
	}
	plain := stripANSI(view.Content)
	wantCmd := "docker run --name mysql-confirm -e MYSQL_ROOT_PASSWORD=dev-secret-99 -d -p 3306:3306 -v mysql-vol:/var/lib/mysql mysql:8.4"
	for _, want := range []string{
		"avo / confirm",
		"$ " + wantCmd,
		"↵ run",
		"esc back",
	} {
		if !strings.Contains(plain, want) {
			t.Fatalf("confirm view missing %q\n--- rendered ---\n%s", want, plain)
		}
	}

	// Esc returns to ScreenForm with edited values intact.
	tm, teaCmd = tm.Update(tea.KeyPressMsg{Code: tea.KeyEsc})
	if teaCmd != nil {
		t.Fatal("Esc on ScreenConfirm should return to ScreenForm, not quit")
	}
	if tm.(Model).Screen() != ScreenForm {
		t.Fatalf("after Esc Screen() = %v, want ScreenForm", tm.(Model).Screen())
	}
	if formPlain := stripANSI(tm.View().Content); !strings.Contains(formPlain, "mysql-confirm") {
		t.Fatalf("expected ScreenForm to preserve edited value after returning from confirm:\n%s", formPlain)
	}

	// Edit name again to "mysql-final", proceed to confirm, and press Enter to run.
	tm, _ = tm.Update(tea.KeyPressMsg{Code: 'u', Mod: tea.ModCtrl})
	for _, r := range "mysql-final" {
		tm, _ = tm.Update(keyText(string(r)))
	}
	tm, _ = tm.Update(tea.KeyPressMsg{Code: tea.KeyEnter}) // ScreenConfirm
	tm, teaCmd = tm.Update(tea.KeyPressMsg{Code: tea.KeyEnter})
	if teaCmd == nil {
		t.Fatal("Enter on ScreenConfirm should quit and return final command")
	}

	m = tm.(Model)
	res := m.Result()
	wantFinal := "docker run --name mysql-final -e MYSQL_ROOT_PASSWORD=dev-secret-99 -d -p 3306:3306 -v mysql-vol:/var/lib/mysql mysql:8.4"
	if res.Cancelled || res.Selected == nil || res.Selected.ID != "mysql-docker" {
		t.Fatalf("unexpected Result: %+v", res)
	}
	if res.RenderedCommand != wantFinal {
		t.Fatalf("RenderedCommand =\n  %q\nwant:\n  %q", res.RenderedCommand, wantFinal)
	}
	if m.View().Content != "" {
		t.Fatalf("expected empty final view on quit, got %q", m.View().Content)
	}
}

func TestConfirmSkippedWhenCommandConfirmIsFalse(t *testing.T) {
	cmd := newFormTestCommand()
	cmd.Confirm = false

	var tm tea.Model = NewModel([]store.Command{cmd})
	tm, _ = tm.Update(tea.WindowSizeMsg{Width: 100, Height: 24})
	tm, _ = tm.Update(tea.KeyPressMsg{Code: tea.KeyEnter}) // open form

	// Form footer should advertise "↵ run" when Confirm=false.
	if plain := stripANSI(tm.View().Content); !strings.Contains(plain, "↵ run") {
		t.Fatalf("expected form footer to show '↵ run' when Confirm=false:\n%s", plain)
	}

	// Submitting form skips ScreenConfirm and finishes immediately.
	tm, teaCmd := tm.Update(tea.KeyPressMsg{Code: tea.KeyEnter})
	if teaCmd == nil {
		t.Fatal("expected immediate tea.Quit when Confirm=false")
	}
	res := tm.(Model).Result()
	if res.Cancelled || res.Selected == nil || res.Selected.ID != "mysql-docker" {
		t.Fatalf("unexpected Result: %+v", res)
	}
	want := "docker run --name mysql-local -e MYSQL_ROOT_PASSWORD=dev-secret-99 -d -p 3306:3306 -v mysql-vol:/var/lib/mysql mysql:8.4"
	if res.RenderedCommand != want {
		t.Fatalf("RenderedCommand = %q, want %q", res.RenderedCommand, want)
	}
}

func TestConfirmZeroParamCommandRoutesDirectlyAndReturnsToSearch(t *testing.T) {
	cmd := store.Command{
		ID:       "docker-prune",
		Name:     "docker-prune",
		Template: "docker system prune -af",
		Confirm:  true,
	}

	var tm tea.Model = NewModel([]store.Command{cmd})
	tm, _ = tm.Update(tea.WindowSizeMsg{Width: 80, Height: 24})

	// Type query to make sure returning from confirm preserves search query.
	for _, r := range "prune" {
		tm, _ = tm.Update(keyText(string(r)))
	}

	// Zero-param + Confirm=true skips ScreenForm and opens ScreenConfirm.
	tm, teaCmd := tm.Update(tea.KeyPressMsg{Code: tea.KeyEnter})
	if teaCmd != nil {
		t.Fatal("zero-param Confirm=true command should open ScreenConfirm, not quit")
	}
	if tm.(Model).Screen() != ScreenConfirm {
		t.Fatalf("Screen() = %v, want ScreenConfirm", tm.(Model).Screen())
	}
	plain := stripANSI(tm.View().Content)
	if !strings.Contains(plain, "avo / confirm") || !strings.Contains(plain, "$ docker system prune -af") {
		t.Fatalf("unexpected confirm view for zero-param command:\n%s", plain)
	}

	// Esc returns to ScreenSearch with prior query preserved.
	tm, teaCmd = tm.Update(tea.KeyPressMsg{Code: tea.KeyEsc})
	if teaCmd != nil {
		t.Fatal("Esc on ScreenConfirm should return to ScreenSearch, not quit")
	}
	m := tm.(Model)
	if m.Screen() != ScreenSearch || m.Query() != "prune" {
		t.Fatalf("after Esc Screen()=%v Query()=%q, want ScreenSearch & \"prune\"", m.Screen(), m.Query())
	}

	// Re-enter confirm and press Enter to execute.
	tm, _ = tm.Update(tea.KeyPressMsg{Code: tea.KeyEnter})
	tm, teaCmd = tm.Update(tea.KeyPressMsg{Code: tea.KeyEnter})
	if teaCmd == nil {
		t.Fatal("Enter on ScreenConfirm should quit")
	}
	res := tm.(Model).Result()
	if res.Cancelled || res.RenderedCommand != "docker system prune -af" {
		t.Fatalf("unexpected Result: %+v", res)
	}
}

func TestConfirmCancelWithCtrlC(t *testing.T) {
	cmd := store.Command{
		ID:       "docker-prune",
		Name:     "docker-prune",
		Template: "docker system prune -af",
		Confirm:  true,
	}

	var tm tea.Model = NewModel([]store.Command{cmd})
	tm, _ = tm.Update(tea.WindowSizeMsg{Width: 80, Height: 24})
	tm, _ = tm.Update(tea.KeyPressMsg{Code: tea.KeyEnter}) // ScreenConfirm

	tm, teaCmd := tm.Update(tea.KeyPressMsg{Code: 'c', Mod: tea.ModCtrl})
	if teaCmd == nil {
		t.Fatal("Ctrl+C on ScreenConfirm should quit")
	}
	m := tm.(Model)
	res := m.Result()
	if !res.Cancelled || res.Selected != nil {
		t.Fatalf("Result() = %+v, want Cancelled=true, Selected=nil", res)
	}
	if m.View().Content != "" {
		t.Fatalf("expected empty view on cancel, got %q", m.View().Content)
	}
}

func TestConfirmAlignmentAndNoLeakedANSIAcrossWidths(t *testing.T) {
	cmd := newFormTestCommand() // long wrapped docker command, Confirm=true

	cases := []struct {
		name      string
		width     int
		wantOuter int
	}{
		{name: "below floor clamps to 60", width: 48, wantOuter: 60},
		{name: "narrow 60 cols", width: 60, wantOuter: 60},
		{name: "standard 80 cols", width: 80, wantOuter: 80},
		{name: "wide 140 cols", width: 140, wantOuter: 140},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			var tm tea.Model = NewModel([]store.Command{cmd})
			tm, _ = tm.Update(tea.WindowSizeMsg{Width: tc.width, Height: 24})
			tm, _ = tm.Update(tea.KeyPressMsg{Code: tea.KeyEnter}) // ScreenForm
			tm, _ = tm.Update(tea.KeyPressMsg{Code: tea.KeyEnter}) // ScreenConfirm

			if tm.(Model).Screen() != ScreenConfirm {
				t.Fatalf("Screen() = %v, want ScreenConfirm", tm.(Model).Screen())
			}

			view := tm.View()
			if view.AltScreen {
				t.Fatal("AltScreen must remain false on ScreenConfirm")
			}

			raw := strings.TrimSuffix(view.Content, "\n")
			lines := strings.Split(raw, "\n")
			if len(lines) < 6 {
				t.Fatalf("expected full bordered confirm frame, got %d lines", len(lines))
			}

			for i, line := range lines {
				if w := lipgloss.Width(line); w != tc.wantOuter {
					t.Errorf("line %d display width = %d, want %d\nline: %q", i, w, tc.wantOuter, stripANSI(line))
				}
				stripped := stripANSI(line)
				if loc := reLeakedANSI.FindString(stripped); loc != "" {
					t.Errorf("line %d has leaked ANSI fragment %q in stripped text %q", i, loc, stripped)
				}
			}
		})
	}
}
