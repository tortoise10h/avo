package ui

import (
	"fmt"
	"image/color"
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

func TestSearchLongNamesAndOptionalPreviewDescription(t *testing.T) {
	cmds := []store.Command{
		{
			ID:          "staging-pod",
			Name:        "Command to access staging pod",
			Description: "Open an interactive shell inside the staging API pod",
			Template:    "kubectl exec -it -n staging {pod} -- sh",
			Params:      []store.Param{{Key: "pod", Type: store.ParamTypeText}},
		},
		{
			ID:       "no-desc-cmd",
			Name:     "SSH tunnel to staging Postgres DB via bastion",
			Template: "ssh -N -L 15432:db.internal:5432 bastion",
		},
	}

	var tm tea.Model = NewModel(cmds)
	tm, _ = tm.Update(tea.WindowSizeMsg{Width: 80, Height: 24})

	// Both long names should appear in full without 20-char truncation.
	plain := stripANSI(tm.View().Content)
	for _, want := range []string{
		"❯ Command to access staging pod",
		"  SSH tunnel to staging Postgres DB via bastion",
		"Open an interactive shell inside the staging API pod",
		"$ kubectl exec -it -n staging {pod} -- sh",
	} {
		if !strings.Contains(plain, want) {
			t.Fatalf("rendered view missing %q\n--- rendered ---\n%s", want, plain)
		}
	}

	// Description must only appear in the bottom preview (below the second divider),
	// not inline on the command list row.
	lines := strings.Split(strings.TrimSuffix(plain, "\n"), "\n")
	for _, line := range lines {
		if strings.Contains(line, "❯ Command to access staging pod") && strings.Contains(line, "Open an interactive shell") {
			t.Fatalf("description should not be rendered inline on the name row: %q", line)
		}
	}

	// Moving to a command with no description should omit the description cleanly
	// and keep exact alignment across narrow and wide widths.
	tm, _ = tm.Update(tea.KeyPressMsg{Code: tea.KeyDown})
	for _, width := range []int{60, 80, 140} {
		tm, _ = tm.Update(tea.WindowSizeMsg{Width: width, Height: 24})
		view := tm.View()
		strippedLines := strings.Split(strings.TrimSuffix(stripANSI(view.Content), "\n"), "\n")
		for i, line := range strippedLines {
			if w := lipgloss.Width(line); w != width {
				t.Errorf("width=%d line %d display width = %d, want %d\nline: %q", width, i, w, width, line)
			}
			if loc := reLeakedANSI.FindString(line); loc != "" {
				t.Errorf("width=%d line %d leaked ANSI %q in %q", width, i, loc, line)
			}
		}

		noDescPlain := stripANSI(view.Content)
		if strings.Contains(noDescPlain, "Open an interactive shell") {
			t.Fatalf("width=%d: unselected command description should not appear:\n%s", width, noDescPlain)
		}
		if !strings.Contains(noDescPlain, "$ ssh -N -L 15432:db.internal:5432 bastion") {
			t.Fatalf("width=%d: expected active command preview:\n%s", width, noDescPlain)
		}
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

func TestSearchCtrlKeyMatching(t *testing.T) {
	cmds := sampleTestCommands()
	ctrlO := tea.KeyPressMsg{Code: 'o', Mod: tea.ModCtrl}
	ctrlY := tea.KeyPressMsg{Code: 'y', Mod: tea.ModCtrl}
	altE := tea.KeyPressMsg{Code: 'e', Mod: tea.ModAlt}
	altPipe := tea.KeyPressMsg{Code: '|', Mod: tea.ModAlt}

	if !isCtrlEditKey(ctrlO) || isCtrlEditKey(altE) {
		t.Fatalf("isCtrlEditKey: want ctrl+o only")
	}
	if !isCtrlPipeKey(ctrlY) || isCtrlPipeKey(altPipe) {
		t.Fatalf("isCtrlPipeKey: want ctrl+y only")
	}

	var tm tea.Model = NewModel(cmds)
	tm, _ = tm.Update(tea.WindowSizeMsg{Width: 80, Height: 24})
	tm, _ = tm.Update(altE)
	if tm.(Model).Screen() != ScreenSearch {
		t.Fatalf("alt+e should not open ScreenEdit, got screen=%v", tm.(Model).Screen())
	}
	tm, _ = tm.Update(altPipe)
	if tm.(Model).Screen() != ScreenSearch {
		t.Fatalf("alt+| should not open pipe flow, got screen=%v", tm.(Model).Screen())
	}
	tm, _ = tm.Update(ctrlO)
	if tm.(Model).Screen() != ScreenEdit {
		t.Fatalf("ctrl+o should open ScreenEdit, got screen=%v", tm.(Model).Screen())
	}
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

func TestAdaptiveLightAndDarkTheme(t *testing.T) {
	t.Cleanup(func() { detectedBGState.Store(0) })

	if !darkBackgroundFromEnv("") {
		t.Fatal("empty COLORFGBG should default to dark")
	}
	if !darkBackgroundFromEnv("15;0") {
		t.Fatal("COLORFGBG=15;0 should detect dark background")
	}
	if darkBackgroundFromEnv("0;15") {
		t.Fatal("COLORFGBG=0;15 should detect light background")
	}
	if darkBackgroundFromEnv("0;default;7") {
		t.Fatal("COLORFGBG=0;default;7 should detect light background")
	}

	m := NewModel(sampleTestCommands())
	if m.Init() == nil {
		t.Fatal("Model.Init() should request terminal background color")
	}

	var tm tea.Model = m
	tm, _ = tm.Update(tea.WindowSizeMsg{Width: 80, Height: 24})

	tm, _ = tm.Update(tea.BackgroundColorMsg{Color: color.RGBA{R: 0xFF, G: 0xFF, B: 0xFF, A: 0xFF}})
	lightModel := tm.(Model)
	if lightModel.styles.Text.GetForeground() != ColorLightText {
		t.Fatalf("light Text foreground = %v, want %v", lightModel.styles.Text.GetForeground(), ColorLightText)
	}
	if lightModel.styles.Muted.GetForeground() != ColorLightMuted {
		t.Fatalf("light Muted foreground = %v, want %v", lightModel.styles.Muted.GetForeground(), ColorLightMuted)
	}
	if lightModel.styles.Dim.GetForeground() != ColorLightDim {
		t.Fatalf("light Dim foreground = %v, want %v", lightModel.styles.Dim.GetForeground(), ColorLightDim)
	}
	if lightModel.styles.Bright.GetForeground() != ColorLightBright {
		t.Fatalf("light Bright foreground = %v, want %v", lightModel.styles.Bright.GetForeground(), ColorLightBright)
	}

	// Verify light mode renders cleanly without alignment or ANSI regressions.
	lightView := stripANSI(lightModel.View().Content)
	for i, line := range strings.Split(strings.TrimSuffix(lightView, "\n"), "\n") {
		if w := lipgloss.Width(line); w != 80 {
			t.Errorf("light view line %d width = %d, want 80", i, w)
		}
	}

	tm, _ = tm.Update(tea.BackgroundColorMsg{Color: color.RGBA{R: 0x12, G: 0x16, B: 0x14, A: 0xFF}})
	darkModel := tm.(Model)
	if darkModel.styles.Text.GetForeground() != ColorText {
		t.Fatalf("dark Text foreground = %v, want %v", darkModel.styles.Text.GetForeground(), ColorText)
	}
	if darkModel.styles.Dim.GetForeground() != ColorDim {
		t.Fatalf("dark Dim foreground = %v, want %v", darkModel.styles.Dim.GetForeground(), ColorDim)
	}
}

func keyText(s string) tea.KeyPressMsg {
	if s == " " {
		return tea.KeyPressMsg{Code: tea.KeySpace, Text: " "}
	}
	r := []rune(s)[0]
	return tea.KeyPressMsg{Code: r, Text: s}
}
