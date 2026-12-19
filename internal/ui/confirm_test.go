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

			assertConfirmFrame := func(label string, model tea.Model) {
				t.Helper()
				view := model.View()
				if view.AltScreen {
					t.Fatalf("[%s] AltScreen must remain false on ScreenConfirm", label)
				}
				raw := strings.TrimSuffix(view.Content, "\n")
				lines := strings.Split(raw, "\n")
				if len(lines) < 6 {
					t.Fatalf("[%s] expected full bordered confirm frame, got %d lines", label, len(lines))
				}
				for i, line := range lines {
					if w := lipgloss.Width(line); w != tc.wantOuter {
						t.Errorf("[%s] line %d display width = %d, want %d\nline: %q", label, i, w, tc.wantOuter, stripANSI(line))
					}
					stripped := stripANSI(line)
					if loc := reLeakedANSI.FindString(stripped); loc != "" {
						t.Errorf("[%s] line %d has leaked ANSI fragment %q in stripped text %q", label, i, loc, stripped)
					}
				}
			}

			assertConfirmFrame("idle-empty", tm)

			// Enter pipe edit mode and paste a long suffix to exercise windowing & wrapping.
			tm, _ = tm.Update(keyText("p"))
			tm, _ = tm.Update(tea.PasteMsg{Content: `| jq 'select(.level == "error" and .service == "payments-api")' --raw-output`})
			assertConfirmFrame("editing-long", tm)

			// Apply suffix and verify committed frame alignment.
			tm, _ = tm.Update(tea.KeyPressMsg{Code: tea.KeyEnter})
			assertConfirmFrame("idle-with-suffix", tm)
		})
	}
}

func TestConfirmPipeEditApplyCancelAndRun(t *testing.T) {
	cmd := store.Command{
		ID:       "k8s-logs",
		Name:     "k8s-logs",
		Template: "kubectl logs -n {ns} deploy/{svc}",
		Confirm:  true,
		Params: []store.Param{
			{Key: "ns", Type: store.ParamTypeText, Default: store.StringDefault("prod")},
			{Key: "svc", Type: store.ParamTypeText, Default: store.StringDefault("payments-api")},
		},
	}

	var tm tea.Model = NewModel([]store.Command{cmd})
	tm, _ = tm.Update(tea.WindowSizeMsg{Width: 100, Height: 24})
	tm, _ = tm.Update(tea.KeyPressMsg{Code: tea.KeyEnter}) // ScreenForm
	tm, _ = tm.Update(tea.KeyPressMsg{Code: tea.KeyEnter}) // ScreenConfirm

	// Idle confirm advertises pipe shortcut and quiet placeholder.
	idlePlain := stripANSI(tm.View().Content)
	for _, want := range []string{"+ pipe", "e.g. | jq ., --dry-run", "↵ run", "p pipe", "esc back"} {
		if !strings.Contains(idlePlain, want) {
			t.Fatalf("confirm view missing %q:\n%s", want, idlePlain)
		}
	}

	// Enter pipe edit mode with 'p'.
	tm, teaCmd := tm.Update(keyText("p"))
	if teaCmd != nil {
		t.Fatal("'p' should enter pipe edit mode, not quit")
	}
	editPlain := stripANSI(tm.View().Content)
	for _, want := range []string{"+ pipe  ▏", "↵ apply", "esc cancel"} {
		if !strings.Contains(editPlain, want) {
			t.Fatalf("pipe edit view missing %q:\n%s", want, editPlain)
		}
	}

	// Type suffix with surrounding spaces; live preview updates immediately.
	for _, r := range "  | jq .  " {
		tm, _ = tm.Update(keyText(string(r)))
	}
	typingPlain := stripANSI(tm.View().Content)
	if !strings.Contains(typingPlain, "$ kubectl logs -n prod deploy/payments-api | jq .") {
		t.Fatalf("expected live preview to include typed suffix:\n%s", typingPlain)
	}

	// Enter applies (trims whitespace) and returns to idle confirm without executing.
	tm, teaCmd = tm.Update(tea.KeyPressMsg{Code: tea.KeyEnter})
	if teaCmd != nil {
		t.Fatal("Enter while editing pipe should apply suffix, not execute immediately")
	}
	appliedPlain := stripANSI(tm.View().Content)
	for _, want := range []string{"$ kubectl logs -n prod deploy/payments-api | jq .", "+ pipe  | jq .", "↵ run", "p pipe"} {
		if !strings.Contains(appliedPlain, want) {
			t.Fatalf("applied confirm view missing %q:\n%s", want, appliedPlain)
		}
	}

	// Editing again and pressing Esc restores the previously applied suffix.
	tm, _ = tm.Update(keyText("p"))
	tm, _ = tm.Update(tea.KeyPressMsg{Code: 'u', Mod: tea.ModCtrl})
	for _, r := range "--dry-run" {
		tm, _ = tm.Update(keyText(string(r)))
	}
	if !strings.Contains(stripANSI(tm.View().Content), "--dry-run") {
		t.Fatal("expected live preview to show --dry-run while editing")
	}
	tm, teaCmd = tm.Update(tea.KeyPressMsg{Code: tea.KeyEsc})
	if teaCmd != nil || tm.(Model).Screen() != ScreenConfirm {
		t.Fatalf("Esc while editing pipe should cancel edit and stay on ScreenConfirm, got screen=%v cmd=%v", tm.(Model).Screen(), teaCmd)
	}
	restoredPlain := stripANSI(tm.View().Content)
	if !strings.Contains(restoredPlain, "+ pipe  | jq .") || strings.Contains(restoredPlain, "--dry-run") {
		t.Fatalf("expected Esc to restore previous suffix '| jq .':\n%s", restoredPlain)
	}

	// Pressing Enter in idle confirm runs the final command with suffix, without altering template.
	tm, teaCmd = tm.Update(tea.KeyPressMsg{Code: tea.KeyEnter})
	if teaCmd == nil {
		t.Fatal("Enter in idle confirm should quit and run command")
	}
	res := tm.(Model).Result()
	wantCmd := "kubectl logs -n prod deploy/payments-api | jq ."
	if res.Cancelled || res.RenderedCommand != wantCmd || res.Input.Suffix != "| jq ." {
		t.Fatalf("unexpected Result: %+v", res)
	}
	if res.Selected.Template != cmd.Template {
		t.Fatalf("saved template mutated: got %q, want %q", res.Selected.Template, cmd.Template)
	}
}

func TestConfirmPipeShortcutAndPasteAndCtrlC(t *testing.T) {
	cmd := store.Command{
		ID:       "docker-ps",
		Name:     "docker-ps",
		Template: "docker ps",
		Confirm:  true,
	}

	t.Run("bar shortcut inserts pipe when empty and preserves text when non-empty", func(t *testing.T) {
		var tm tea.Model = NewModel([]store.Command{cmd})
		tm, _ = tm.Update(tea.WindowSizeMsg{Width: 80, Height: 24})
		tm, _ = tm.Update(tea.KeyPressMsg{Code: tea.KeyEnter}) // ScreenConfirm

		tm, _ = tm.Update(keyText("|"))
		for _, r := range " grep api" {
			tm, _ = tm.Update(keyText(string(r)))
		}
		tm, _ = tm.Update(tea.KeyPressMsg{Code: tea.KeyEnter}) // apply

		plain := stripANSI(tm.View().Content)
		if !strings.Contains(plain, "$ docker ps | grep api") {
			t.Fatalf("expected '|' shortcut to build '| grep api':\n%s", plain)
		}

		// Pressing '|' when non-empty enters edit mode without inserting an extra '|'.
		tm, _ = tm.Update(keyText("|"))
		tm, _ = tm.Update(tea.KeyPressMsg{Code: tea.KeyEnter})
		res := tm.(Model)
		_, rendered := res.confirm.RenderResult()
		if rendered.Command != "docker ps | grep api" {
			t.Fatalf("Command = %q, want %q", rendered.Command, "docker ps | grep api")
		}
	})

	t.Run("paste works while editing pipe", func(t *testing.T) {
		var tm tea.Model = NewModel([]store.Command{cmd})
		tm, _ = tm.Update(tea.WindowSizeMsg{Width: 80, Height: 24})
		tm, _ = tm.Update(tea.KeyPressMsg{Code: tea.KeyEnter}) // ScreenConfirm
		tm, _ = tm.Update(keyText("p"))
		tm, _ = tm.Update(tea.PasteMsg{Content: "--format '{{.Names}}'"})
		tm, _ = tm.Update(tea.KeyPressMsg{Code: tea.KeyEnter}) // apply
		tm, _ = tm.Update(tea.KeyPressMsg{Code: tea.KeyEnter}) // run

		res := tm.(Model).Result()
		if res.RenderedCommand != "docker ps --format '{{.Names}}'" {
			t.Fatalf("RenderedCommand = %q, want %q", res.RenderedCommand, "docker ps --format '{{.Names}}'")
		}
	})

	t.Run("ctrl+c while editing quits cleanly", func(t *testing.T) {
		var tm tea.Model = NewModel([]store.Command{cmd})
		tm, _ = tm.Update(tea.WindowSizeMsg{Width: 80, Height: 24})
		tm, _ = tm.Update(tea.KeyPressMsg{Code: tea.KeyEnter}) // ScreenConfirm
		tm, _ = tm.Update(keyText("p"))
		tm, teaCmd := tm.Update(tea.KeyPressMsg{Code: 'c', Mod: tea.ModCtrl})
		if teaCmd == nil {
			t.Fatal("Ctrl+C while editing pipe should quit")
		}
		if res := tm.(Model).Result(); !res.Cancelled {
			t.Fatalf("expected Cancelled=true, got %+v", res)
		}
	})
}

func TestConfirmPipePreservedAcrossFormEditAndClearedOnSearch(t *testing.T) {
	cmd := newFormTestCommand() // Confirm: true

	var tm tea.Model = NewModel([]store.Command{cmd})
	tm, _ = tm.Update(tea.WindowSizeMsg{Width: 120, Height: 24})
	tm, _ = tm.Update(tea.KeyPressMsg{Code: tea.KeyEnter}) // ScreenForm
	tm, _ = tm.Update(tea.KeyPressMsg{Code: tea.KeyEnter}) // ScreenConfirm

	// Add suffix on confirm.
	tm, _ = tm.Update(keyText("p"))
	for _, r := range "| head -n 5" {
		tm, _ = tm.Update(keyText(string(r)))
	}
	tm, _ = tm.Update(tea.KeyPressMsg{Code: tea.KeyEnter}) // apply

	// Go back to form, tweak param, return to confirm -> suffix preserved.
	tm, _ = tm.Update(tea.KeyPressMsg{Code: tea.KeyEsc})
	if tm.(Model).Screen() != ScreenForm {
		t.Fatalf("Screen() = %v, want ScreenForm", tm.(Model).Screen())
	}
	tm, _ = tm.Update(tea.KeyPressMsg{Code: tea.KeyEnter}) // back to ScreenConfirm
	if !strings.Contains(stripANSI(tm.View().Content), "+ pipe  | head -n 5") {
		t.Fatalf("expected suffix to persist across form round-trip:\n%s", stripANSI(tm.View().Content))
	}

	// Go back to form -> back to search -> re-open command -> suffix cleared.
	tm, _ = tm.Update(tea.KeyPressMsg{Code: tea.KeyEsc}) // ScreenForm
	tm, _ = tm.Update(tea.KeyPressMsg{Code: tea.KeyEsc}) // ScreenSearch
	tm, _ = tm.Update(tea.KeyPressMsg{Code: tea.KeyEnter}) // ScreenForm
	tm, _ = tm.Update(tea.KeyPressMsg{Code: tea.KeyEnter}) // ScreenConfirm
	plain := stripANSI(tm.View().Content)
	if strings.Contains(plain, "head -n 5") {
		t.Fatalf("expected fresh empty suffix after returning to search:\n%s", plain)
	}
}

func TestSearchAltPipeNoPlaceholder(t *testing.T) {
	altPipe := tea.KeyPressMsg{Code: '|', Mod: tea.ModAlt}
	altShiftBackslash := tea.KeyPressMsg{Code: '\\', ShiftedCode: '|', Mod: tea.ModAlt | tea.ModShift}

	t.Run("confirm=false runs directly on enter and esc returns to search", func(t *testing.T) {
		cmd := store.Command{
			ID:       "docker-ps",
			Name:     "docker-ps",
			Template: "docker ps",
			Confirm:  false,
		}
		var tm tea.Model = NewModel([]store.Command{cmd})
		tm, _ = tm.Update(tea.WindowSizeMsg{Width: 80, Height: 24})

		if plain := stripANSI(tm.View().Content); !strings.Contains(plain, "alt+| pipe") {
			t.Fatalf("expected search footer to advertise 'alt+| pipe':\n%s", plain)
		}

		// alt+| opens pipe editor directly.
		tm, teaCmd := tm.Update(altPipe)
		if teaCmd != nil || tm.(Model).Screen() != ScreenConfirm {
			t.Fatalf("alt+| on no-placeholder cmd should open ScreenConfirm, got screen=%v cmd=%v", tm.(Model).Screen(), teaCmd)
		}
		plain := stripANSI(tm.View().Content)
		for _, want := range []string{"+ pipe  ▏", "↵ run", "esc back"} {
			if !strings.Contains(plain, want) {
				t.Fatalf("direct pipe view missing %q:\n%s", want, plain)
			}
		}

		// Esc goes straight back to search.
		tm, teaCmd = tm.Update(tea.KeyPressMsg{Code: tea.KeyEsc})
		if teaCmd != nil || tm.(Model).Screen() != ScreenSearch {
			t.Fatalf("Esc on direct pipe should return to ScreenSearch, got screen=%v cmd=%v", tm.(Model).Screen(), teaCmd)
		}

		// Re-open with alt+shift+\ (Kitty US keyboard chord), type suffix, Enter executes immediately.
		tm, _ = tm.Update(altShiftBackslash)
		for _, r := range "| wc -l" {
			tm, _ = tm.Update(keyText(string(r)))
		}
		tm, teaCmd = tm.Update(tea.KeyPressMsg{Code: tea.KeyEnter})
		if teaCmd == nil {
			t.Fatal("Enter on confirm=false direct pipe should execute immediately")
		}
		res := tm.(Model).Result()
		if res.Cancelled || res.RenderedCommand != "docker ps | wc -l" || res.Input.Suffix != "| wc -l" {
			t.Fatalf("unexpected Result: %+v", res)
		}
	})

	t.Run("confirm=true applies then waits for second enter", func(t *testing.T) {
		cmd := store.Command{
			ID:       "docker-ps",
			Name:     "docker-ps",
			Template: "docker ps",
			Confirm:  true,
		}
		var tm tea.Model = NewModel([]store.Command{cmd})
		tm, _ = tm.Update(tea.WindowSizeMsg{Width: 80, Height: 24})
		tm, _ = tm.Update(altPipe)
		for _, r := range "| head -n 3" {
			tm, _ = tm.Update(keyText(string(r)))
		}
		tm, teaCmd := tm.Update(tea.KeyPressMsg{Code: tea.KeyEnter})
		if teaCmd != nil || tm.(Model).Screen() != ScreenConfirm {
			t.Fatalf("Enter on confirm=true pipe edit should apply before running, got screen=%v cmd=%v", tm.(Model).Screen(), teaCmd)
		}
		tm, teaCmd = tm.Update(tea.KeyPressMsg{Code: tea.KeyEnter})
		if teaCmd == nil {
			t.Fatal("second Enter should run command")
		}
		if res := tm.(Model).Result(); res.RenderedCommand != "docker ps | head -n 3" {
			t.Fatalf("RenderedCommand = %q, want %q", res.RenderedCommand, "docker ps | head -n 3")
		}
	})
}

func TestSearchAltPipeWithPlaceholders(t *testing.T) {
	altPipe := tea.KeyPressMsg{Code: '|', Mod: tea.ModAlt}

	makeCmd := func(confirm bool) store.Command {
		return store.Command{
			ID:       "k8s-logs",
			Name:     "k8s-logs",
			Template: "kubectl logs -n {ns} deploy/{svc}",
			Confirm:  confirm,
			Params: []store.Param{
				{Key: "ns", Type: store.ParamTypeText, Default: store.StringDefault("prod")},
				{Key: "svc", Type: store.ParamTypeText, Default: store.StringDefault("api")},
			},
		}
	}

	t.Run("confirm=false appends pipe row to form and runs on enter", func(t *testing.T) {
		var tm tea.Model = NewModel([]store.Command{makeCmd(false)})
		tm, _ = tm.Update(tea.WindowSizeMsg{Width: 100, Height: 24})
		tm, teaCmd := tm.Update(altPipe)
		if teaCmd != nil || tm.(Model).Screen() != ScreenForm {
			t.Fatalf("alt+| on parameterized cmd should open ScreenForm, got screen=%v cmd=%v", tm.(Model).Screen(), teaCmd)
		}
		plain := stripANSI(tm.View().Content)
		if !strings.Contains(plain, "pipe") || !strings.Contains(plain, "e.g. | jq ., --dry-run") {
			t.Fatalf("expected trailing pipe row in form:\n%s", plain)
		}

		// Navigate down past ns & svc to pipe row.
		tm, _ = tm.Update(tea.KeyPressMsg{Code: tea.KeyDown}) // svc
		tm, _ = tm.Update(tea.KeyPressMsg{Code: tea.KeyDown}) // pipe
		for _, r := range "| jq ." {
			tm, _ = tm.Update(keyText(string(r)))
		}
		if !strings.Contains(stripANSI(tm.View().Content), "$ kubectl logs -n prod deploy/api | jq .") {
			t.Fatalf("expected live preview with pipe suffix:\n%s", stripANSI(tm.View().Content))
		}

		// Check alignment across widths with pipe row focused.
		for _, w := range []int{60, 80, 140} {
			tm, _ = tm.Update(tea.WindowSizeMsg{Width: w, Height: 24})
			raw := strings.TrimSuffix(tm.View().Content, "\n")
			for i, line := range strings.Split(raw, "\n") {
				if got := lipgloss.Width(line); got != w {
					t.Errorf("width=%d line %d display width = %d, want %d\nline: %q", w, i, got, w, stripANSI(line))
				}
				if loc := reLeakedANSI.FindString(stripANSI(line)); loc != "" {
					t.Errorf("width=%d line %d leaked ANSI %q", w, i, loc)
				}
			}
		}

		// Enter runs immediately with suffix.
		tm, teaCmd = tm.Update(tea.KeyPressMsg{Code: tea.KeyEnter})
		if teaCmd == nil {
			t.Fatal("Enter on confirm=false form with pipe should execute immediately")
		}
		res := tm.(Model).Result()
		if res.Cancelled || res.RenderedCommand != "kubectl logs -n prod deploy/api | jq ." {
			t.Fatalf("unexpected Result: %+v", res)
		}
	})

	t.Run("confirm=true passes pipe from form to confirm and syncs edits back on esc", func(t *testing.T) {
		var tm tea.Model = NewModel([]store.Command{makeCmd(true)})
		tm, _ = tm.Update(tea.WindowSizeMsg{Width: 100, Height: 24})
		tm, _ = tm.Update(altPipe)
		tm, _ = tm.Update(tea.KeyPressMsg{Code: tea.KeyUp}) // wraps directly to pipe row
		for _, r := range "| jq ." {
			tm, _ = tm.Update(keyText(string(r)))
		}

		// Enter moves to confirm with pipe populated.
		tm, teaCmd := tm.Update(tea.KeyPressMsg{Code: tea.KeyEnter})
		if teaCmd != nil || tm.(Model).Screen() != ScreenConfirm {
			t.Fatalf("expected ScreenConfirm, got screen=%v cmd=%v", tm.(Model).Screen(), teaCmd)
		}
		confirmPlain := stripANSI(tm.View().Content)
		if !strings.Contains(confirmPlain, "$ kubectl logs -n prod deploy/api | jq .") || !strings.Contains(confirmPlain, "+ pipe  | jq .") {
			t.Fatalf("expected confirm to show pipe from form:\n%s", confirmPlain)
		}

		// Edit pipe on confirm, go back to form -> synced.
		tm, _ = tm.Update(keyText("p"))
		tm, _ = tm.Update(tea.KeyPressMsg{Code: 'u', Mod: tea.ModCtrl})
		for _, r := range "--tail=50" {
			tm, _ = tm.Update(keyText(string(r)))
		}
		tm, _ = tm.Update(tea.KeyPressMsg{Code: tea.KeyEnter}) // apply
		tm, _ = tm.Update(tea.KeyPressMsg{Code: tea.KeyEsc})   // back to form
		if !strings.Contains(stripANSI(tm.View().Content), "--tail=50") {
			t.Fatalf("expected form pipe row to sync confirm edit:\n%s", stripANSI(tm.View().Content))
		}

		// Proceed to confirm and execute.
		tm, _ = tm.Update(tea.KeyPressMsg{Code: tea.KeyEnter}) // confirm
		tm, teaCmd = tm.Update(tea.KeyPressMsg{Code: tea.KeyEnter})
		if teaCmd == nil {
			t.Fatal("Enter on confirm should execute")
		}
		if res := tm.(Model).Result(); res.RenderedCommand != "kubectl logs -n prod deploy/api --tail=50" {
			t.Fatalf("RenderedCommand = %q, want %q", res.RenderedCommand, "kubectl logs -n prod deploy/api --tail=50")
		}
	})

	t.Run("normal enter on search keeps pipe row hidden", func(t *testing.T) {
		var tm tea.Model = NewModel([]store.Command{makeCmd(false)})
		tm, _ = tm.Update(tea.WindowSizeMsg{Width: 100, Height: 24})
		tm, _ = tm.Update(tea.KeyPressMsg{Code: tea.KeyEnter})
		if plain := stripANSI(tm.View().Content); strings.Contains(plain, "pipe") {
			t.Fatalf("normal enter should not show pipe row in form:\n%s", plain)
		}
	})
}
