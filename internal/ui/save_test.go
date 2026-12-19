package ui

import (
	"strings"
	"testing"

	tea "charm.land/bubbletea/v2"
)

func TestSaveInitialRenderAndValidation(t *testing.T) {
	var tm tea.Model = NewSaveModel()
	tm, _ = tm.Update(tea.WindowSizeMsg{Width: 90, Height: 24})

	view := tm.View()
	if view.AltScreen {
		t.Fatal("View().AltScreen = true, want false")
	}

	plain := stripANSI(view.Content)
	for _, want := range []string{
		"avo / save",
		"❯ command",
		"paste or type a command...",
		"name",
		"optional",
		"↵ save",
		"↑↓ field",
		"esc cancel",
	} {
		if !strings.Contains(plain, want) {
			t.Fatalf("initial save view missing %q\n--- rendered ---\n%s", want, plain)
		}
	}

	// Pressing Enter with an empty command must not quit and must show the required hint.
	tm, teaCmd := tm.Update(tea.KeyPressMsg{Code: tea.KeyEnter})
	if teaCmd != nil {
		t.Fatal("Enter with empty command should not quit")
	}
	if plain := stripANSI(tm.View().Content); !strings.Contains(plain, "required") {
		t.Fatalf("expected 'required' hint after empty Enter, got:\n%s", plain)
	}

	// Moving to name and pressing Enter jumps focus back to command with required hint.
	tm, _ = tm.Update(tea.KeyPressMsg{Code: tea.KeyTab})
	tm, teaCmd = tm.Update(tea.KeyPressMsg{Code: tea.KeyEnter})
	if teaCmd != nil {
		t.Fatal("Enter from name with empty command should not quit")
	}
	if tm.(SaveModel).focus != saveFieldCommand {
		t.Fatalf("focus = %v, want saveFieldCommand", tm.(SaveModel).focus)
	}
}

func TestSavePasteAndSubmitQuickPath(t *testing.T) {
	var tm tea.Model = NewSaveModel()
	tm, _ = tm.Update(tea.WindowSizeMsg{Width: 100, Height: 24})

	// Paste a multi-line command with backslash continuations.
	pasted := "docker run \\\n  --name mysql \\\n  -p 3306:3306 mysql:8.4\n"
	tm, _ = tm.Update(tea.PasteMsg{Content: pasted})

	plain := stripANSI(tm.View().Content)
	wantCmd := "docker run --name mysql -p 3306:3306 mysql:8.4"
	if !strings.Contains(plain, "$ "+wantCmd) {
		t.Fatalf("expected live preview with normalized pasted command:\n%s", plain)
	}
	// Name field should preview the auto-derived name ("docker-run").
	if !strings.Contains(plain, "docker-run") {
		t.Fatalf("expected auto-derived name hint 'docker-run' in view:\n%s", plain)
	}

	// Press Enter directly from command field to save with auto-derived name (empty Name).
	tm, teaCmd := tm.Update(tea.KeyPressMsg{Code: tea.KeyEnter})
	if teaCmd == nil {
		t.Fatal("Enter with non-empty command should quit")
	}

	final := tm.(SaveModel)
	res := final.Result()
	if res.Cancelled {
		t.Fatalf("Result.Cancelled = true, want false")
	}
	if res.Command != wantCmd {
		t.Fatalf("Result.Command = %q, want %q", res.Command, wantCmd)
	}
	if res.Name != "" {
		t.Fatalf("Result.Name = %q, want empty (auto-name)", res.Name)
	}
	if final.View().Content != "" {
		t.Fatalf("expected empty final view on quit, got %q", final.View().Content)
	}
}

func TestSaveWithCustomNameAndFieldNavigation(t *testing.T) {
	var tm tea.Model = NewSaveModel()
	tm, _ = tm.Update(tea.WindowSizeMsg{Width: 100, Height: 24})

	tm, _ = tm.Update(tea.PasteMsg{Content: `curl -s -H "Authorization: Bearer $API_TOKEN" https://api.staging.io/v1/jobs`})

	// Switch to name field via down arrow, type custom name, toggle back and forth with tab/up.
	tm, _ = tm.Update(tea.KeyPressMsg{Code: tea.KeyDown})
	if tm.(SaveModel).focus != saveFieldName {
		t.Fatalf("expected focus on name after Down")
	}

	for _, ch := range "trigger-staging-job" {
		tm, _ = tm.Update(keyText(string(ch)))
	}

	tm, _ = tm.Update(tea.KeyPressMsg{Code: tea.KeyTab, Mod: tea.ModShift})
	if tm.(SaveModel).focus != saveFieldCommand {
		t.Fatalf("expected focus on command after Shift+Tab")
	}
	tm, _ = tm.Update(tea.KeyPressMsg{Code: tea.KeyTab})
	if tm.(SaveModel).focus != saveFieldName {
		t.Fatalf("expected focus on name after Tab")
	}

	tm, teaCmd := tm.Update(tea.KeyPressMsg{Code: tea.KeyEnter})
	if teaCmd == nil {
		t.Fatal("Enter on name field should submit and quit")
	}

	res := tm.(SaveModel).Result()
	if res.Cancelled {
		t.Fatal("expected Cancelled=false")
	}
	if res.Name != "trigger-staging-job" {
		t.Fatalf("Result.Name = %q, want %q", res.Name, "trigger-staging-job")
	}
	if !strings.Contains(res.Command, "$API_TOKEN") {
		t.Fatalf("Result.Command = %q, expected $API_TOKEN preserved", res.Command)
	}
}

func TestSaveCancelKeys(t *testing.T) {
	for _, key := range []tea.KeyPressMsg{
		{Code: tea.KeyEsc},
		{Code: 'c', Mod: tea.ModCtrl},
	} {
		var tm tea.Model = NewSaveModel()
		tm, _ = tm.Update(tea.PasteMsg{Content: "echo hello"})
		tm, teaCmd := tm.Update(key)
		if teaCmd == nil {
			t.Fatalf("key %q should quit", key.String())
		}
		res := tm.(SaveModel).Result()
		if !res.Cancelled || res.Command != "" {
			t.Fatalf("key %q Result() = %+v, want Cancelled=true and empty Command", key.String(), res)
		}
	}
}

func TestSaveAlignmentAndNoLeakedANSIAcrossWidths(t *testing.T) {
	longCmd := `curl -s -H "Authorization: Bearer $API_TOKEN" -X POST https://api.staging.io/v1/jobs -d '{"env":"staging","note":"日本語テスト"}'`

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
		t.Run("empty/"+tc.name, func(t *testing.T) {
			var tm tea.Model = NewSaveModel()
			tm, _ = tm.Update(tea.WindowSizeMsg{Width: tc.width, Height: 24})
			assertInlineFrameAlignment(t, tm.View(), tc.wantOuter)
		})

		t.Run("filled-command-focus/"+tc.name, func(t *testing.T) {
			var tm tea.Model = NewSaveModel()
			tm, _ = tm.Update(tea.WindowSizeMsg{Width: tc.width, Height: 24})
			tm, _ = tm.Update(tea.PasteMsg{Content: longCmd})
			assertInlineFrameAlignment(t, tm.View(), tc.wantOuter)
		})

		t.Run("filled-name-focus/"+tc.name, func(t *testing.T) {
			var tm tea.Model = NewSaveModel()
			tm, _ = tm.Update(tea.WindowSizeMsg{Width: tc.width, Height: 24})
			tm, _ = tm.Update(tea.PasteMsg{Content: longCmd})
			tm, _ = tm.Update(tea.KeyPressMsg{Code: tea.KeyTab})
			tm, _ = tm.Update(tea.PasteMsg{Content: "trigger staging job 日本語"})
			assertInlineFrameAlignment(t, tm.View(), tc.wantOuter)
		})
	}
}

func TestNormalizePastedCommand(t *testing.T) {
	tests := []struct {
		name string
		in   string
		want string
	}{
		{
			name: "single line with trailing newline",
			in:   "docker ps -a\n",
			want: "docker ps -a",
		},
		{
			name: "backslash newline continuations collapsed",
			in:   "curl -s \\\n  -X POST \\\r\n\thttps://example.com\n",
			want: "curl -s -X POST https://example.com",
		},
		{
			name: "backslash continuation without preceding space adds space",
			in:   "echo foo\\\n  bar",
			want: "echo foo bar",
		},
		{
			name: "escaped literal backslash not before newline preserved",
			in:   `grep -E 'a\{2,4\}' file.txt`,
			want: `grep -E 'a\{2,4\}' file.txt`,
		},
	}

	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			if got := normalizePastedCommand(tc.in); got != tc.want {
				t.Errorf("normalizePastedCommand(%q) = %q, want %q", tc.in, got, tc.want)
			}
		})
	}
}
