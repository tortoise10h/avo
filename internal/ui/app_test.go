package ui

import (
	"fmt"
	"regexp"
	"strings"
	"testing"

	tea "charm.land/bubbletea/v2"
	"charm.land/lipgloss/v2"

	"github.com/tortoise10h/avo/internal/store"
)

var (
	reANSICSI    = regexp.MustCompile(`\x1b\[[0-9;?]*[ -/]*[@-~]`)
	reLeakedANSI = regexp.MustCompile(`\x1b|\[[0-9;]*m`)
)

func stripANSI(s string) string {
	return reANSICSI.ReplaceAllString(s, "")
}

func TestModelRendersInlineWithAvocadoFrame(t *testing.T) {
	cmds := sampleTestCommands()
	m := NewModel(cmds)
	updated, _ := m.Update(tea.WindowSizeMsg{Width: 80, Height: 24})
	view := updated.View()

	if view.AltScreen {
		t.Fatal("View().AltScreen = true, want false (avo must render inline)")
	}

	plain := stripANSI(view.Content)
	for _, want := range []string{
		"╭", "╮", "╰", "╯",
		"avo",
		"search commands...",
		"1/5",
		"❯ mysql-docker",
		"k8s-pod-logs",
		"[-d]",
		"[-v {volume}]",
		"↑↓ move",
		"↵ select",
		"esc quit",
	} {
		if !strings.Contains(plain, want) {
			t.Fatalf("rendered view missing %q\n--- rendered ---\n%s", want, plain)
		}
	}

	// Minimalism check: tags must NOT appear in command rows.
	if strings.Contains(plain, "[docker]") || strings.Contains(plain, "#docker") {
		t.Fatalf("rendered list should not render tag pills:\n%s", plain)
	}
}

func TestModelAlignmentAndNoLeakedANSIAcrossWidths(t *testing.T) {
	cmds := sampleTestCommands()

	cases := []struct {
		name      string
		width     int
		wantOuter int
		query     string
	}{
		{name: "below floor clamps to 60", width: 48, wantOuter: 60, query: ""},
		{name: "narrow 80 cols empty query", width: 80, wantOuter: 80, query: ""},
		{name: "wide 140 cols empty query", width: 140, wantOuter: 140, query: ""},
		{name: "narrow 80 cols long query", width: 80, wantOuter: 80, query: "docker mysql very-long-query-that-exceeds-the-narrow-terminal-header-width-1234567890"},
		{name: "wide 140 cols filtered", width: 140, wantOuter: 140, query: "k8s"},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			var tm tea.Model = NewModel(cmds)
			tm, _ = tm.Update(tea.WindowSizeMsg{Width: tc.width, Height: 24})
			for _, r := range tc.query {
				tm, _ = tm.Update(keyText(string(r)))
			}

			view := tm.View()
			if view.AltScreen {
				t.Fatal("AltScreen must remain false")
			}

			raw := strings.TrimSuffix(view.Content, "\n")
			lines := strings.Split(raw, "\n")
			if len(lines) < 5 {
				t.Fatalf("expected full bordered frame, got %d lines", len(lines))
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

func TestHighlightTemplateSinglePassPreview(t *testing.T) {
	s := DefaultStyles()
	cmds := sampleTestCommands()

	tests := []struct {
		name string
		cmd  store.Command
		want string
	}{
		{
			name: "mysql-docker optional bool and paired flag",
			cmd:  cmds[0],
			want: "docker run --name {name} -e MYSQL_ROOT_PASSWORD={password} [-d] -p {dest_port}:3306 [-v {volume}] mysql:{image_tag}",
		},
		{
			name: "optional format parameter",
			cmd:  cmds[1],
			want: "kubectl logs -n {namespace} deploy/{deployment} [--tail={tail}]",
		},
		{
			name: "required format parameter",
			cmd:  cmds[2],
			want: "ffmpeg -i {input} -vf scale={scale} {output}",
		},
		{
			name: "plain static command without params",
			cmd: store.Command{
				ID:       "git-fetch",
				Name:     "git-fetch",
				Template: "git fetch --all -p",
			},
			want: "git fetch --all -p",
		},
		{
			name: "escaped placeholder stays literal",
			cmd: store.Command{
				ID:       "docker-ps",
				Name:     "docker-ps",
				Template: `docker ps --format "{{.Names}}" --filter name={filter} echo \{raw}`,
				Params: []store.Param{
					{Key: "filter", Type: store.ParamTypeText},
				},
			},
			want: `docker ps --format "{{.Names}}" --filter name={filter} echo {raw}`,
		},
	}

	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			rendered := highlightTemplate(tc.cmd, s)
			plain := stripANSI(rendered)
			if plain != tc.want {
				t.Fatalf("highlightTemplate() stripped = %q, want %q", plain, tc.want)
			}
			if loc := reLeakedANSI.FindString(plain); loc != "" {
				t.Fatalf("leaked ANSI fragment %q in %q", loc, plain)
			}
		})
	}
}

func TestSearchInteractiveFlowSelectAndCancel(t *testing.T) {
	cmds := sampleTestCommands()

	t.Run("type query filter and open form on enter", func(t *testing.T) {
		var tm tea.Model = NewModel(cmds)
		tm, _ = tm.Update(tea.WindowSizeMsg{Width: 100, Height: 24})

		// Filter by tag "media" -> should match ffmpeg-compress.
		for _, r := range "media" {
			tm, _ = tm.Update(keyText(string(r)))
		}

		m := tm.(Model)
		if m.Query() != "media" {
			t.Fatalf("Query() = %q, want %q", m.Query(), "media")
		}

		plain := stripANSI(m.View().Content)
		if !strings.Contains(plain, "1/1") || !strings.Contains(plain, "ffmpeg-compress") {
			t.Fatalf("expected filtered ffmpeg-compress view, got:\n%s", plain)
		}

		// Parameterized command transitions from ScreenSearch to ScreenForm.
		tm, cmd := tm.Update(tea.KeyPressMsg{Code: tea.KeyEnter})
		if cmd != nil {
			t.Fatal("Enter on parameterized command should open ScreenForm, not quit")
		}
		m = tm.(Model)
		if m.Screen() != ScreenForm {
			t.Fatalf("Screen() = %v, want ScreenForm", m.Screen())
		}
		formPlain := stripANSI(m.View().Content)
		if !strings.Contains(formPlain, "avo / ffmpeg-compress") {
			t.Fatalf("expected form header for ffmpeg-compress, got:\n%s", formPlain)
		}

		// Pressing esc returns to ScreenSearch with prior query preserved.
		tm, cmd = tm.Update(tea.KeyPressMsg{Code: tea.KeyEsc})
		if cmd != nil {
			t.Fatal("Esc on ScreenForm should return to ScreenSearch, not quit")
		}
		m = tm.(Model)
		if m.Screen() != ScreenSearch || m.Query() != "media" {
			t.Fatalf("after esc Screen()=%v Query()=%q, want ScreenSearch & \"media\"", m.Screen(), m.Query())
		}
	})

	t.Run("zero-param command completes immediately on enter", func(t *testing.T) {
		plainCmd := store.Command{
			ID:       "git-fetch",
			Name:     "git-fetch",
			Template: "git fetch --all -p",
		}
		var tm tea.Model = NewModel([]store.Command{plainCmd})
		tm, _ = tm.Update(tea.WindowSizeMsg{Width: 80, Height: 24})

		tm, cmd := tm.Update(tea.KeyPressMsg{Code: tea.KeyEnter})
		if cmd == nil {
			t.Fatal("expected tea.Quit command on Enter for zero-param command")
		}
		m := tm.(Model)
		res := m.Result()
		if res.Cancelled || res.Selected == nil || res.Selected.ID != "git-fetch" {
			t.Fatalf("Result() = %+v, want Selected=git-fetch", res)
		}
		if res.RenderedCommand != "git fetch --all -p" {
			t.Fatalf("RenderedCommand = %q, want %q", res.RenderedCommand, "git fetch --all -p")
		}
		if m.View().Content != "" {
			t.Fatalf("expected empty final view on quit for clean inline teardown, got %q", m.View().Content)
		}
	})

	t.Run("cancel with esc and ctrl+c", func(t *testing.T) {
		for _, msg := range []tea.KeyPressMsg{
			{Code: tea.KeyEsc},
			{Code: 'c', Mod: tea.ModCtrl},
		} {
			var tm tea.Model = NewModel(cmds)
			tm, cmd := tm.Update(msg)
			if cmd == nil {
				t.Fatalf("expected tea.Quit for %q", msg.String())
			}
			m := tm.(Model)
			res := m.Result()
			if !res.Cancelled || res.Selected != nil {
				t.Fatalf("Result() for %q = %+v, want Cancelled=true, Selected=nil", msg.String(), res)
			}
			if m.View().Content != "" {
				t.Fatalf("expected empty view on cancel for %q", msg.String())
			}
		}
	})
}

func TestSearchNavigationScrollingAndEditingKeys(t *testing.T) {
	// Create 12 commands to test viewport scrolling (defaultMaxSearchRows=8).
	cmds := make([]store.Command, 12)
	for i := range cmds {
		cmds[i] = store.Command{
			ID:          fmt.Sprintf("cmd-%02d", i+1),
			Name:        fmt.Sprintf("cmd-%02d", i+1),
			Description: fmt.Sprintf("Command number %d", i+1),
			Template:    fmt.Sprintf("echo %d", i+1),
		}
	}

	var tm tea.Model = NewModel(cmds)
	tm, _ = tm.Update(tea.WindowSizeMsg{Width: 80, Height: 24})

	// Wrap up from 0 -> 11 (12/12).
	tm, _ = tm.Update(tea.KeyPressMsg{Code: tea.KeyUp})
	plain := stripANSI(tm.View().Content)
	if !strings.Contains(plain, "12/12") || !strings.Contains(plain, "❯ cmd-12") {
		t.Fatalf("expected wrap to cmd-12 (12/12), got:\n%s", plain)
	}

	// Wrap down from 11 -> 0 (1/12).
	tm, _ = tm.Update(tea.KeyPressMsg{Code: tea.KeyDown})
	plain = stripANSI(tm.View().Content)
	if !strings.Contains(plain, "1/12") || !strings.Contains(plain, "❯ cmd-01") {
		t.Fatalf("expected wrap back to cmd-01 (1/12), got:\n%s", plain)
	}

	// ctrl+n moves down, pgdown jumps down, pgup returns to top.
	tm, _ = tm.Update(tea.KeyPressMsg{Code: 'n', Mod: tea.ModCtrl})
	if !strings.Contains(stripANSI(tm.View().Content), "2/12") {
		t.Fatalf("expected ctrl+n to move to 2/12")
	}
	tm, _ = tm.Update(tea.KeyPressMsg{Code: tea.KeyPgDown})
	if !strings.Contains(stripANSI(tm.View().Content), "10/12") {
		t.Fatalf("expected pgdown to jump to 10/12, got:\n%s", stripANSI(tm.View().Content))
	}
	tm, _ = tm.Update(tea.KeyPressMsg{Code: tea.KeyPgUp})
	if !strings.Contains(stripANSI(tm.View().Content), "2/12") {
		t.Fatalf("expected pgup to jump back to 2/12, got:\n%s", stripANSI(tm.View().Content))
	}

	// Test query editing: type, paste, space, left/right, backspace, delete, ctrl+w, ctrl+u.
	tm, _ = tm.Update(tea.PasteMsg{Content: "cmd\n05"})
	if got := tm.(Model).Query(); got != "cmd 05" {
		t.Fatalf("after paste Query() = %q, want %q", got, "cmd 05")
	}
	tm, _ = tm.Update(tea.KeyPressMsg{Code: tea.KeyLeft})
	tm, _ = tm.Update(tea.KeyPressMsg{Code: tea.KeyBackspace})
	if got := tm.(Model).Query(); got != "cmd 5" {
		t.Fatalf("after left+backspace Query() = %q, want %q", got, "cmd 5")
	}
	tm, _ = tm.Update(tea.KeyPressMsg{Code: tea.KeyHome})
	tm, _ = tm.Update(tea.KeyPressMsg{Code: tea.KeyDelete})
	if got := tm.(Model).Query(); got != "md 5" {
		t.Fatalf("after home+delete Query() = %q, want %q", got, "md 5")
	}
	tm, _ = tm.Update(tea.KeyPressMsg{Code: tea.KeyEnd})
	tm, _ = tm.Update(tea.KeyPressMsg{Code: 'w', Mod: tea.ModCtrl})
	if got := tm.(Model).Query(); got != "md " {
		t.Fatalf("after end+ctrl+w Query() = %q, want %q", got, "md ")
	}
	tm, _ = tm.Update(tea.KeyPressMsg{Code: 'u', Mod: tea.ModCtrl})
	if got := tm.(Model).Query(); got != "" {
		t.Fatalf("after ctrl+u Query() = %q, want empty", got)
	}
}

func TestSearchEmptyLibraryAndNoMatches(t *testing.T) {
	// Empty library.
	var tm tea.Model = NewModel(nil)
	tm, _ = tm.Update(tea.WindowSizeMsg{Width: 80, Height: 24})
	plain := stripANSI(tm.View().Content)
	if !strings.Contains(plain, "0/0") || !strings.Contains(plain, "No saved commands yet.") {
		t.Fatalf("unexpected empty library view:\n%s", plain)
	}
	// Pressing Enter on empty list should not quit.
	tm, cmd := tm.Update(tea.KeyPressMsg{Code: tea.KeyEnter})
	if cmd != nil {
		t.Fatal("Enter on empty command list should not quit")
	}

	// Non-empty library filtered to 0 matches.
	tm = NewModel(sampleTestCommands())
	tm, _ = tm.Update(tea.WindowSizeMsg{Width: 80, Height: 24})
	for _, r := range "zzzz" {
		tm, _ = tm.Update(keyText(string(r)))
	}
	plain = stripANSI(tm.View().Content)
	if !strings.Contains(plain, "0/5") || !strings.Contains(plain, `No commands matching "zzzz"`) {
		t.Fatalf("unexpected no-match view:\n%s", plain)
	}
	tm, cmd = tm.Update(tea.KeyPressMsg{Code: tea.KeyEnter})
	if cmd != nil {
		t.Fatal("Enter on 0 matches should not quit")
	}
}

func keyText(s string) tea.KeyPressMsg {
	if s == " " {
		return tea.KeyPressMsg{Code: tea.KeySpace, Text: " "}
	}
	r := []rune(s)[0]
	return tea.KeyPressMsg{Code: r, Text: s}
}
