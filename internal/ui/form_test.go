package ui

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	tea "charm.land/bubbletea/v2"
	"charm.land/lipgloss/v2"

	"github.com/tortoise10h/avo/internal/store"
	"github.com/tortoise10h/avo/internal/template"
)

func newFormTestCommand() store.Command {
	return store.Command{
		ID:          "mysql-docker",
		Name:        "mysql-docker",
		Description: "Spin up local MySQL container with custom port & volume",
		Template:    "docker run --name {name} -e MYSQL_ROOT_PASSWORD={password} {detached} -p {dest_port}:3306 {volume} mysql:{image_tag}",
		Confirm:     true,
		Params: []store.Param{
			{Key: "name", Label: "name", Type: store.ParamTypeText, Default: store.StringDefault("mysql-local")},
			{Key: "password", Label: "password", Type: store.ParamTypeText, Default: store.StringDefault("dev-secret-99")},
			{Key: "dest_port", Label: "dest_port", Type: store.ParamTypeCombobox, Default: store.StringDefault("3306"), Options: []string{"3306", "3307", "13306"}},
			{Key: "image_tag", Label: "image_tag", Type: store.ParamTypeSelect, Default: store.StringDefault("8.4"), Options: []string{"8.4", "8.0", "latest"}},
			{Key: "detached", Label: "detached (-d)", Type: store.ParamTypeBoolean, Default: store.BoolDefault(true), Flag: "-d"},
			{Key: "volume", Label: "volume (-v)", Type: store.ParamTypeText, Default: store.StringDefault("mysql-vol:/var/lib/mysql"), Optional: true, Flag: "-v"},
		},
	}
}

func TestFormTextComboboxSelectBooleanAndOptionalToggle(t *testing.T) {
	cmd := newFormTestCommand()
	var tm tea.Model = NewModel([]store.Command{cmd})
	tm, _ = tm.Update(tea.WindowSizeMsg{Width: 100, Height: 28})

	// Enter opens ScreenForm for mysql-docker.
	tm, teaCmd := tm.Update(tea.KeyPressMsg{Code: tea.KeyEnter})
	if teaCmd != nil {
		t.Fatal("Enter should open ScreenForm, not quit")
	}
	if tm.(Model).Screen() != ScreenForm {
		t.Fatalf("Screen() = %v, want ScreenForm", tm.(Model).Screen())
	}

	// 1. Text field (name): replace default "mysql-local" with "mysql-staging".
	tm, _ = tm.Update(tea.KeyPressMsg{Code: 'u', Mod: tea.ModCtrl})
	for _, r := range "mysql-staging" {
		tm, _ = tm.Update(keyText(string(r)))
	}
	plain := stripANSI(tm.View().Content)
	if !strings.Contains(plain, "mysql-staging") {
		t.Fatalf("expected live preview to include mysql-staging:\n%s", plain)
	}

	// 2. Move down past password -> dest_port (combobox).
	tm, _ = tm.Update(tea.KeyPressMsg{Code: tea.KeyDown}) // password
	tm, _ = tm.Update(tea.KeyPressMsg{Code: tea.KeyDown}) // dest_port

	plain = stripANSI(tm.View().Content)
	// Untouched combobox shows all presets even though default "3306" is filled.
	if !strings.Contains(plain, "3306") || !strings.Contains(plain, "3307") || !strings.Contains(plain, "13306") {
		t.Fatalf("expected untouched combobox dropdown to show all presets:\n%s", plain)
	}
	// Contextual footer on combobox (required, unselected) shows ↑↓ preset, tab field, and ↵ confirm.
	if !strings.Contains(plain, "↑↓ preset") || !strings.Contains(plain, "tab field") || !strings.Contains(plain, "↵ confirm") || strings.Contains(plain, "space exclude") || strings.Contains(plain, "space include") {
		t.Fatalf("expected contextual footer for required combobox:\n%s", plain)
	}

	// Step into presets with Down twice: 3306 -> 3307 (live preview updates, footer switches to ↵ select).
	tm, _ = tm.Update(tea.KeyPressMsg{Code: tea.KeyDown})
	tm, _ = tm.Update(tea.KeyPressMsg{Code: tea.KeyDown})
	plain = stripANSI(tm.View().Content)
	if !strings.Contains(plain, "-p 3307:3306") {
		t.Fatalf("expected combobox down selection to preview 3307 cleanly without fake spaces:\n%s", plain)
	}
	if !strings.Contains(plain, "↵ select") {
		t.Fatalf("expected footer to show ↵ select while preset is highlighted:\n%s", plain)
	}
	// Quiet unfocused rows: unfocused select (image_tag) should not display unselected options,
	// and unfocused boolean (detached) shows plain "on" without checkbox clutter.
	if strings.Contains(plain, "8.0") || strings.Contains(plain, "latest") {
		t.Fatalf("unfocused select should collapse to current value only:\n%s", plain)
	}
	if strings.Contains(plain, "[✓]") || !strings.Contains(plain, "detached (-d)     on") {
		t.Fatalf("unfocused boolean should render cleanly without checkbox:\n%s", plain)
	}

	// Type custom free-text value in combobox ("4406") -> no preset matches, live preview uses custom value.
	tm, _ = tm.Update(tea.KeyPressMsg{Code: 'u', Mod: tea.ModCtrl})
	for _, r := range "4406" {
		tm, _ = tm.Update(keyText(string(r)))
	}
	plain = stripANSI(tm.View().Content)
	if !strings.Contains(plain, "-p 4406:3306") || !strings.Contains(plain, "No matching presets") {
		t.Fatalf("expected custom combobox value and no-matching-presets hint:\n%s", plain)
	}

	// Clear and fuzzy-search for "7" -> filters to "3307", pick with Down + Enter -> commits & advances to image_tag.
	tm, _ = tm.Update(tea.KeyPressMsg{Code: 'u', Mod: tea.ModCtrl})
	tm, _ = tm.Update(keyText("7"))
	tm, _ = tm.Update(tea.KeyPressMsg{Code: tea.KeyDown})
	tm, teaCmd = tm.Update(tea.KeyPressMsg{Code: tea.KeyEnter})
	if teaCmd != nil {
		t.Fatal("Enter on highlighted combobox preset should commit and advance, not submit")
	}
	if got := tm.(Model).form.FocusedKey(); got != "image_tag" {
		t.Fatalf("after picking combobox preset, FocusedKey() = %q, want %q", got, "image_tag")
	}

	// 3. On image_tag (select): cycle right 8.4 -> 8.0 -> latest.
	tm, _ = tm.Update(tea.KeyPressMsg{Code: tea.KeyRight})
	tm, _ = tm.Update(keyText("l")) // vim 'l' also cycles right on select

	// 4. Move down to detached (-d) (boolean): toggle OFF with space -> crossed out & off.
	tm, _ = tm.Update(tea.KeyPressMsg{Code: tea.KeyDown})
	tm, _ = tm.Update(keyText(" "))
	raw := tm.View().Content
	plain = stripANSI(raw)
	if !strings.Contains(plain, "detached (-d)     off") || !strings.Contains(plain, "space include") {
		t.Fatalf("expected boolean toggle OFF to show off and space include:\n%s", plain)
	}
	if !strings.Contains(raw, "\x1b[") || !strings.Contains(raw, "9m") {
		t.Fatalf("expected ANSI strikethrough (SGR 9) on excluded field label")
	}

	// 5. Move down to volume (-v) (optional flag+value): toggle OFF with space.
	tm, _ = tm.Update(tea.KeyPressMsg{Code: tea.KeyDown})
	tm, _ = tm.Update(keyText(" "))
	plain = stripANSI(tm.View().Content)
	if !strings.Contains(plain, "volume (-v)       mysql-vol:/var/lib/mysql") || !strings.Contains(plain, "space include") {
		t.Fatalf("expected optional flag+value toggle OFF with space include:\n%s", plain)
	}

	// Submit with Enter -> transitions to ScreenConfirm because Confirm=true.
	tm, teaCmd = tm.Update(tea.KeyPressMsg{Code: tea.KeyEnter})
	if teaCmd != nil {
		t.Fatal("expected transition to ScreenConfirm before quit when Confirm=true")
	}
	if tm.(Model).Screen() != ScreenConfirm {
		t.Fatalf("Screen() = %v, want ScreenConfirm", tm.(Model).Screen())
	}

	// Confirm with Enter -> quits with final RenderedCommand.
	tm, teaCmd = tm.Update(tea.KeyPressMsg{Code: tea.KeyEnter})
	if teaCmd == nil {
		t.Fatal("expected tea.Quit on Enter in ScreenConfirm")
	}

	res := tm.(Model).Result()
	wantCmd := "docker run --name mysql-staging -e MYSQL_ROOT_PASSWORD=dev-secret-99 -p 3307:3306 mysql:latest"
	if res.RenderedCommand != wantCmd {
		t.Fatalf("RenderedCommand =\n  %q\nwant:\n  %q", res.RenderedCommand, wantCmd)
	}
	if res.Input.Enabled["detached"] || res.Input.Enabled["volume"] {
		t.Fatalf("expected detached and volume disabled in Input.Enabled, got %+v", res.Input.Enabled)
	}
}

func TestFormOptionalTextAutoEnablesOnTypingAndComboboxCustomValue(t *testing.T) {
	cmd := store.Command{
		ID:       "curl-test",
		Name:     "curl-test",
		Template: `curl {auth} {port} {url}`,
		Params: []store.Param{
			{Key: "auth", Label: "bearer token", Type: store.ParamTypeText, Optional: true, Format: `-H "Authorization: Bearer {value}"`},
			{Key: "port", Label: "port", Type: store.ParamTypeCombobox, Default: store.StringDefault("8080"), Options: []string{"8080", "9090"}, Optional: true, Format: "--port={value}"},
			{Key: "url", Label: "url", Type: store.ParamTypeText, Default: store.StringDefault("https://example.com")},
		},
	}

	var tm tea.Model = NewModel([]store.Command{cmd})
	tm, _ = tm.Update(tea.WindowSizeMsg{Width: 100, Height: 24})
	tm, _ = tm.Update(tea.KeyPressMsg{Code: tea.KeyEnter}) // open form

	// auth starts disabled (no default). Typing directly auto-enables it.
	for _, r := range "tok123" {
		tm, _ = tm.Update(keyText(string(r)))
	}

	// Move to optional combobox port, enter custom value "7777".
	tm, _ = tm.Update(tea.KeyPressMsg{Code: tea.KeyDown})
	tm, _ = tm.Update(tea.KeyPressMsg{Code: 'u', Mod: tea.ModCtrl})
	for _, r := range "7777" {
		tm, _ = tm.Update(keyText(string(r)))
	}

	tm, teaCmd := tm.Update(tea.KeyPressMsg{Code: tea.KeyEnter})
	if teaCmd == nil {
		t.Fatal("expected form submit")
	}
	res := tm.(Model).Result()
	want := `curl -H "Authorization: Bearer tok123" --port=7777 https://example.com`
	if res.RenderedCommand != want {
		t.Fatalf("RenderedCommand = %q, want %q", res.RenderedCommand, want)
	}
}

func TestFormValidationBlocksMissingRequiredAndJumpsFocus(t *testing.T) {
	cmd := store.Command{
		ID:       "pg-dump",
		Name:     "pg-dump",
		Template: "pg_dump -h {host} {database} > {output}",
		Params: []store.Param{
			{Key: "host", Type: store.ParamTypeText, Default: store.StringDefault("localhost")},
			{Key: "database", Type: store.ParamTypeText}, // required, no default
			{Key: "output", Type: store.ParamTypeText, Default: store.StringDefault("backup.sql")},
		},
	}

	var tm tea.Model = NewModel([]store.Command{cmd})
	tm, _ = tm.Update(tea.WindowSizeMsg{Width: 90, Height: 24})
	tm, _ = tm.Update(tea.KeyPressMsg{Code: tea.KeyEnter}) // open form (focused on host)

	// Press Enter while database is empty -> should NOT submit, should jump focus to database.
	tm, teaCmd := tm.Update(tea.KeyPressMsg{Code: tea.KeyEnter})
	if teaCmd != nil {
		t.Fatal("Enter with missing required field must not submit")
	}
	m := tm.(Model)
	if m.form.FocusedKey() != "database" {
		t.Fatalf("FocusedKey() = %q, want %q", m.form.FocusedKey(), "database")
	}
	plain := stripANSI(m.View().Content)
	if !strings.Contains(plain, "required") {
		t.Fatalf("expected inline required hint on empty required field:\n%s", plain)
	}

	// Type database name and submit.
	for _, r := range "app_prod" {
		tm, _ = tm.Update(keyText(string(r)))
	}
	tm, teaCmd = tm.Update(tea.KeyPressMsg{Code: tea.KeyEnter})
	if teaCmd == nil {
		t.Fatal("expected submit after filling missing required field")
	}
	if got, want := tm.(Model).Result().RenderedCommand, "pg_dump -h localhost app_prod > backup.sql"; got != want {
		t.Fatalf("RenderedCommand = %q, want %q", got, want)
	}
}

func TestDiscoverFilesAndFuzzyFilePickerFlow(t *testing.T) {
	dir := t.TempDir()

	// Create fixture files, nested dirs, and ignored dirs.
	mustWrite := func(rel string, size int) {
		t.Helper()
		full := filepath.Join(dir, filepath.FromSlash(rel))
		if err := os.MkdirAll(filepath.Dir(full), 0o755); err != nil {
			t.Fatalf("MkdirAll(%q): %v", full, err)
		}
		if err := os.WriteFile(full, make([]byte, size), 0o600); err != nil {
			t.Fatalf("WriteFile(%q): %v", full, err)
		}
	}

	mustWrite("avo-demo-final.mov", 2048)
	mustWrite("avo-tui-walkthrough.mp4", 1024)
	mustWrite("notes/readme.md", 512)
	mustWrite(".git/HEAD", 32)
	mustWrite("node_modules/pkg/index.js", 64)

	discovered := discoverFiles(dir, defaultFileWalkDepth, defaultFileWalkMaxItem)
	for _, e := range discovered {
		if strings.Contains(e.Path, ".git") || strings.Contains(e.Path, "node_modules") {
			t.Fatalf("discoverFiles() should ignore noisy dirs, got %q", e.Path)
		}
	}

	hasDir := false
	hasDemo := false
	for _, e := range discovered {
		if e.Path == "./notes/" && e.IsDir && e.SizeLabel == "dir" {
			hasDir = true
		}
		if e.Path == "./avo-demo-final.mov" && !e.IsDir && e.SizeLabel == "2.0 KB" {
			hasDemo = true
		}
	}
	if !hasDir || !hasDemo {
		t.Fatalf("discoverFiles() missing expected entries, got %+v", discovered)
	}

	// Test interactive file fuzzy picker inside ScreenForm.
	ffmpegCmd := store.Command{
		ID:       "ffmpeg-compress",
		Name:     "ffmpeg-compress",
		Template: "ffmpeg -i {input} {resolution} {output}",
		Params: []store.Param{
			{Key: "input", Label: "input", Type: store.ParamTypeFile},
			{Key: "resolution", Label: "resolution", Type: store.ParamTypeSelect, Default: store.StringDefault("1080:-2"), Options: []string{"1080:-2", "720:-2", "480:-2"}, Format: "-vf scale={value}"},
			{Key: "output", Label: "output", Type: store.ParamTypeText, Default: store.StringDefault("compressed.mp4")},
		},
	}

	m := NewModel([]store.Command{ffmpegCmd})
	m.fileRoot = dir
	var tm tea.Model = m
	tm, _ = tm.Update(tea.WindowSizeMsg{Width: 100, Height: 28})
	tm, _ = tm.Update(tea.KeyPressMsg{Code: tea.KeyEnter}) // open form -> file picker opens immediately

	// Type "avo" to fuzzy filter files.
	for _, r := range "avo" {
		tm, _ = tm.Update(keyText(string(r)))
	}
	plain := stripANSI(tm.View().Content)
	if !strings.Contains(plain, "./avo-demo-final.mov") || !strings.Contains(plain, "./avo-tui-walkthrough.mp4") {
		t.Fatalf("expected fuzzy-matched avo media files in picker:\n%s", plain)
	}
	if strings.Contains(plain, "readme.md") {
		t.Fatalf("non-matching file readme.md should be filtered out:\n%s", plain)
	}
	if !strings.Contains(plain, "↑↓ file") {
		t.Fatalf("expected file picker contextual help footer:\n%s", plain)
	}

	// Move down to select second match (./avo-tui-walkthrough.mp4) and verify live preview updates.
	tm, _ = tm.Update(tea.KeyPressMsg{Code: tea.KeyDown})
	plain = stripANSI(tm.View().Content)
	if !strings.Contains(plain, "./avo-tui-walkthrough.mp4") {
		t.Fatalf("expected live preview to reflect highlighted file:\n%s", plain)
	}

	// Press Enter to pick the file -> commits value and advances to resolution field.
	tm, teaCmd := tm.Update(tea.KeyPressMsg{Code: tea.KeyEnter})
	if teaCmd != nil {
		t.Fatal("Enter in file picker should select file and advance, not submit")
	}
	if got := tm.(Model).form.FocusedKey(); got != "resolution" {
		t.Fatalf("after picking file, FocusedKey() = %q, want %q", got, "resolution")
	}

	// Change resolution to 720:-2 and submit form.
	tm, _ = tm.Update(tea.KeyPressMsg{Code: tea.KeyRight})
	tm, teaCmd = tm.Update(tea.KeyPressMsg{Code: tea.KeyEnter})
	if teaCmd == nil {
		t.Fatal("expected form submit on Enter")
	}
	want := "ffmpeg -i ./avo-tui-walkthrough.mp4 -vf scale=720:-2 compressed.mp4"
	if got := tm.(Model).Result().RenderedCommand; got != want {
		t.Fatalf("RenderedCommand = %q, want %q", got, want)
	}
}

func TestFilePickerAllowsSelectingDirectoryAndCustomPath(t *testing.T) {
	dir := t.TempDir()
	if err := os.MkdirAll(filepath.Join(dir, "assets"), 0o755); err != nil {
		t.Fatalf("MkdirAll: %v", err)
	}

	cmd := store.Command{
		ID:       "tar-dir",
		Name:     "tar-dir",
		Template: "tar -czf out.tar.gz {target}",
		Params: []store.Param{
			{Key: "target", Type: store.ParamTypeFile},
		},
	}

	t.Run("select directory", func(t *testing.T) {
		m := NewModel([]store.Command{cmd})
		m.fileRoot = dir
		var tm tea.Model = m
		tm, _ = tm.Update(tea.WindowSizeMsg{Width: 80, Height: 24})
		tm, _ = tm.Update(tea.KeyPressMsg{Code: tea.KeyEnter}) // open form

		// Enter picks ./assets/ and closes picker (single field); second Enter submits.
		tm, teaCmd := tm.Update(tea.KeyPressMsg{Code: tea.KeyEnter})
		if teaCmd != nil {
			t.Fatal("first Enter on single file field should commit file and close picker")
		}
		tm, teaCmd = tm.Update(tea.KeyPressMsg{Code: tea.KeyEnter})
		if teaCmd == nil {
			t.Fatal("second Enter should submit form")
		}
		if got, want := tm.(Model).Result().RenderedCommand, "tar -czf out.tar.gz ./assets/"; got != want {
			t.Fatalf("RenderedCommand = %q, want %q", got, want)
		}
	})

	t.Run("custom non-matching path", func(t *testing.T) {
		m := NewModel([]store.Command{cmd})
		m.fileRoot = dir
		var tm tea.Model = m
		tm, _ = tm.Update(tea.WindowSizeMsg{Width: 80, Height: 24})
		tm, _ = tm.Update(tea.KeyPressMsg{Code: tea.KeyEnter}) // open form

		for _, r := range "custom-folder" {
			tm, _ = tm.Update(keyText(string(r)))
		}
		plain := stripANSI(tm.View().Content)
		if !strings.Contains(plain, "No matching files") {
			t.Fatalf("expected no-matching-files hint:\n%s", plain)
		}

		// Enter commits custom typed path; second Enter submits.
		tm, _ = tm.Update(tea.KeyPressMsg{Code: tea.KeyEnter})
		tm, teaCmd := tm.Update(tea.KeyPressMsg{Code: tea.KeyEnter})
		if teaCmd == nil {
			t.Fatal("expected submit with custom path")
		}
		if got, want := tm.(Model).Result().RenderedCommand, "tar -czf out.tar.gz custom-folder"; got != want {
			t.Fatalf("RenderedCommand = %q, want %q", got, want)
		}
	})
}

func TestFormAndFilePickerAlignmentAndNoLeakedANSIAcrossWidths(t *testing.T) {
	dir := t.TempDir()
	for _, rel := range []string{
		"avo-demo-final.mov",
		"very-long-nested-directory-name/another-deep-folder/super-long-video-capture-filename-2026-12-16.mkv",
	} {
		full := filepath.Join(dir, filepath.FromSlash(rel))
		if err := os.MkdirAll(filepath.Dir(full), 0o755); err != nil {
			t.Fatalf("MkdirAll: %v", err)
		}
		if err := os.WriteFile(full, make([]byte, 4096), 0o600); err != nil {
			t.Fatalf("WriteFile: %v", err)
		}
	}

	cmds := []store.Command{
		newFormTestCommand(),
		{
			ID:       "ffmpeg-compress",
			Name:     "ffmpeg-compress",
			Template: "ffmpeg -i {input} {resolution} {output}",
			Params: []store.Param{
				{Key: "input", Label: "input", Type: store.ParamTypeFile},
				{Key: "resolution", Label: "resolution", Type: store.ParamTypeSelect, Default: store.StringDefault("1080:-2"), Options: []string{"1080:-2", "720:-2", "480:-2", "360:-2", "240:-2"}, Format: "-vf scale={value}"},
				{Key: "output", Label: "output", Type: store.ParamTypeText, Default: store.StringDefault("very-long-output-filename-for-narrow-width-alignment-check.mp4")},
			},
		},
	}

	cases := []struct {
		name      string
		cmdIndex  int
		width     int
		wantOuter int
		focusMove int
	}{
		{name: "form narrow floor 48->60", cmdIndex: 0, width: 48, wantOuter: 60, focusMove: 0},
		{name: "form 60 cols combobox", cmdIndex: 0, width: 60, wantOuter: 60, focusMove: 2},
		{name: "form 80 cols select", cmdIndex: 0, width: 80, wantOuter: 80, focusMove: 3},
		{name: "form 140 cols optional flag+val", cmdIndex: 0, width: 140, wantOuter: 140, focusMove: 5},
		{name: "file picker 60 cols", cmdIndex: 1, width: 60, wantOuter: 60, focusMove: 0},
		{name: "file picker 80 cols", cmdIndex: 1, width: 80, wantOuter: 80, focusMove: 0},
		{name: "file picker 140 cols", cmdIndex: 1, width: 140, wantOuter: 140, focusMove: 0},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			m := NewModel([]store.Command{cmds[tc.cmdIndex]})
			m.fileRoot = dir
			var tm tea.Model = m
			tm, _ = tm.Update(tea.WindowSizeMsg{Width: tc.width, Height: 24})
			tm, _ = tm.Update(tea.KeyPressMsg{Code: tea.KeyEnter}) // open form

			for range tc.focusMove {
				tm, _ = tm.Update(tea.KeyPressMsg{Code: tea.KeyTab})
			}

			view := tm.View()
			if view.AltScreen {
				t.Fatal("AltScreen must remain false on ScreenForm")
			}

			raw := strings.TrimSuffix(view.Content, "\n")
			lines := strings.Split(raw, "\n")
			if len(lines) < 6 {
				t.Fatalf("expected full bordered form frame, got %d lines", len(lines))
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

func TestHighlightRenderedSinglePass(t *testing.T) {
	s := DefaultStyles()
	cmd := newFormTestCommand()
	in := template.NewInput(cmd)
	in.Values["name"] = "mysql-staging"
	in.Suffix = "| cat"

	res := template.Render(cmd, in)
	rendered := highlightRendered(cmd, res, in, "name", s)
	plain := stripANSI(rendered)

	if loc := reLeakedANSI.FindString(plain); loc != "" {
		t.Fatalf("leaked ANSI fragment %q in %q", loc, plain)
	}
	// Focused token highlights cleanly in place without injecting extra spaces.
	want := "docker run --name mysql-staging -e MYSQL_ROOT_PASSWORD=dev-secret-99 -d -p 3306:3306 -v mysql-vol:/var/lib/mysql mysql:8.4 | cat"
	if plain != want {
		t.Fatalf("highlightRendered() stripped =\n  %q\nwant:\n  %q", plain, want)
	}
}

func TestSelectSlidingWindowMaxThreeWithArrows(t *testing.T) {
	s := DefaultStyles()

	t.Run("4 options cap at 3 with directional arrows", func(t *testing.T) {
		p := store.Param{
			Key:     "env",
			Type:    store.ParamTypeSelect,
			Options: []string{"alpha", "bravo", "charlie", "delta"},
		}

		cases := []struct {
			selected string
			want     []string
			forbid   []string
		}{
			{selected: "alpha", want: []string{"alpha", "bravo", "charlie", "›"}, forbid: []string{"‹", "delta"}},
			{selected: "bravo", want: []string{"alpha", "bravo", "charlie", "›"}, forbid: []string{"‹", "delta"}},
			{selected: "charlie", want: []string{"‹", "bravo", "charlie", "delta"}, forbid: []string{"›", "alpha"}},
			{selected: "delta", want: []string{"‹", "bravo", "charlie", "delta"}, forbid: []string{"›", "alpha"}},
		}

		for _, tc := range cases {
			f := formField{param: p, selected: tc.selected, enabled: true}
			plain := stripANSI(renderSelectControl(f, s, 80))
			for _, w := range tc.want {
				if !strings.Contains(plain, w) {
					t.Errorf("selected=%q: rendered %q missing %q", tc.selected, plain, w)
				}
			}
			for _, bad := range tc.forbid {
				if strings.Contains(plain, bad) {
					t.Errorf("selected=%q: rendered %q should not contain %q", tc.selected, plain, bad)
				}
			}
		}
	})

	t.Run("15 regions stay capped at 3 and aligned across 60/80/140 cols", func(t *testing.T) {
		regions := []string{
			"us-east-1", "us-east-2", "us-west-1", "us-west-2", "eu-west-1",
			"eu-west-2", "eu-central-1", "eu-north-1", "ap-southeast-1", "ap-southeast-2",
			"ap-northeast-1", "ap-northeast-2", "ap-south-1", "ca-central-1", "sa-east-1",
		}
		cmd := store.Command{
			ID:       "aws-ec2-list",
			Name:     "aws-ec2-list",
			Template: "aws ec2 describe-instances --region {region}",
			Params: []store.Param{
				{Key: "region", Label: "region", Type: store.ParamTypeSelect, Default: store.StringDefault("ap-southeast-1"), Options: regions},
			},
		}

		for _, width := range []int{60, 80, 140} {
			var tm tea.Model = NewModel([]store.Command{cmd})
			tm, _ = tm.Update(tea.WindowSizeMsg{Width: width, Height: 24})
			tm, _ = tm.Update(tea.KeyPressMsg{Code: tea.KeyEnter}) // open form

			view := tm.View()
			raw := strings.TrimSuffix(view.Content, "\n")
			lines := strings.Split(raw, "\n")
			for i, line := range lines {
				if w := lipgloss.Width(line); w != width {
					t.Errorf("width=%d line %d display width=%d, want %d\nline: %q", width, i, w, width, stripANSI(line))
				}
				stripped := stripANSI(line)
				if loc := reLeakedANSI.FindString(stripped); loc != "" {
					t.Errorf("width=%d line %d leaked ANSI %q", width, i, loc)
				}
			}

			plain := stripANSI(view.Content)
			if !strings.Contains(plain, "‹") || !strings.Contains(plain, "›") {
				t.Fatalf("width=%d: expected both ‹ and › arrows for middle region:\n%s", width, plain)
			}
			// On wide 140 cols, still capped at max 3 options around ap-southeast-1.
			if width == 140 {
				if !strings.Contains(plain, "eu-north-1") || !strings.Contains(plain, "ap-southeast-1") || !strings.Contains(plain, "ap-southeast-2") {
					t.Fatalf("width=140: expected 3-item window around ap-southeast-1:\n%s", plain)
				}
				if strings.Contains(plain, "eu-central-1") || strings.Contains(plain, "ap-northeast-1") {
					t.Fatalf("width=140: should show at most 3 options, got:\n%s", plain)
				}
			}
		}
	})
}

func TestComboboxFuzzySearchCustomValueAndNavigation(t *testing.T) {
	regions := []string{
		"us-east-1", "us-east-2", "us-west-1", "us-west-2", "eu-west-1",
		"eu-west-2", "eu-central-1", "eu-north-1", "ap-southeast-1", "ap-southeast-2",
		"ap-northeast-1", "ap-northeast-2", "ap-south-1", "ca-central-1", "sa-east-1",
	}

	t.Run("fuzzy search, custom value protection, cursor arrows, and single-field flow", func(t *testing.T) {
		cmd := store.Command{
			ID:       "aws-ec2",
			Name:     "aws-ec2",
			Template: "aws ec2 describe-instances --region {region}",
			Params: []store.Param{
				{Key: "region", Label: "region", Type: store.ParamTypeCombobox, Default: store.StringDefault("us-east-1"), Options: regions},
			},
		}

		var tm tea.Model = NewModel([]store.Command{cmd})
		tm, _ = tm.Update(tea.WindowSizeMsg{Width: 90, Height: 24})
		tm, _ = tm.Update(tea.KeyPressMsg{Code: tea.KeyEnter}) // open form (combobox opens with all presets)

		// Untouched default shows full preset list (first page) without filtering down to us-east-1 only.
		plain := stripANSI(tm.View().Content)
		if !strings.Contains(plain, "us-east-1") || !strings.Contains(plain, "us-east-2") || !strings.Contains(plain, "eu-west-1") {
			t.Fatalf("expected untouched combobox to list multiple presets:\n%s", plain)
		}

		// Clear default and type "eu" -> fuzzy-filters to EU regions, hides US regions.
		tm, _ = tm.Update(tea.KeyPressMsg{Code: 'u', Mod: tea.ModCtrl})
		for _, r := range "eu" {
			tm, _ = tm.Update(keyText(string(r)))
		}
		plain = stripANSI(tm.View().Content)
		if !strings.Contains(plain, "eu-west-1") || !strings.Contains(plain, "eu-central-1") {
			t.Fatalf("expected fuzzy filter 'eu' to match EU regions:\n%s", plain)
		}
		if strings.Contains(plain, "us-east-1") {
			t.Fatalf("expected non-matching us-east-1 to be filtered out:\n%s", plain)
		}
		// While unselected (cursor=-1), live preview must show exact typed text "eu", not "eu-west-1".
		if !strings.Contains(plain, "--region eu") || strings.Contains(plain, "--region eu-west-1") {
			t.Fatalf("expected live preview to keep typed custom text until user arrows down:\n%s", plain)
		}

		// Down highlights top match (eu-west-1) and previews it; Up returns to typed text ("eu").
		tm, _ = tm.Update(tea.KeyPressMsg{Code: tea.KeyDown})
		plain = stripANSI(tm.View().Content)
		if !strings.Contains(plain, "--region eu-west-1") || !strings.Contains(plain, "↵ select") {
			t.Fatalf("expected Down to highlight eu-west-1 and preview it:\n%s", plain)
		}
		tm, _ = tm.Update(tea.KeyPressMsg{Code: tea.KeyUp})
		plain = stripANSI(tm.View().Content)
		if !strings.Contains(plain, "--region eu") || !strings.Contains(plain, "↵ run") {
			t.Fatalf("expected Up from first preset to return to custom typed input:\n%s", plain)
		}

		// Left/Right arrows move cursor inside combobox input text cleanly.
		tm, _ = tm.Update(tea.KeyPressMsg{Code: 'u', Mod: tea.ModCtrl})
		for _, r := range "e-1" {
			tm, _ = tm.Update(keyText(string(r)))
		}
		tm, _ = tm.Update(tea.KeyPressMsg{Code: tea.KeyLeft})
		tm, _ = tm.Update(tea.KeyPressMsg{Code: tea.KeyLeft})
		tm, _ = tm.Update(keyText("u")) // "e-1" -> "eu-1"
		plain = stripANSI(tm.View().Content)
		if !strings.Contains(plain, "--region eu-1") || !strings.Contains(plain, "eu-west-1") {
			t.Fatalf("expected Left arrow cursor editing to produce 'eu-1' and fuzzy-match eu-west-1:\n%s", plain)
		}

		// Multi-term fuzzy search: "eu cen" narrows strictly to eu-central-1.
		tm, _ = tm.Update(tea.KeyPressMsg{Code: 'u', Mod: tea.ModCtrl})
		for _, r := range "eu cen" {
			tm, _ = tm.Update(keyText(string(r)))
		}
		plain = stripANSI(tm.View().Content)
		if !strings.Contains(plain, "eu-central-1") || strings.Contains(plain, "eu-west-1") {
			t.Fatalf("expected multi-term query 'eu cen' to match only eu-central-1:\n%s", plain)
		}

		// Down + Enter commits eu-central-1 and closes dropdown (single field); second Enter submits.
		tm, _ = tm.Update(tea.KeyPressMsg{Code: tea.KeyDown})
		tm, teaCmd := tm.Update(tea.KeyPressMsg{Code: tea.KeyEnter})
		if teaCmd != nil {
			t.Fatal("Enter on highlighted preset in single-field form should commit and close dropdown before submitting")
		}
		// Down on closed single-field combobox re-opens dropdown; Up returns to input.
		tm, _ = tm.Update(tea.KeyPressMsg{Code: tea.KeyDown})
		if !tm.(Model).form.fields[0].comboOpen {
			t.Fatal("expected Down on closed single-field combobox to re-open dropdown")
		}
		tm, _ = tm.Update(tea.KeyPressMsg{Code: tea.KeyUp})
		tm, teaCmd = tm.Update(tea.KeyPressMsg{Code: tea.KeyEnter})
		if teaCmd == nil {
			t.Fatal("expected Enter when unselected to submit committed value")
		}
		want := "aws ec2 describe-instances --region eu-central-1"
		if got := tm.(Model).Result().RenderedCommand; got != want {
			t.Fatalf("RenderedCommand = %q, want %q", got, want)
		}
	})

	t.Run("pressing Enter with partial prefix submits exact custom text", func(t *testing.T) {
		cmd := store.Command{
			ID:       "deploy",
			Name:     "deploy",
			Template: "deploy --env {env}",
			Params: []store.Param{
				{Key: "env", Label: "env", Type: store.ParamTypeCombobox, Options: []string{"prod-us-east-1", "prod-eu-west-1", "staging"}},
			},
		}

		var tm tea.Model = NewModel([]store.Command{cmd})
		tm, _ = tm.Update(tea.WindowSizeMsg{Width: 80, Height: 24})
		tm, _ = tm.Update(tea.KeyPressMsg{Code: tea.KeyEnter})

		// Type "prod" (matches 2 presets) and press Enter directly without arrowing down.
		for _, r := range "prod" {
			tm, _ = tm.Update(keyText(string(r)))
		}
		tm, teaCmd := tm.Update(tea.KeyPressMsg{Code: tea.KeyEnter})
		if teaCmd == nil {
			t.Fatal("expected Enter without highlighted preset to submit exact custom text")
		}
		if got, want := tm.(Model).Result().RenderedCommand, "deploy --env prod"; got != want {
			t.Fatalf("RenderedCommand = %q, want %q", got, want)
		}
	})

	t.Run("Tab commits highlighted preset and optional combobox toggles cleanly", func(t *testing.T) {
		cmd := store.Command{
			ID:       "kubectl-logs",
			Name:     "kubectl-logs",
			Template: "kubectl logs {ns} {pod}",
			Params: []store.Param{
				{Key: "ns", Label: "namespace", Type: store.ParamTypeCombobox, Optional: true, Flag: "-n", Options: []string{"default", "kube-system", "payments-prod", "payments-staging"}},
				{Key: "pod", Label: "pod", Type: store.ParamTypeText, Default: store.StringDefault("api-0")},
			},
		}

		var tm tea.Model = NewModel([]store.Command{cmd})
		tm, _ = tm.Update(tea.WindowSizeMsg{Width: 90, Height: 24})
		tm, _ = tm.Update(tea.KeyPressMsg{Code: tea.KeyEnter})

		// Optional combobox without default starts disabled; typing auto-enables and filters.
		for _, r := range "pay" {
			tm, _ = tm.Update(keyText(string(r)))
		}
		tm, _ = tm.Update(tea.KeyPressMsg{Code: tea.KeyDown}) // payments-prod
		tm, _ = tm.Update(tea.KeyPressMsg{Code: tea.KeyDown}) // payments-staging
		// Tab commits payments-staging and moves focus to pod.
		tm, _ = tm.Update(tea.KeyPressMsg{Code: tea.KeyTab})
		if got := tm.(Model).form.FocusedKey(); got != "pod" {
			t.Fatalf("after Tab, FocusedKey() = %q, want %q", got, "pod")
		}
		tm, teaCmd := tm.Update(tea.KeyPressMsg{Code: tea.KeyEnter})
		if teaCmd == nil {
			t.Fatal("expected submit on Enter")
		}
		want := "kubectl logs -n payments-staging api-0"
		if got := tm.(Model).Result().RenderedCommand; got != want {
			t.Fatalf("RenderedCommand = %q, want %q", got, want)
		}
	})

	t.Run("alignment and no leaked ANSI across narrow and wide widths", func(t *testing.T) {
		longOptions := append(regions, "super-long-custom-kubernetes-namespace-production-eu-central-cluster-01")
		cmd := store.Command{
			ID:       "aws-long",
			Name:     "aws-long",
			Template: "aws ec2 describe-instances --region {region}",
			Params: []store.Param{
				{Key: "region", Label: "region", Type: store.ParamTypeCombobox, Default: store.StringDefault("ap-southeast-1"), Options: longOptions},
			},
		}

		for _, tc := range []struct {
			width     int
			wantOuter int
			query     string
		}{
			{width: 48, wantOuter: 60, query: ""},
			{width: 60, wantOuter: 60, query: "super"},
			{width: 80, wantOuter: 80, query: "eu"},
			{width: 140, wantOuter: 140, query: "zzzz-no-match"},
		} {
			var tm tea.Model = NewModel([]store.Command{cmd})
			tm, _ = tm.Update(tea.WindowSizeMsg{Width: tc.width, Height: 24})
			tm, _ = tm.Update(tea.KeyPressMsg{Code: tea.KeyEnter})
			if tc.query != "" {
				tm, _ = tm.Update(tea.KeyPressMsg{Code: 'u', Mod: tea.ModCtrl})
				for _, r := range tc.query {
					tm, _ = tm.Update(keyText(string(r)))
				}
			}
			tm, _ = tm.Update(tea.KeyPressMsg{Code: tea.KeyDown})

			raw := strings.TrimSuffix(tm.View().Content, "\n")
			for i, line := range strings.Split(raw, "\n") {
				if w := lipgloss.Width(line); w != tc.wantOuter {
					t.Errorf("width=%d query=%q line %d width=%d, want %d\nline: %q", tc.width, tc.query, i, w, tc.wantOuter, stripANSI(line))
				}
				stripped := stripANSI(line)
				if loc := reLeakedANSI.FindString(stripped); loc != "" {
					t.Errorf("width=%d query=%q line %d leaked ANSI %q", tc.width, tc.query, i, loc)
				}
			}
		}
	})
}
