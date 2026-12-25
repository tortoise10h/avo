package ui

import (
	"slices"
	"strings"
	"testing"
	"time"

	tea "charm.land/bubbletea/v2"

	"github.com/tortoise10h/avo/internal/store"
)

func typeText(tm tea.Model, s string) tea.Model {
	for _, r := range s {
		if r == ' ' {
			tm, _ = tm.Update(tea.KeyPressMsg{Code: tea.KeySpace, Text: " "})
		} else {
			tm, _ = tm.Update(keyText(string(r)))
		}
	}
	return tm
}

func TestEditorCreateFlowInlineAccordion(t *testing.T) {
	var tm tea.Model = NewCreateModel()
	tm, _ = tm.Update(tea.WindowSizeMsg{Width: 100, Height: 30})

	view := tm.View()
	if view.AltScreen {
		t.Fatal("View().AltScreen = true, want false")
	}
	plain := stripANSI(view.Content)
	if !strings.Contains(plain, "avo / new") {
		t.Fatalf("expected 'avo / new' header, got:\n%s", plain)
	}

	// Type name and press Enter -> advances smoothly to template when template is empty.
	tm = typeText(tm, "MySQL Docker")
	tm, teaCmd := tm.Update(tea.KeyPressMsg{Code: tea.KeyEnter})
	if teaCmd != nil {
		t.Fatal("Enter on name with empty template should advance to template, not quit")
	}
	if tm.(EditorModel).cursor != editorFieldTemplate {
		t.Fatalf("cursor = %d, want editorFieldTemplate (%d)", tm.(EditorModel).cursor, editorFieldTemplate)
	}

	// Paste template with 5 placeholders (including multi-line backslash continuation).
	tmpl := "docker run \\\n  --name {name} {detached} -p {port}:3306 {volume} mysql:{tag}"
	tm, _ = tm.Update(tea.PasteMsg{Content: tmpl})

	em := tm.(EditorModel)
	wantOrder := []string{"name", "detached", "port", "volume", "tag"}
	if !slices.Equal(em.paramOrder, wantOrder) {
		t.Fatalf("paramOrder = %v, want %v", em.paramOrder, wantOrder)
	}

	// Fill description, tags, and toggle confirm on.
	tm, _ = tm.Update(tea.KeyPressMsg{Code: tea.KeyDown}) // description
	tm = typeText(tm, "Start local MySQL container")
	tm, _ = tm.Update(tea.KeyPressMsg{Code: tea.KeyDown}) // tags
	tm = typeText(tm, "docker, db, mysql, docker")
	tm, _ = tm.Update(tea.KeyPressMsg{Code: tea.KeyDown}) // confirm
	tm, _ = tm.Update(tea.KeyPressMsg{Code: tea.KeySpace, Text: " "})

	// Step down onto {name} -> auto-expands inline on the exact same screen!
	tm, _ = tm.Update(tea.KeyPressMsg{Code: tea.KeyDown})
	if tm.(EditorModel).expandedParam != "name" {
		t.Fatalf("expected {name} auto-expanded, got expanded=%q", tm.(EditorModel).expandedParam)
	}
	tm, _ = tm.Update(tea.KeyPressMsg{Code: tea.KeyEnter}) // -> default
	tm = typeText(tm, "mysql")
	tm, _ = tm.Update(tea.KeyPressMsg{Code: tea.KeyEnter}) // -> flag
	tm, _ = tm.Update(tea.KeyPressMsg{Code: tea.KeyEnter}) // -> optional
	tm, _ = tm.Update(tea.KeyPressMsg{Code: tea.KeyEnter}) // -> {detached} (auto-collapses {name}, auto-expands {detached})

	if tm.(EditorModel).expandedParam != "detached" {
		t.Fatalf("expected {detached} auto-expanded, got %q", tm.(EditorModel).expandedParam)
	}
	// Switch {detached} to boolean via '4', toggle 'm' to reveal label, fill flag + default + label.
	tm, _ = tm.Update(keyText("4"))
	tm, _ = tm.Update(keyText("m"))                        // show more (label)
	tm, _ = tm.Update(tea.KeyPressMsg{Code: tea.KeyEnter}) // -> flag
	tm = typeText(tm, "-d")
	tm, _ = tm.Update(tea.KeyPressMsg{Code: tea.KeyEnter}) // -> default
	tm, _ = tm.Update(tea.KeyPressMsg{Code: tea.KeySpace, Text: " "})
	tm, _ = tm.Update(tea.KeyPressMsg{Code: tea.KeyEnter}) // -> label
	tm = typeText(tm, "detached (-d)")

	// Preview should immediately show [-d] on the same screen.
	if plain := stripANSI(tm.View().Content); !strings.Contains(plain, "[-d]") {
		t.Fatalf("expected preview to highlight boolean flag [-d], got:\n%s", plain)
	}

	// Flow directly into {port} -> combobox with options + default.
	tm, _ = tm.Update(tea.KeyPressMsg{Code: tea.KeyEnter}) // -> {port}
	if tm.(EditorModel).expandedParam != "port" {
		t.Fatalf("expected {port} auto-expanded, got %q", tm.(EditorModel).expandedParam)
	}
	tm, _ = tm.Update(keyText("3"))                        // combobox
	tm, _ = tm.Update(tea.KeyPressMsg{Code: tea.KeyEnter}) // -> options
	tm = typeText(tm, "3306, 3307, 13306")
	tm, _ = tm.Update(tea.KeyPressMsg{Code: tea.KeyEnter}) // -> default
	tm = typeText(tm, "3306")
	tm, _ = tm.Update(tea.KeyPressMsg{Code: tea.KeyEnter}) // -> flag
	tm, _ = tm.Update(tea.KeyPressMsg{Code: tea.KeyEnter}) // -> optional

	// Flow directly into {volume} -> file, flag "-v", optional=on.
	tm, _ = tm.Update(tea.KeyPressMsg{Code: tea.KeyEnter}) // -> {volume}
	if tm.(EditorModel).expandedParam != "volume" {
		t.Fatalf("expected {volume} auto-expanded, got %q", tm.(EditorModel).expandedParam)
	}
	tm, _ = tm.Update(keyText("5"))                        // file
	tm, _ = tm.Update(tea.KeyPressMsg{Code: tea.KeyEnter}) // -> default
	tm, _ = tm.Update(tea.KeyPressMsg{Code: tea.KeyEnter}) // -> flag (always visible regardless of optional!)
	tm = typeText(tm, "-v")
	tm, _ = tm.Update(tea.KeyPressMsg{Code: tea.KeyEnter}) // -> optional
	tm, _ = tm.Update(tea.KeyPressMsg{Code: tea.KeySpace, Text: " "})

	// Flow directly into {tag} -> select with options "8.4, 8.0, latest" and default "8.4".
	tm, _ = tm.Update(tea.KeyPressMsg{Code: tea.KeyEnter}) // -> {tag}
	if tm.(EditorModel).expandedParam != "tag" {
		t.Fatalf("expected {tag} auto-expanded, got %q", tm.(EditorModel).expandedParam)
	}
	tm, _ = tm.Update(keyText("2"))                        // select
	tm, _ = tm.Update(tea.KeyPressMsg{Code: tea.KeyEnter}) // -> options
	tm = typeText(tm, "8.4, 8.0, latest")
	tm, _ = tm.Update(tea.KeyPressMsg{Code: tea.KeyEnter}) // -> default
	tm, _ = tm.Update(tea.KeyPressMsg{Code: tea.KeyRight}) // 8.4
	tm, _ = tm.Update(tea.KeyPressMsg{Code: tea.KeyEnter}) // -> flag
	tm, _ = tm.Update(tea.KeyPressMsg{Code: tea.KeyEnter}) // -> optional (last row!)

	// Pressing Enter on the very last row of the last param saves!
	tm, teaCmd = tm.Update(tea.KeyPressMsg{Code: tea.KeyEnter})
	if teaCmd == nil {
		t.Fatal("Enter on final sub-row of final param should save and quit")
	}

	final := tm.(EditorModel)
	if final.View().Content != "" {
		t.Fatalf("expected empty final view on quit, got %q", final.View().Content)
	}
	res := final.Result()
	if res.Cancelled || !res.IsNew {
		t.Fatalf("Result = %+v, want Cancelled=false IsNew=true", res)
	}

	cmd := res.Command
	cmd.ID = "mysql-docker"
	if err := cmd.Validate(); err != nil {
		t.Fatalf("generated command failed store.Validate(): %v\ncmd=%+v", err, cmd)
	}
	if cmd.Name != "MySQL Docker" {
		t.Fatalf("Name = %q, want MySQL Docker", cmd.Name)
	}
	if cmd.Description != "Start local MySQL container" {
		t.Fatalf("Description = %q, want Start local MySQL container", cmd.Description)
	}
	if !slices.Equal(cmd.Tags, []string{"docker", "db", "mysql"}) {
		t.Fatalf("Tags = %v, want [docker db mysql]", cmd.Tags)
	}
	if !cmd.Confirm {
		t.Fatal("Confirm = false, want true")
	}
	if len(cmd.Params) != 5 {
		t.Fatalf("len(Params) = %d, want 5", len(cmd.Params))
	}
	if cmd.Params[1].Type != store.ParamTypeBoolean || cmd.Params[1].Flag != "-d" || !cmd.Params[1].Default.Bool() || cmd.Params[1].Label != "detached (-d)" {
		t.Fatalf("detached param = %+v, unexpected", cmd.Params[1])
	}
	if cmd.Params[2].Type != store.ParamTypeCombobox || !slices.Equal(cmd.Params[2].Options, []string{"3306", "3307", "13306"}) || cmd.Params[2].Default.String() != "3306" {
		t.Fatalf("port param = %+v, unexpected", cmd.Params[2])
	}
	if cmd.Params[3].Type != store.ParamTypeFile || !cmd.Params[3].Optional || cmd.Params[3].Flag != "-v" {
		t.Fatalf("volume param = %+v, unexpected", cmd.Params[3])
	}
	if cmd.Params[4].Type != store.ParamTypeSelect || !slices.Equal(cmd.Params[4].Options, []string{"8.4", "8.0", "latest"}) || cmd.Params[4].Default.String() != "8.4" {
		t.Fatalf("tag param = %+v, unexpected", cmd.Params[4])
	}
}

func TestEditorCreateAutoDerivesNameAndValidatesRequired(t *testing.T) {
	var tm tea.Model = NewCreateModel()
	tm, _ = tm.Update(tea.WindowSizeMsg{Width: 90, Height: 24})

	// ctrl+s with empty template focuses template and shows required hint.
	tm, teaCmd := tm.Update(tea.KeyPressMsg{Code: 's', Mod: tea.ModCtrl})
	if teaCmd != nil {
		t.Fatal("ctrl+s with empty template should not quit")
	}
	if tm.(EditorModel).cursor != editorFieldTemplate {
		t.Fatalf("cursor = %d, want editorFieldTemplate", tm.(EditorModel).cursor)
	}
	if plain := stripANSI(tm.View().Content); !strings.Contains(plain, "required") {
		t.Fatalf("expected required hint on empty template, got:\n%s", plain)
	}

	// Type template while leaving name empty -> Enter saves with auto-derived name.
	tm = typeText(tm, "kubectl logs -n {ns} deploy/api")
	tm, teaCmd = tm.Update(tea.KeyPressMsg{Code: tea.KeyEnter})
	if teaCmd == nil {
		t.Fatal("Enter with non-empty template should save with auto-derived name")
	}
	res := tm.(EditorModel).Result()
	if res.Cancelled {
		t.Fatal("expected Cancelled=false")
	}
	if res.Command.Name != "kubectl-logs" {
		t.Fatalf("auto-derived Name = %q, want kubectl-logs", res.Command.Name)
	}
	if len(res.Command.Params) != 1 || res.Command.Params[0].Key != "ns" {
		t.Fatalf("Params = %+v, want single 'ns' param", res.Command.Params)
	}
}

func TestEditorTemplateSyncPreservesParamConfigAndIgnoresEscapes(t *testing.T) {
	cmd := store.Command{
		ID:       "docker-ps",
		Name:     "Docker PS",
		Template: `docker ps --format '{{.Names}}' --filter name={filter} && echo \{literal} {filter}`,
		Params: []store.Param{
			{
				Key:      "filter",
				Type:     store.ParamTypeCombobox,
				Options:  []string{"api", "web"},
				Default:  store.StringDefault("api"),
				Optional: true,
			},
		},
	}

	var tm tea.Model = NewEditModel(cmd)
	em := tm.(EditorModel)
	if !slices.Equal(em.paramOrder, []string{"filter"}) {
		t.Fatalf("initial paramOrder = %v, want [filter]", em.paramOrder)
	}

	// Move to template, clear it, type incomplete placeholder, then finish it.
	tm, _ = tm.Update(tea.KeyPressMsg{Code: tea.KeyDown}) // template
	tm, _ = tm.Update(tea.KeyPressMsg{Code: 'u', Mod: tea.ModCtrl})
	tm = typeText(tm, "docker ps --filter name={filt")
	if len(tm.(EditorModel).paramOrder) != 0 {
		t.Fatalf("expected 0 params while placeholder incomplete, got %v", tm.(EditorModel).paramOrder)
	}

	tm = typeText(tm, "er}")
	em = tm.(EditorModel)
	if !slices.Equal(em.paramOrder, []string{"filter"}) {
		t.Fatalf("restored paramOrder = %v, want [filter]", em.paramOrder)
	}
	restored := em.paramCache["filter"].toStoreParam()
	if restored.Type != store.ParamTypeCombobox || !slices.Equal(restored.Options, []string{"api", "web"}) || restored.Default.String() != "api" || !restored.Optional {
		t.Fatalf("restored param lost cached config: %+v", restored)
	}
}

func TestEditorInlineValidationAndAccordionNavigation(t *testing.T) {
	cmd := store.Command{
		ID:       "git-fetch",
		Name:     "git fetch prune",
		Template: "git fetch {all_option} {prune_option}",
		Params: []store.Param{
			{Key: "all_option", Type: store.ParamTypeText},
			{Key: "prune_option", Type: store.ParamTypeText},
		},
	}

	var tm tea.Model = NewEditModel(cmd)
	tm, _ = tm.Update(tea.WindowSizeMsg{Width: 90, Height: 24})

	// Move down to {all_option} -> auto-expands inline with type pills.
	for range 5 {
		tm, _ = tm.Update(tea.KeyPressMsg{Code: tea.KeyDown})
	}
	if tm.(EditorModel).expandedParam != "all_option" {
		t.Fatalf("expandedParam = %q, want all_option", tm.(EditorModel).expandedParam)
	}

	// Cycle right 3 times: text -> select -> combobox -> boolean.
	tm, _ = tm.Update(tea.KeyPressMsg{Code: tea.KeyRight})
	if got := tm.(EditorModel).paramCache["all_option"].paramType; got != store.ParamTypeSelect {
		t.Fatalf("after 1 right: type = %q, want select", got)
	}
	tm, _ = tm.Update(tea.KeyPressMsg{Code: tea.KeyRight})
	tm, _ = tm.Update(tea.KeyPressMsg{Code: tea.KeyRight})
	if got := tm.(EditorModel).paramCache["all_option"].paramType; got != store.ParamTypeBoolean {
		t.Fatalf("after 3 rights: type = %q, want boolean", got)
	}

	// ctrl+s without flag focuses {all_option}.flag inline with required hint.
	tm, teaCmd := tm.Update(tea.KeyPressMsg{Code: 's', Mod: tea.ModCtrl})
	if teaCmd != nil {
		t.Fatal("boolean without flag must not save")
	}
	em := tm.(EditorModel)
	if em.currentRow().kind != rowParamSubField || em.currentRow().subField != paramFieldFlag {
		t.Fatalf("expected focus on flag sub-row, got %+v", em.currentRow())
	}
	if plain := stripANSI(tm.View().Content); !strings.Contains(plain, "required") {
		t.Fatalf("expected inline 'required' hint, got:\n%s", plain)
	}

	// Fill flag "--all", step down past default into {prune_option}.
	tm = typeText(tm, "--all")
	tm, _ = tm.Update(tea.KeyPressMsg{Code: tea.KeyDown}) // default
	tm, _ = tm.Update(tea.KeyPressMsg{Code: tea.KeyDown}) // {prune_option}
	if tm.(EditorModel).expandedParam != "prune_option" {
		t.Fatalf("expected {prune_option} expanded, got %q", tm.(EditorModel).expandedParam)
	}
	// Collapsed {all_option} should now show its 1-line summary.
	if plain := stripANSI(tm.View().Content); !strings.Contains(plain, "boolean · --all · off") {
		t.Fatalf("expected collapsed summary for {all_option}, got:\n%s", plain)
	}

	// Stepping Up from {prune_option} header returns to {all_option}'s last sub-row (default).
	tm, _ = tm.Update(tea.KeyPressMsg{Code: tea.KeyUp})
	em = tm.(EditorModel)
	if em.expandedParam != "all_option" || em.currentRow().subField != paramFieldDefault {
		t.Fatalf("Up from {prune_option} should land on {all_option}.default, got expanded=%q row=%+v",
			em.expandedParam, em.currentRow())
	}

	// Step back down to {prune_option}, switch to select, test options + stale default clearing + format validation.
	tm, _ = tm.Update(tea.KeyPressMsg{Code: tea.KeyDown}) // {prune_option}
	tm, _ = tm.Update(keyText("2"))                       // select
	tm, _ = tm.Update(tea.KeyPressMsg{Code: tea.KeyDown}) // options
	tm = typeText(tm, "a, b")
	tm, _ = tm.Update(tea.KeyPressMsg{Code: tea.KeyDown})  // default
	tm, _ = tm.Update(tea.KeyPressMsg{Code: tea.KeyRight}) // a
	tm, _ = tm.Update(tea.KeyPressMsg{Code: tea.KeyRight}) // b
	if tm.(EditorModel).paramCache["prune_option"].defaultSel != "b" {
		t.Fatalf("defaultSel = %q, want b", tm.(EditorModel).paramCache["prune_option"].defaultSel)
	}
	tm, _ = tm.Update(tea.KeyPressMsg{Code: tea.KeyUp}) // options
	tm, _ = tm.Update(tea.KeyPressMsg{Code: tea.KeyBackspace})
	if tm.(EditorModel).paramCache["prune_option"].defaultSel != "" {
		t.Fatalf("stale defaultSel should clear when option removed, got %q", tm.(EditorModel).paramCache["prune_option"].defaultSel)
	}

	// Reveal advanced fields via ctrl+o from a sub-field and test format validation.
	tm, _ = tm.Update(tea.KeyPressMsg{Code: 'o', Mod: tea.ModCtrl})
	tm, _ = tm.Update(tea.KeyPressMsg{Code: tea.KeyDown}) // default
	tm, _ = tm.Update(tea.KeyPressMsg{Code: tea.KeyDown}) // flag
	tm, _ = tm.Update(tea.KeyPressMsg{Code: tea.KeyDown}) // optional
	tm, _ = tm.Update(tea.KeyPressMsg{Code: tea.KeyDown}) // label
	tm, _ = tm.Update(tea.KeyPressMsg{Code: tea.KeyDown}) // format
	tm = typeText(tm, "--bad-format")
	tm, teaCmd = tm.Update(tea.KeyPressMsg{Code: 's', Mod: tea.ModCtrl})
	if teaCmd != nil {
		t.Fatal("format without {value} must not save")
	}
	if !strings.Contains(tm.(EditorModel).paramErrMsg, "{value}") {
		t.Fatalf("expected {value} format error, got %q", tm.(EditorModel).paramErrMsg)
	}

	// Fix format and also set flag -> mutual exclusion error.
	tm = typeText(tm, "={value}")
	tm, _ = tm.Update(tea.KeyPressMsg{Code: tea.KeyUp}) // label
	tm, _ = tm.Update(tea.KeyPressMsg{Code: tea.KeyUp}) // optional
	tm, _ = tm.Update(tea.KeyPressMsg{Code: tea.KeyUp}) // flag
	tm = typeText(tm, "-p")
	tm, teaCmd = tm.Update(tea.KeyPressMsg{Code: 's', Mod: tea.ModCtrl})
	if teaCmd != nil || !strings.Contains(tm.(EditorModel).paramErrMsg, "both flag and format") {
		t.Fatalf("expected mutual exclusion error, got cmd=%v msg=%q", teaCmd, tm.(EditorModel).paramErrMsg)
	}
}

func TestSearchCtrlOInlineEditFlowAndPersistence(t *testing.T) {
	ranAt := time.Date(2026, 12, 18, 10, 0, 0, 0, time.UTC)
	cmds := []store.Command{
		{
			ID:        "mysql-docker",
			Name:      "MySQL Docker",
			Template:  "docker run mysql:{tag}",
			Params:    []store.Param{{Key: "tag", Type: store.ParamTypeText, Default: store.StringDefault("8.4")}},
			LastRunAt: ranAt,
		},
		{
			ID:       "pg-dump",
			Name:     "Postgres Dump",
			Template: "pg_dump {db}",
			Params:   []store.Param{{Key: "db", Type: store.ParamTypeText}},
		},
	}

	var savedCmds []store.Command
	var tm tea.Model = NewModelWithSave(cmds, func(updated store.Command) error {
		savedCmds = append(savedCmds, updated)
		return nil
	})
	tm, _ = tm.Update(tea.WindowSizeMsg{Width: 90, Height: 24})

	// Search screen footer advertises ctrl+o edit.
	if plain := stripANSI(tm.View().Content); !strings.Contains(plain, "ctrl+o edit") {
		t.Fatalf("search footer missing 'ctrl+o edit':\n%s", plain)
	}

	// Highlight Postgres Dump and press ctrl+o -> enters ScreenEdit.
	tm, _ = tm.Update(tea.KeyPressMsg{Code: tea.KeyDown})
	tm, _ = tm.Update(tea.KeyPressMsg{Code: 'o', Mod: tea.ModCtrl})
	if tm.(Model).Screen() != ScreenEdit {
		t.Fatalf("after ctrl+o screen = %v, want ScreenEdit", tm.(Model).Screen())
	}
	if plain := stripANSI(tm.View().Content); !strings.Contains(plain, "avo / edit Postgres Dump") || !strings.Contains(plain, "esc back") {
		t.Fatalf("embedded edit view missing header or esc back:\n%s", plain)
	}

	// Esc discards edits and returns to ScreenSearch without saving.
	tm = typeText(tm, " Ignored")
	tm, teaCmd := tm.Update(tea.KeyPressMsg{Code: tea.KeyEsc})
	if teaCmd != nil || tm.(Model).Screen() != ScreenSearch {
		t.Fatalf("Esc from ScreenEdit should return to ScreenSearch, got screen=%v cmd=%v", tm.(Model).Screen(), teaCmd)
	}
	if len(savedCmds) != 0 {
		t.Fatalf("Esc should not invoke onSave, got %d saves", len(savedCmds))
	}

	// Move back to MySQL Docker, press ctrl+o, rename it, and save via ctrl+s.
	tm, _ = tm.Update(tea.KeyPressMsg{Code: tea.KeyUp})
	tm, _ = tm.Update(tea.KeyPressMsg{Code: 'o', Mod: tea.ModCtrl})
	tm, _ = tm.Update(tea.KeyPressMsg{Code: 'u', Mod: tea.ModCtrl})
	// Empty name in edit mode must be rejected.
	tm, _ = tm.Update(tea.KeyPressMsg{Code: 's', Mod: tea.ModCtrl})
	if tm.(Model).Screen() != ScreenEdit {
		t.Fatal("clearing name in edit mode should stay on ScreenEdit")
	}

	tm = typeText(tm, "MySQL Staging")
	tm, teaCmd = tm.Update(tea.KeyPressMsg{Code: 's', Mod: tea.ModCtrl})
	if teaCmd != nil {
		t.Fatal("saving inline edit from search should return to ScreenSearch, not quit")
	}
	if tm.(Model).Screen() != ScreenSearch {
		t.Fatalf("after save screen = %v, want ScreenSearch", tm.(Model).Screen())
	}
	if len(savedCmds) != 1 {
		t.Fatalf("len(savedCmds) = %d, want 1", len(savedCmds))
	}
	saved := savedCmds[0]
	if saved.ID != "mysql-docker" || saved.Name != "MySQL Staging" || !saved.LastRunAt.Equal(ranAt) {
		t.Fatalf("saved = %+v, want ID=mysql-docker Name='MySQL Staging' LastRunAt=%v", saved, ranAt)
	}

	// Search list should immediately display and focus the updated command!
	if plain := stripANSI(tm.View().Content); !strings.Contains(plain, "❯ MySQL Staging") {
		t.Fatalf("search screen did not refresh updated command:\n%s", plain)
	}
}

func TestEditorAlignmentAndNoLeakedANSIAcrossWidths(t *testing.T) {
	cmds := sampleTestCommands()
	richCmd := cmds[0] // mysql-docker with 6 typed params

	widths := []struct {
		name      string
		width     int
		wantOuter int
	}{
		{name: "below floor clamps to 60", width: 48, wantOuter: 60},
		{name: "narrow 60 cols", width: 60, wantOuter: 60},
		{name: "standard 80 cols", width: 80, wantOuter: 80},
		{name: "wide 140 cols", width: 140, wantOuter: 140},
	}

	for _, tc := range widths {
		t.Run("search-ctrl-o-edit/"+tc.name, func(t *testing.T) {
			var tm tea.Model = NewModel(cmds)
			tm, _ = tm.Update(tea.WindowSizeMsg{Width: tc.width, Height: 24})
			tm, _ = tm.Update(tea.KeyPressMsg{Code: 'o', Mod: tea.ModCtrl})
			assertInlineFrameAlignment(t, tm.View(), tc.wantOuter)
		})

		t.Run("create-empty/"+tc.name, func(t *testing.T) {
			var tm tea.Model = NewCreateModel()
			tm, _ = tm.Update(tea.WindowSizeMsg{Width: tc.width, Height: 24})
			assertInlineFrameAlignment(t, tm.View(), tc.wantOuter)
		})

		t.Run("accordion-expanded-header/"+tc.name, func(t *testing.T) {
			var tm tea.Model = NewEditModel(richCmd)
			tm, _ = tm.Update(tea.WindowSizeMsg{Width: tc.width, Height: 18})
			// Move down onto {name} param header (expanded with inline type pills).
			for range 5 {
				tm, _ = tm.Update(tea.KeyPressMsg{Code: tea.KeyDown})
			}
			assertInlineFrameAlignment(t, tm.View(), tc.wantOuter)
		})

		t.Run("accordion-expanded-select-default/"+tc.name, func(t *testing.T) {
			var tm tea.Model = NewEditModel(richCmd)
			tm, _ = tm.Update(tea.WindowSizeMsg{Width: tc.width, Height: 24})
			// Focus {image_tag} select default pill sub-row directly.
			em := tm.(EditorModel)
			em.focusParamSubField("image_tag", paramFieldDefault)
			tm = em
			assertInlineFrameAlignment(t, tm.View(), tc.wantOuter)
		})
	}
}

func TestHighlightTemplateFocusedIncludesOwnedFlag(t *testing.T) {
	s := DefaultStyles()
	cmd := store.Command{
		ID:       "go-build",
		Name:     "go-build",
		Template: "go build {build_dir} .",
		Params: []store.Param{
			{Key: "build_dir", Type: store.ParamTypeFile, Flag: "-o"},
		},
	}

	got := highlightTemplateFocused(cmd, "build_dir", s)
	wantSpan := s.TokActive.Render("-o {build_dir}")
	if !strings.Contains(got, wantSpan) {
		t.Fatalf("focused required param with flag should highlight full owned span %q\ngot: %q", wantSpan, got)
	}
}

func TestParseCommaList(t *testing.T) {
	tests := []struct {
		in   string
		want []string
	}{
		{in: "", want: nil},
		{in: " , , ", want: nil},
		{in: "a, b, c", want: []string{"a", "b", "c"}},
		{in: "8.4, 8.0, 8.4, latest,", want: []string{"8.4", "8.0", "latest"}},
	}

	for _, tc := range tests {
		got := parseCommaList(tc.in)
		if !slices.Equal(got, tc.want) {
			t.Errorf("parseCommaList(%q) = %v, want %v", tc.in, got, tc.want)
		}
	}
}
