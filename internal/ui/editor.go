package ui

import (
	"fmt"
	"slices"
	"strings"

	tea "charm.land/bubbletea/v2"
	"charm.land/lipgloss/v2"

	"github.com/tortoise10h/avo/internal/store"
	"github.com/tortoise10h/avo/internal/template"
)

const (
	editorLabelMaxWidth     = 14
	editorLabelColWidth     = 16
	editorSubIndentWidth    = 2
	editorPrefixWidth       = 2 + editorLabelColWidth // "❯ " (2) + label col (16)
	editorDefaultMaxRows    = 14
	editorMinVisibleRows    = 5
	editorCmdFieldCount     = 5
	editorSelectNoneDisplay = "(none)"

	editorTemplatePlaceholder = "e.g. docker run --name {name} {detached} mysql:{tag}"
	editorNamePlaceholder     = "e.g. mysql-docker"
	editorDescPlaceholder     = "optional"
	editorTagsPlaceholder     = "comma-separated (optional)"
)

var allParamTypes = []store.ParamType{
	store.ParamTypeText,
	store.ParamTypeSelect,
	store.ParamTypeCombobox,
	store.ParamTypeBoolean,
	store.ParamTypeFile,
}

var allParamTypeLabels = []string{
	string(store.ParamTypeText),
	string(store.ParamTypeSelect),
	string(store.ParamTypeCombobox),
	string(store.ParamTypeBoolean),
	string(store.ParamTypeFile),
}

// EditorMode distinguishes creating a brand-new command from editing an existing one.
type EditorMode int

const (
	// EditorModeNew creates a new command (`avo new`).
	EditorModeNew EditorMode = iota
	// EditorModeEdit edits an existing command (`avo edit`).
	EditorModeEdit
)

// EditorResult holds the final outcome of an inline `avo new` or `avo edit` session.
type EditorResult struct {
	Command   store.Command
	IsNew     bool
	Cancelled bool
}

type editorAction int

const (
	editorActionNone editorAction = iota
	editorActionBack
	editorActionQuit
	editorActionSave
)

const (
	editorFieldName = iota
	editorFieldTemplate
	editorFieldDesc
	editorFieldTags
	editorFieldConfirm
)

type paramFieldKind int

const (
	paramFieldLabel paramFieldKind = iota
	paramFieldOptions
	paramFieldDefault
	paramFieldOptional
	paramFieldFlag
	paramFieldFormat
)

type editorRowKind int

const (
	rowCmdField editorRowKind = iota
	rowParamHeader
	rowParamSubField
)

type editorRow struct {
	kind     editorRowKind
	cmdField int
	paramKey string
	subField paramFieldKind
}

type paramDraft struct {
	key         string
	paramType   store.ParamType
	label       lineInput
	options     lineInput
	defaultText lineInput
	defaultSel  string
	defaultBool bool
	optional    bool
	flag        lineInput
	format      lineInput
	showMore    bool
}

func newParamDraft(key string) paramDraft {
	return paramDraft{
		key:       key,
		paramType: store.ParamTypeText,
	}
}

func paramDraftFromStore(p store.Param) paramDraft {
	pt := p.Type
	if !pt.IsValid() {
		pt = store.ParamTypeText
	}
	d := paramDraft{
		key:       p.Key,
		paramType: pt,
		label:     newLineInput(p.Label),
		options:   newLineInput(strings.Join(p.Options, ", ")),
		optional:  p.Optional,
		flag:      newLineInput(p.Flag),
		format:    newLineInput(p.Format),
	}
	switch pt {
	case store.ParamTypeBoolean:
		d.defaultBool = p.Default.Bool()
	case store.ParamTypeSelect:
		d.defaultSel = p.Default.String()
		d.defaultText = newLineInput(p.Default.String())
	default:
		d.defaultText = newLineInput(p.Default.String())
	}
	return d
}

func (d paramDraft) toStoreParam() store.Param {
	p := store.Param{
		Key:   d.key,
		Label: strings.TrimSpace(d.label.Value()),
		Type:  d.paramType,
	}

	switch d.paramType {
	case store.ParamTypeBoolean:
		p.Flag = strings.TrimSpace(d.flag.Value())
		p.Default = store.BoolDefault(d.defaultBool)

	case store.ParamTypeSelect:
		opts := parseCommaList(d.options.Value())
		p.Options = opts
		if d.defaultSel != "" && slices.Contains(opts, d.defaultSel) {
			p.Default = store.StringDefault(d.defaultSel)
		}
		p.Optional = d.optional
		p.Flag = strings.TrimSpace(d.flag.Value())
		p.Format = strings.TrimSpace(d.format.Value())

	case store.ParamTypeCombobox:
		p.Options = parseCommaList(d.options.Value())
		if val := d.defaultText.Value(); val != "" {
			p.Default = store.StringDefault(val)
		}
		p.Optional = d.optional
		p.Flag = strings.TrimSpace(d.flag.Value())
		p.Format = strings.TrimSpace(d.format.Value())

	default: // text, file
		if val := d.defaultText.Value(); val != "" {
			p.Default = store.StringDefault(val)
		}
		p.Optional = d.optional
		p.Flag = strings.TrimSpace(d.flag.Value())
		p.Format = strings.TrimSpace(d.format.Value())
	}

	return p
}

func (d paramDraft) hasAdvancedValues() bool {
	return strings.TrimSpace(d.label.Value()) != "" || strings.TrimSpace(d.format.Value()) != ""
}

func (d paramDraft) visibleSubFields() []paramFieldKind {
	showAll := d.showMore || d.hasAdvancedValues()
	switch d.paramType {
	case store.ParamTypeBoolean:
		fields := []paramFieldKind{paramFieldFlag, paramFieldDefault}
		if showAll {
			fields = append(fields, paramFieldLabel)
		}
		return fields

	case store.ParamTypeSelect, store.ParamTypeCombobox:
		fields := []paramFieldKind{paramFieldOptions, paramFieldDefault, paramFieldFlag, paramFieldOptional}
		if showAll {
			fields = append(fields, paramFieldLabel, paramFieldFormat)
		}
		return fields

	default: // text, file
		fields := []paramFieldKind{paramFieldDefault, paramFieldFlag, paramFieldOptional}
		if showAll {
			fields = append(fields, paramFieldLabel, paramFieldFormat)
		}
		return fields
	}
}

func (d paramDraft) validate() (paramFieldKind, string) {
	flag := strings.TrimSpace(d.flag.Value())
	format := strings.TrimSpace(d.format.Value())

	switch d.paramType {
	case store.ParamTypeBoolean:
		if flag == "" {
			return paramFieldFlag, "required"
		}
		return 0, ""

	case store.ParamTypeSelect, store.ParamTypeCombobox:
		if len(parseCommaList(d.options.Value())) == 0 {
			return paramFieldOptions, "required"
		}
	}

	if flag != "" && format != "" {
		return paramFieldFormat, "cannot set both flag and format"
	}
	if format != "" && !strings.Contains(format, "{value}") {
		return paramFieldFormat, "must contain {value}"
	}
	return 0, ""
}

func applyParamType(d *paramDraft, pt store.ParamType) bool {
	if d.paramType == pt {
		return false
	}
	d.paramType = pt
	if pt == store.ParamTypeSelect {
		opts := parseCommaList(d.options.Value())
		if d.defaultSel == "" && slices.Contains(opts, d.defaultText.Value()) {
			d.defaultSel = d.defaultText.Value()
		}
		if d.defaultSel != "" && !slices.Contains(opts, d.defaultSel) {
			d.defaultSel = ""
		}
	}
	return true
}

// EditorModel is the inline Bubble Tea model for `avo new` and `avo edit`.
// Parameters render as an inline accordion below the command fields so users can
// configure multiple placeholders without switching screens.
// AltScreen is intentionally never enabled so the UI renders inline below the prompt.
type EditorModel struct {
	styles Styles
	width  int
	height int

	mode     EditorMode
	embedded bool

	original store.Command

	// Command-level inputs.
	name        lineInput
	tmpl        lineInput
	description lineInput
	tags        lineInput
	confirm     bool

	// Active placeholders synced with tmpl, plus session cache so temporarily
	// deleting/retyping a placeholder preserves its draft configuration.
	paramOrder    []string
	paramCache    map[string]paramDraft
	expandedParam string

	// Unified accordion navigation and inline validation state.
	cursor        int
	offset        int
	formErr       string
	paramErrKey   string
	paramErrField paramFieldKind
	paramErrMsg   string

	result   EditorResult
	quitting bool
}

// NewCreateModel constructs an inline command creator TUI (`avo new`).
func NewCreateModel() EditorModel {
	return EditorModel{
		styles:     NewStyles(initialDarkBackground()),
		width:      defaultOuterWidth,
		mode:       EditorModeNew,
		paramCache: make(map[string]paramDraft),
		cursor:     editorFieldName,
	}
}

// NewEditModel constructs an inline command editor TUI pre-populated with cmd (`avo edit <cmd>`).
func NewEditModel(cmd store.Command) EditorModel {
	m := EditorModel{
		styles:     NewStyles(initialDarkBackground()),
		width:      defaultOuterWidth,
		mode:       EditorModeEdit,
		paramCache: make(map[string]paramDraft),
	}
	m.loadCommand(cmd)
	return m
}

// newEmbeddedEditModel constructs an EditorModel embedded inside the root `avo` TUI
// when editing a highlighted command via ctrl+o.
func newEmbeddedEditModel(cmd store.Command, styles Styles, width, height int) EditorModel {
	m := EditorModel{
		styles:     styles,
		width:      width,
		height:     height,
		mode:       EditorModeEdit,
		embedded:   true,
		paramCache: make(map[string]paramDraft),
	}
	m.loadCommand(cmd)
	return m
}

// RunNew executes the inline `avo new` TUI to completion.
func RunNew(opts ...tea.ProgramOption) (EditorResult, error) {
	return runEditorProgram(NewCreateModel(), opts...)
}

// RunEdit executes the inline `avo edit` TUI directly for cmd.
func RunEdit(cmd store.Command, opts ...tea.ProgramOption) (EditorResult, error) {
	return runEditorProgram(NewEditModel(cmd), opts...)
}

func runEditorProgram(model EditorModel, opts ...tea.ProgramOption) (EditorResult, error) {
	p := tea.NewProgram(model, opts...)
	finalModel, err := p.Run()
	if err != nil {
		return EditorResult{}, fmt.Errorf("run inline editor TUI: %w", err)
	}

	m, ok := finalModel.(EditorModel)
	if !ok {
		return EditorResult{}, fmt.Errorf("unexpected final model type %T", finalModel)
	}
	return m.Result(), nil
}

// Result returns the saved command or cancellation outcome once finished.
func (m EditorModel) Result() EditorResult {
	return m.result
}

func (m *EditorModel) loadCommand(cmd store.Command) {
	m.original = cmd
	m.name = newLineInput(cmd.Name)
	m.tmpl = newLineInput(cmd.Template)
	m.description = newLineInput(cmd.Description)
	m.tags = newLineInput(strings.Join(cmd.Tags, ", "))
	m.confirm = cmd.Confirm
	m.expandedParam = ""
	m.cursor = editorFieldName
	m.offset = 0
	m.clearErrors()

	m.paramCache = make(map[string]paramDraft, len(cmd.Params))
	m.paramOrder = make([]string, 0, len(cmd.Params))
	for _, p := range cmd.Params {
		m.paramCache[p.Key] = paramDraftFromStore(p)
		m.paramOrder = append(m.paramOrder, p.Key)
	}
	m.syncParamsFromTemplate()
}

func (m *EditorModel) clearErrors() {
	m.formErr = ""
	m.paramErrKey = ""
	m.paramErrMsg = ""
}

// syncParamsFromTemplate reconciles paramOrder with the placeholders currently
// present in tmpl, preserving existing order for surviving keys and appending
// newly discovered placeholders in template appearance order.
func (m *EditorModel) syncParamsFromTemplate() {
	keys := template.Placeholders(m.tmpl.Value())
	present := make(map[string]struct{}, len(keys))
	uniqueInTmpl := make([]string, 0, len(keys))
	for _, k := range keys {
		if _, seen := present[k]; seen {
			continue
		}
		present[k] = struct{}{}
		uniqueInTmpl = append(uniqueInTmpl, k)
		if _, exists := m.paramCache[k]; !exists {
			m.paramCache[k] = newParamDraft(k)
		}
	}

	nextOrder := make([]string, 0, len(uniqueInTmpl))
	added := make(map[string]struct{}, len(uniqueInTmpl))
	for _, k := range m.paramOrder {
		if _, ok := present[k]; ok {
			nextOrder = append(nextOrder, k)
			added[k] = struct{}{}
		}
	}
	for _, k := range uniqueInTmpl {
		if _, ok := added[k]; !ok {
			nextOrder = append(nextOrder, k)
			added[k] = struct{}{}
		}
	}

	m.paramOrder = nextOrder
	if m.expandedParam != "" {
		if _, ok := present[m.expandedParam]; !ok {
			m.expandedParam = ""
		}
	}
	rows := m.rows()
	if m.cursor >= len(rows) {
		m.cursor = max(len(rows)-1, 0)
	}
	m.clampFormOffset()
}

func (m EditorModel) rows() []editorRow {
	rows := make([]editorRow, 0, editorCmdFieldCount+len(m.paramOrder)+6)
	for i := 0; i < editorCmdFieldCount; i++ {
		rows = append(rows, editorRow{kind: rowCmdField, cmdField: i})
	}
	for _, key := range m.paramOrder {
		rows = append(rows, editorRow{kind: rowParamHeader, paramKey: key})
		if key == m.expandedParam {
			d, ok := m.paramCache[key]
			if !ok {
				d = newParamDraft(key)
			}
			for _, fk := range d.visibleSubFields() {
				rows = append(rows, editorRow{
					kind:     rowParamSubField,
					paramKey: key,
					subField: fk,
				})
			}
		}
	}
	return rows
}

func (m EditorModel) currentRow() editorRow {
	rows := m.rows()
	if m.cursor < 0 || m.cursor >= len(rows) {
		return editorRow{kind: rowCmdField, cmdField: editorFieldName}
	}
	return rows[m.cursor]
}

func (m EditorModel) focusedParamKey() string {
	row := m.currentRow()
	if row.kind == rowParamHeader || row.kind == rowParamSubField {
		return row.paramKey
	}
	return ""
}

// buildPreviewCommand constructs a live store.Command from current draft state.
func (m EditorModel) buildPreviewCommand() store.Command {
	params := make([]store.Param, 0, len(m.paramOrder))
	for _, k := range m.paramOrder {
		d, ok := m.paramCache[k]
		if !ok {
			d = newParamDraft(k)
		}
		params = append(params, d.toStoreParam())
	}

	return store.Command{
		ID:          m.original.ID,
		Name:        strings.TrimSpace(m.name.Value()),
		Description: strings.TrimSpace(m.description.Value()),
		Tags:        parseCommaList(m.tags.Value()),
		Template:    strings.TrimSpace(m.tmpl.Value()),
		Confirm:     m.confirm,
		Params:      params,
		LastRunAt:   m.original.LastRunAt,
	}
}

// Init implements tea.Model.
func (m EditorModel) Init() tea.Cmd {
	return tea.RequestBackgroundColor
}

// Update implements tea.Model.
func (m EditorModel) Update(msg tea.Msg) (tea.Model, tea.Cmd) {
	switch msg := msg.(type) {
	case tea.BackgroundColorMsg:
		isDark := msg.IsDark()
		setDetectedDarkBackground(isDark)
		m.styles = NewStyles(isDark)
		return m, nil

	case tea.WindowSizeMsg:
		if msg.Width > 0 {
			m.width = msg.Width
		}
		if msg.Height > 0 {
			m.height = msg.Height
		}
		m.clampFormOffset()
		return m, nil
	}

	action, saved := m.updateForm(msg)
	switch action {
	case editorActionBack, editorActionQuit:
		m.quitting = true
		m.result = EditorResult{IsNew: m.mode == EditorModeNew, Cancelled: true}
		return m, tea.Quit
	case editorActionSave:
		m.quitting = true
		m.result = EditorResult{Command: saved, IsNew: m.mode == EditorModeNew}
		return m, tea.Quit
	}

	return m, nil
}

func (m *EditorModel) updateEmbedded(msg tea.Msg) (editorAction, store.Command) {
	return m.updateForm(msg)
}

func (m *EditorModel) updateForm(msg tea.Msg) (editorAction, store.Command) {
	row := m.currentRow()

	switch msg := msg.(type) {
	case tea.PasteMsg:
		m.clearErrors()
		switch row.kind {
		case rowCmdField:
			switch row.cmdField {
			case editorFieldName:
				m.name.HandleMsg(msg, true, true)
			case editorFieldTemplate:
				normalized := normalizePastedCommand(msg.Content)
				if _, changed := m.tmpl.HandleMsg(tea.PasteMsg{Content: normalized}, true, true); changed {
					m.syncParamsFromTemplate()
				}
			case editorFieldDesc:
				m.description.HandleMsg(msg, true, true)
			case editorFieldTags:
				m.tags.HandleMsg(msg, true, true)
			}
		case rowParamSubField:
			m.handleParamSubTextMsg(row.paramKey, row.subField, msg)
		}
		return editorActionNone, store.Command{}

	case tea.KeyPressMsg:
		switch msg.String() {
		case "ctrl+c":
			return editorActionQuit, store.Command{}

		case "esc":
			return editorActionBack, store.Command{}

		case "ctrl+s":
			return m.trySave()

		case "up", "ctrl+p", "shift+tab":
			m.stepCursor(-1)
			return editorActionNone, store.Command{}

		case "down", "ctrl+n", "tab":
			m.stepCursor(1)
			return editorActionNone, store.Command{}

		case "ctrl+o":
			if row.kind == rowParamHeader || row.kind == rowParamSubField {
				m.toggleParamMore(row)
			}
			return editorActionNone, store.Command{}

		case "enter":
			switch row.kind {
			case rowCmdField:
				// In `avo new`, pressing Enter on name before entering a template advances
				// naturally to the template field instead of showing a premature error.
				if m.mode == EditorModeNew && row.cmdField == editorFieldName && strings.TrimSpace(m.tmpl.Value()) == "" {
					m.focusCmdField(editorFieldTemplate)
					return editorActionNone, store.Command{}
				}
				return m.trySave()

			case rowParamHeader:
				// Step straight into the first sub-field of this expanded param.
				m.stepCursor(1)
				return editorActionNone, store.Command{}

			case rowParamSubField:
				rows := m.rows()
				// On the very last row of the last param, Enter saves; otherwise it flows
				// cleanly to the next sub-field or next placeholder.
				if m.cursor == len(rows)-1 {
					return m.trySave()
				}
				m.stepCursor(1)
				return editorActionNone, store.Command{}
			}
		}

		// Row-specific key handling.
		switch row.kind {
		case rowCmdField:
			switch row.cmdField {
			case editorFieldName:
				if _, changed := m.name.HandleMsg(msg, true, true); changed {
					m.clearErrors()
				}
			case editorFieldTemplate:
				if _, changed := m.tmpl.HandleMsg(msg, true, true); changed {
					m.clearErrors()
					m.syncParamsFromTemplate()
				}
			case editorFieldDesc:
				if _, changed := m.description.HandleMsg(msg, true, true); changed {
					m.clearErrors()
				}
			case editorFieldTags:
				if _, changed := m.tags.HandleMsg(msg, true, true); changed {
					m.clearErrors()
				}
			case editorFieldConfirm:
				switch msg.String() {
				case "space", "left", "right", "h", "l":
					m.confirm = !m.confirm
					m.clearErrors()
				}
			}

		case rowParamHeader:
			switch msg.String() {
			case "left", "h":
				m.cycleFormParamType(row.paramKey, -1)
			case "right", "l":
				m.cycleFormParamType(row.paramKey, 1)
			case "1":
				m.setFormParamType(row.paramKey, store.ParamTypeText)
			case "2":
				m.setFormParamType(row.paramKey, store.ParamTypeSelect)
			case "3":
				m.setFormParamType(row.paramKey, store.ParamTypeCombobox)
			case "4":
				m.setFormParamType(row.paramKey, store.ParamTypeBoolean)
			case "5":
				m.setFormParamType(row.paramKey, store.ParamTypeFile)
			case "m":
				m.toggleParamMore(row)
			}

		case rowParamSubField:
			m.handleParamSubKey(row.paramKey, row.subField, msg)
		}
	}

	return editorActionNone, store.Command{}
}

func (m *EditorModel) handleParamSubKey(key string, fk paramFieldKind, kp tea.KeyPressMsg) {
	d, ok := m.paramCache[key]
	if !ok {
		return
	}

	switch fk {
	case paramFieldOptional:
		switch kp.String() {
		case "space", "left", "right", "h", "l":
			d.optional = !d.optional
			m.paramCache[key] = d
			m.clearErrors()
			m.clampFormOffset()
		}

	case paramFieldDefault:
		switch d.paramType {
		case store.ParamTypeBoolean:
			switch kp.String() {
			case "space", "left", "right", "h", "l":
				d.defaultBool = !d.defaultBool
				m.paramCache[key] = d
				m.clearErrors()
			}
		case store.ParamTypeSelect:
			switch kp.String() {
			case "left", "h":
				m.cycleSelectDefault(key, -1)
			case "right", "l":
				m.cycleSelectDefault(key, 1)
			}
		default:
			m.handleParamSubTextMsg(key, fk, kp)
		}

	default:
		m.handleParamSubTextMsg(key, fk, kp)
	}
}

func (m *EditorModel) handleParamSubTextMsg(key string, fk paramFieldKind, msg tea.Msg) {
	d, ok := m.paramCache[key]
	if !ok {
		return
	}
	var changed bool
	switch fk {
	case paramFieldLabel:
		_, changed = d.label.HandleMsg(msg, true, true)
	case paramFieldOptions:
		_, changed = d.options.HandleMsg(msg, true, true)
		if changed && d.paramType == store.ParamTypeSelect {
			opts := parseCommaList(d.options.Value())
			if d.defaultSel != "" && !slices.Contains(opts, d.defaultSel) {
				d.defaultSel = ""
			}
		}
	case paramFieldDefault:
		_, changed = d.defaultText.HandleMsg(msg, true, true)
	case paramFieldFlag:
		_, changed = d.flag.HandleMsg(msg, true, true)
	case paramFieldFormat:
		_, changed = d.format.HandleMsg(msg, true, true)
	}
	m.paramCache[key] = d
	if changed {
		m.clearErrors()
	}
}

func (m *EditorModel) cycleFormParamType(key string, delta int) {
	d, ok := m.paramCache[key]
	if !ok {
		d = newParamDraft(key)
	}
	idx := slices.Index(allParamTypes, d.paramType)
	if idx < 0 {
		idx = 0
	}
	n := len(allParamTypes)
	m.setFormParamType(key, allParamTypes[(idx+delta%n+n)%n])
}

func (m *EditorModel) setFormParamType(key string, pt store.ParamType) {
	d, ok := m.paramCache[key]
	if !ok {
		d = newParamDraft(key)
	}
	if applyParamType(&d, pt) {
		m.paramCache[key] = d
		m.clearErrors()
		m.clampFormOffset()
	}
}

func (m *EditorModel) cycleSelectDefault(key string, delta int) {
	d, ok := m.paramCache[key]
	if !ok {
		return
	}
	opts := parseCommaList(d.options.Value())
	if len(opts) == 0 {
		d.defaultSel = ""
		m.paramCache[key] = d
		return
	}
	choices := make([]string, 0, len(opts)+1)
	choices = append(choices, "")
	choices = append(choices, opts...)

	idx := slices.Index(choices, d.defaultSel)
	if idx < 0 {
		idx = 0
	}
	n := len(choices)
	d.defaultSel = choices[(idx+delta%n+n)%n]
	m.paramCache[key] = d
	m.clearErrors()
}

func (m *EditorModel) toggleParamMore(cur editorRow) {
	d, ok := m.paramCache[cur.paramKey]
	if !ok {
		return
	}
	d.showMore = !d.showMore
	m.paramCache[cur.paramKey] = d

	// Preserve focus on the current sub-field if it remains visible; otherwise
	// fall back to this parameter's header row.
	if cur.kind == rowParamSubField {
		if idx := m.findSubFieldRow(cur.paramKey, cur.subField); idx >= 0 {
			m.cursor = idx
		} else if idx := m.findParamHeaderRow(cur.paramKey); idx >= 0 {
			m.cursor = idx
		}
	}
	m.clampFormOffset()
}

// stepCursor moves up (-1) or down (+1) through the unified form+accordion rows,
// auto-expanding the active placeholder and auto-collapsing inactive ones.
func (m *EditorModel) stepCursor(delta int) {
	rows := m.rows()
	if len(rows) == 0 {
		return
	}

	next := m.cursor + delta
	switch {
	case next < 0:
		// Wrap from top (`name`) to bottom: last sub-row of last param (or `confirm`).
		if len(m.paramOrder) > 0 {
			lastKey := m.paramOrder[len(m.paramOrder)-1]
			m.expandedParam = lastKey
			newRows := m.rows()
			m.cursor = len(newRows) - 1
		} else {
			m.expandedParam = ""
			m.cursor = editorCmdFieldCount - 1
		}
		m.clampFormOffset()
		return

	case next >= len(rows):
		// Wrap from bottom back to top (`name`) with params collapsed.
		m.expandedParam = ""
		m.cursor = 0
		m.clampFormOffset()
		return
	}

	target := rows[next]
	switch target.kind {
	case rowCmdField:
		m.expandedParam = ""
		m.cursor = target.cmdField

	case rowParamHeader:
		if target.paramKey == m.expandedParam {
			m.cursor = next
		} else {
			m.expandedParam = target.paramKey
			if delta < 0 {
				// Stepping upward into a previously collapsed param lands on its last
				// sub-row so `up` is the exact mirror of `down`.
				m.cursor = m.findParamLastRow(target.paramKey)
			} else {
				m.cursor = m.findParamHeaderRow(target.paramKey)
			}
		}

	case rowParamSubField:
		m.cursor = next
	}

	m.clampFormOffset()
}

func (m *EditorModel) focusCmdField(cmdField int) {
	m.expandedParam = ""
	m.cursor = cmdField
	m.clampFormOffset()
}

func (m *EditorModel) focusParamSubField(key string, fk paramFieldKind) {
	m.expandedParam = key
	if idx := m.findSubFieldRow(key, fk); idx >= 0 {
		m.cursor = idx
	} else if idx := m.findParamHeaderRow(key); idx >= 0 {
		m.cursor = idx
	}
	m.clampFormOffset()
}

func (m EditorModel) findParamHeaderRow(key string) int {
	for i, r := range m.rows() {
		if r.kind == rowParamHeader && r.paramKey == key {
			return i
		}
	}
	return 0
}

func (m EditorModel) findParamLastRow(key string) int {
	last := -1
	for i, r := range m.rows() {
		if (r.kind == rowParamHeader || r.kind == rowParamSubField) && r.paramKey == key {
			last = i
		}
	}
	if last < 0 {
		return 0
	}
	return last
}

func (m EditorModel) findSubFieldRow(key string, fk paramFieldKind) int {
	for i, r := range m.rows() {
		if r.kind == rowParamSubField && r.paramKey == key && r.subField == fk {
			return i
		}
	}
	return -1
}

func (m *EditorModel) trySave() (editorAction, store.Command) {
	tmplStr := strings.TrimSpace(m.tmpl.Value())
	if tmplStr == "" {
		m.clearErrors()
		m.formErr = "template is required"
		m.focusCmdField(editorFieldTemplate)
		return editorActionNone, store.Command{}
	}

	nameStr := strings.TrimSpace(m.name.Value())
	if nameStr == "" {
		if m.mode == EditorModeNew {
			if derived := store.DeriveName(tmplStr); derived != "" {
				nameStr = derived
			}
		}
	}
	if nameStr == "" {
		m.clearErrors()
		m.formErr = "name is required"
		m.focusCmdField(editorFieldName)
		return editorActionNone, store.Command{}
	}

	// Validate all parameters before saving; jump straight to the first failing sub-field.
	for _, k := range m.paramOrder {
		d := m.paramCache[k]
		if failField, errMsg := d.validate(); errMsg != "" {
			if !slices.Contains(d.visibleSubFields(), failField) {
				d.showMore = true
				m.paramCache[k] = d
			}
			m.clearErrors()
			m.paramErrKey = k
			m.paramErrField = failField
			m.paramErrMsg = errMsg
			m.focusParamSubField(k, failField)
			return editorActionNone, store.Command{}
		}
	}

	cmd := m.buildPreviewCommand()
	cmd.Name = nameStr
	cmd.Template = tmplStr

	checkCmd := cmd
	if checkCmd.ID == "" {
		checkCmd.ID = "draft"
	}
	if err := checkCmd.Validate(); err != nil {
		m.formErr = err.Error()
		return editorActionNone, store.Command{}
	}

	return editorActionSave, cmd
}

func (m EditorModel) visibleFormRows() int {
	limit := editorDefaultMaxRows
	if m.height > 0 {
		// Reserve frame borders (2), header (1), preview (1-2), divider (1),
		// optional param divider (1), blank + help (2).
		avail := m.height - 9
		if avail < editorMinVisibleRows {
			avail = editorMinVisibleRows
		}
		if avail < limit {
			limit = avail
		}
	}
	return limit
}

func (m *EditorModel) clampFormOffset() {
	total := len(m.rows())
	vis := m.visibleFormRows()
	if m.cursor < m.offset {
		m.offset = m.cursor
	}
	if m.cursor >= m.offset+vis {
		m.offset = m.cursor - vis + 1
	}
	maxOff := total - vis
	if maxOff < 0 {
		maxOff = 0
	}
	if m.offset > maxOff {
		m.offset = maxOff
	}
	if m.offset < 0 {
		m.offset = 0
	}
}

// View implements tea.Model, rendering inline (AltScreen=false).
func (m EditorModel) View() tea.View {
	if m.quitting {
		return tea.NewView("")
	}

	outer := clampOuterWidth(m.width)
	inner := innerWidth(m.styles.Frame, outer)
	body := m.viewForm(inner)

	box := m.styles.Frame.Width(outer).Render(body)
	return tea.NewView(box + "\n")
}

func (m EditorModel) headerTitle() string {
	if m.mode == EditorModeNew {
		return "new"
	}
	if name := strings.TrimSpace(m.name.Value()); name != "" {
		return "edit " + name
	}
	if m.original.Name != "" {
		return "edit " + m.original.Name
	}
	return "edit"
}

func (m EditorModel) viewForm(inner int) string {
	s := m.styles
	titleBudget := max(inner-6, 1) // "avo / " = 6 cells
	header := s.Brand.Render("avo") + s.Dim.Render(" / ") + s.Bright.Render(truncatePlain(m.headerTitle(), titleBudget))

	previewCmd := m.buildPreviewCommand()
	var preview string
	if previewCmd.Template != "" {
		preview = wrapText(s.Dim.Render("$ ")+highlightTemplateFocused(previewCmd, m.focusedParamKey(), s), inner)
	} else {
		preview = s.Dim.Render("$ " + truncatePlain(editorTemplatePlaceholder, max(inner-2, 1)))
	}

	allRows := m.rows()
	vis := m.visibleFormRows()
	offset := m.offset
	if m.cursor < offset {
		offset = m.cursor
	}
	if m.cursor >= offset+vis {
		offset = m.cursor - vis + 1
	}
	end := offset + vis
	if end > len(allRows) {
		end = len(allRows)
	}

	ctrlMax := max(inner-editorPrefixWidth, 1)
	rendered := make([]string, 0, (end-offset)+1)

	for i := offset; i < end; i++ {
		if i == editorCmdFieldCount && i > offset {
			rendered = append(rendered, dividerLine(s, inner))
		}
		rendered = append(rendered, m.renderRow(allRows[i], i == m.cursor, s, ctrlMax))
	}

	sections := []string{
		header,
		preview,
		dividerLine(s, inner),
		strings.Join(rendered, "\n"),
	}

	if errBanner := m.footerError(); errBanner != "" {
		sections = append(sections, "", s.Cream.Render(truncatePlain(errBanner, inner)))
	}

	help := renderHelp(s, m.formHelpPairs(), inner)
	sections = append(sections, "", help)
	return strings.Join(sections, "\n")
}

func (m EditorModel) footerError() string {
	row := m.currentRow()
	if m.formErr != "" {
		inlineReqShown := row.kind == rowCmdField &&
			((row.cmdField == editorFieldName && m.formErr == "name is required" && m.name.Len() == 0) ||
				(row.cmdField == editorFieldTemplate && m.formErr == "template is required" && m.tmpl.Len() == 0))
		if !inlineReqShown {
			return m.formErr
		}
	}
	if m.paramErrMsg != "" && m.paramErrMsg != "required" {
		return m.paramErrMsg
	}
	return ""
}

func (m EditorModel) formHelpPairs() [][2]string {
	escLabel := "cancel"
	if m.embedded {
		escLabel = "back"
	}

	row := m.currentRow()
	switch row.kind {
	case rowParamHeader:
		d := m.paramCache[row.paramKey]
		moreLabel := "more"
		if d.showMore && !d.hasAdvancedValues() {
			moreLabel = "less"
		}
		pairs := [][2]string{
			{"↑↓", "field"},
			{"←→", "type"},
		}
		if !d.hasAdvancedValues() {
			pairs = append(pairs, [2]string{"m", moreLabel})
		}
		pairs = append(pairs, [2]string{"ctrl+s", "save"}, [2]string{"esc", escLabel})
		return pairs

	case rowParamSubField:
		d := m.paramCache[row.paramKey]
		pairs := [][2]string{{"↑↓", "field"}}
		switch row.subField {
		case paramFieldOptional:
			pairs = append(pairs, [2]string{"space", "toggle"})
		case paramFieldDefault:
			switch d.paramType {
			case store.ParamTypeBoolean:
				pairs = append(pairs, [2]string{"space", "toggle"})
			case store.ParamTypeSelect:
				pairs = append(pairs, [2]string{"←→", "default"})
			}
		}
		if !d.showMore && !d.hasAdvancedValues() {
			pairs = append(pairs, [2]string{"ctrl+o", "more"})
		}
		pairs = append(pairs, [2]string{"ctrl+s", "save"}, [2]string{"esc", escLabel})
		return pairs

	default:
		pairs := [][2]string{{"↑↓", "field"}}
		if row.cmdField == editorFieldConfirm {
			pairs = append(pairs, [2]string{"space", "toggle"})
		}
		if m.mode == EditorModeNew && row.cmdField == editorFieldName && strings.TrimSpace(m.tmpl.Value()) == "" {
			pairs = append(pairs, [2]string{"↵", "next"})
		} else {
			pairs = append(pairs, [2]string{"↵", "save"})
		}
		pairs = append(pairs, [2]string{"esc", escLabel})
		return pairs
	}
}

func (m EditorModel) renderRow(row editorRow, focused bool, s Styles, ctrlMax int) string {
	switch row.kind {
	case rowCmdField:
		return m.renderCmdRow(row.cmdField, focused, s, ctrlMax)
	case rowParamHeader:
		return m.renderParamHeaderRow(row.paramKey, focused, s, ctrlMax)
	case rowParamSubField:
		return m.renderParamSubRow(row.paramKey, row.subField, focused, s, ctrlMax)
	default:
		return ""
	}
}

func (m EditorModel) renderCmdRow(field int, focused bool, s Styles, ctrlMax int) string {
	switch field {
	case editorFieldName:
		hint := editorNamePlaceholder
		if m.mode == EditorModeNew {
			if derived := store.DeriveName(m.tmpl.Value()); derived != "" {
				hint = derived
			}
		}
		showReq := focused && m.formErr == "name is required" && m.name.Len() == 0
		return renderEditorRow("name", focused, renderEditorTextControl(m.name, focused, hint, showReq, s, ctrlMax), s)

	case editorFieldTemplate:
		showReq := focused && m.formErr == "template is required" && m.tmpl.Len() == 0
		return renderEditorRow("template", focused, renderEditorTextControl(m.tmpl, focused, editorTemplatePlaceholder, showReq, s, ctrlMax), s)

	case editorFieldDesc:
		return renderEditorRow("description", focused, renderEditorTextControl(m.description, focused, editorDescPlaceholder, false, s, ctrlMax), s)

	case editorFieldTags:
		return renderEditorRow("tags", focused, renderEditorTextControl(m.tags, focused, editorTagsPlaceholder, false, s, ctrlMax), s)

	case editorFieldConfirm:
		return renderEditorRow("confirm", focused, renderEditorBoolControl(m.confirm, focused, s, ctrlMax), s)

	default:
		return ""
	}
}

func (m EditorModel) renderParamHeaderRow(key string, focused bool, s Styles, ctrlMax int) string {
	d, ok := m.paramCache[key]
	if !ok {
		d = newParamDraft(key)
	}
	labelText := "{" + key + "}"

	if key == m.expandedParam {
		var ctrl string
		if focused {
			ctrl = renderOptionPills(allParamTypeLabels, string(d.paramType), s, ctrlMax, len(allParamTypeLabels))
		} else {
			ctrl = s.Text.Render(truncatePlain(string(d.paramType), ctrlMax))
		}
		return renderEditorParamHeader(labelText, focused, true, ctrl, s)
	}

	summary, hasErr := formatParamSummary(d)
	var ctrl string
	if hasErr {
		ctrl = s.Cream.Render(truncatePlain(summary, ctrlMax))
	} else {
		ctrl = s.Dim.Render(truncatePlain(summary, ctrlMax))
	}
	return renderEditorParamHeader(labelText, focused, false, ctrl, s)
}

func (m EditorModel) renderParamSubRow(key string, fk paramFieldKind, focused bool, s Styles, ctrlMax int) string {
	d := m.paramCache[key]
	showReq := focused && m.paramErrKey == key && m.paramErrField == fk && m.paramErrMsg == "required"

	switch fk {
	case paramFieldLabel:
		return renderEditorSubRow("label", focused, renderEditorTextControl(d.label, focused, d.key, false, s, ctrlMax), s)

	case paramFieldOptions:
		return renderEditorSubRow("options", focused, renderEditorTextControl(d.options, focused, "e.g. a, b, c", showReq, s, ctrlMax), s)

	case paramFieldDefault:
		switch d.paramType {
		case store.ParamTypeBoolean:
			return renderEditorSubRow("default", focused, renderEditorBoolControl(d.defaultBool, focused, s, ctrlMax), s)
		case store.ParamTypeSelect:
			opts := parseCommaList(d.options.Value())
			var ctrl string
			if len(opts) == 0 {
				ctrl = s.Dim.Render(truncatePlain("add options first", ctrlMax))
			} else {
				labels := make([]string, 0, len(opts)+1)
				labels = append(labels, editorSelectNoneDisplay)
				labels = append(labels, opts...)
				sel := d.defaultSel
				if sel == "" {
					sel = editorSelectNoneDisplay
				}
				if focused {
					ctrl = renderOptionPills(labels, sel, s, ctrlMax, maxSelectVisible)
				} else if d.defaultSel == "" {
					ctrl = s.Dim.Render(truncatePlain(editorSelectNoneDisplay, ctrlMax))
				} else {
					ctrl = s.Text.Render(truncatePlain(d.defaultSel, ctrlMax))
				}
			}
			return renderEditorSubRow("default", focused, ctrl, s)
		default:
			return renderEditorSubRow("default", focused, renderEditorTextControl(d.defaultText, focused, "optional", false, s, ctrlMax), s)
		}

	case paramFieldOptional:
		return renderEditorSubRow("optional", focused, renderEditorBoolControl(d.optional, focused, s, ctrlMax), s)

	case paramFieldFlag:
		hint := "e.g. -v (optional)"
		if d.paramType == store.ParamTypeBoolean {
			hint = "e.g. -d"
		}
		return renderEditorSubRow("flag", focused, renderEditorTextControl(d.flag, focused, hint, showReq, s, ctrlMax), s)

	case paramFieldFormat:
		return renderEditorSubRow("format", focused, renderEditorTextControl(d.format, focused, "e.g. --flag={value}", false, s, ctrlMax), s)

	default:
		return ""
	}
}

func renderEditorRow(labelText string, focused bool, control string, s Styles) string {
	ptr := "  "
	if focused {
		ptr = s.GreenBold.Render("❯ ")
	}
	trimmed := truncatePlain(labelText, editorLabelMaxWidth)
	pad := strings.Repeat(" ", max(editorLabelColWidth-lipgloss.Width(trimmed), 0))
	var label string
	if focused {
		label = s.CreamBold.Render(trimmed) + pad
	} else {
		label = s.Muted.Render(trimmed) + pad
	}
	return ptr + label + control
}

func renderEditorParamHeader(labelText string, focused bool, expanded bool, control string, s Styles) string {
	ptr := "  "
	if focused {
		ptr = s.GreenBold.Render("❯ ")
	}
	trimmed := truncatePlain(labelText, editorLabelMaxWidth)
	pad := strings.Repeat(" ", max(editorLabelColWidth-lipgloss.Width(trimmed), 0))
	var label string
	switch {
	case focused:
		label = s.CreamBold.Render(trimmed) + pad
	case expanded:
		label = s.Cream.Render(trimmed) + pad
	default:
		label = s.Muted.Render(trimmed) + pad
	}
	return ptr + label + control
}

func renderEditorSubRow(labelText string, focused bool, control string, s Styles) string {
	ptr := "  "
	if focused {
		ptr = s.GreenBold.Render("❯ ")
	}
	indent := strings.Repeat(" ", editorSubIndentWidth)
	subCol := editorLabelColWidth - editorSubIndentWidth
	trimmed := truncatePlain(labelText, subCol-1)
	pad := strings.Repeat(" ", max(subCol-lipgloss.Width(trimmed), 0))
	var label string
	if focused {
		label = s.CreamBold.Render(trimmed) + pad
	} else {
		label = s.Dim.Render(trimmed) + pad
	}
	return ptr + indent + label + control
}

func renderEditorTextControl(in lineInput, focused bool, placeholder string, showRequired bool, s Styles, maxWidth int) string {
	if focused {
		if in.Len() == 0 {
			if showRequired && maxWidth >= 10 {
				return s.GreenBold.Render("▏") + " " + s.Cream.Render("required")
			}
			if maxWidth >= 2 {
				return s.GreenBold.Render("▏") + s.Dim.Render(truncatePlain(placeholder, maxWidth-1))
			}
			return s.GreenBold.Render("▏")
		}
		return in.RenderFocused(s, maxWidth)
	}

	if val := in.Value(); val != "" {
		return s.Text.Render(truncatePlain(val, maxWidth))
	}
	return s.Dim.Render(truncatePlain(placeholder, maxWidth))
}

func renderEditorBoolControl(val bool, focused bool, s Styles, maxWidth int) string {
	if val {
		if focused {
			return s.Bright.Render(truncatePlain("on", maxWidth))
		}
		return s.Text.Render(truncatePlain("on", maxWidth))
	}
	return s.Dim.Render(truncatePlain("off", maxWidth))
}

func formatParamSummary(d paramDraft) (string, bool) {
	if failField, errMsg := d.validate(); errMsg != "" {
		if errMsg == "required" {
			switch failField {
			case paramFieldFlag:
				errMsg = "flag required"
			case paramFieldOptions:
				errMsg = "options required"
			}
		}
		return string(d.paramType) + " · " + errMsg, true
	}

	parts := []string{string(d.paramType)}
	switch d.paramType {
	case store.ParamTypeBoolean:
		if flag := strings.TrimSpace(d.flag.Value()); flag != "" {
			parts = append(parts, flag)
		}
		if d.defaultBool {
			parts = append(parts, "on")
		} else {
			parts = append(parts, "off")
		}
	case store.ParamTypeSelect:
		if d.defaultSel != "" {
			parts = append(parts, d.defaultSel)
		}
		if opts := parseCommaList(d.options.Value()); len(opts) > 0 {
			parts = append(parts, strings.Join(opts, ", "))
		}
	case store.ParamTypeCombobox:
		if val := d.defaultText.Value(); val != "" {
			parts = append(parts, val)
		}
		if opts := parseCommaList(d.options.Value()); len(opts) > 0 {
			parts = append(parts, strings.Join(opts, ", "))
		}
	default:
		if val := d.defaultText.Value(); val != "" {
			parts = append(parts, val)
		}
	}

	if d.paramType != store.ParamTypeBoolean {
		if d.optional {
			parts = append(parts, "optional")
		}
		if flag := strings.TrimSpace(d.flag.Value()); flag != "" {
			parts = append(parts, flag)
		} else if format := strings.TrimSpace(d.format.Value()); format != "" {
			parts = append(parts, format)
		}
	}

	return strings.Join(parts, " · "), false
}

// parseCommaList splits a comma-separated input string into trimmed,
// deduplicated non-empty items while preserving order.
func parseCommaList(raw string) []string {
	if strings.TrimSpace(raw) == "" {
		return nil
	}
	parts := strings.Split(raw, ",")
	out := make([]string, 0, len(parts))
	seen := make(map[string]struct{}, len(parts))
	for _, part := range parts {
		item := strings.TrimSpace(part)
		if item == "" {
			continue
		}
		if _, dup := seen[item]; dup {
			continue
		}
		seen[item] = struct{}{}
		out = append(out, item)
	}
	if len(out) == 0 {
		return nil
	}
	return out
}

// renderOptionPills renders an active-centered sliding window of selectable
// option pills bounded by maxWidth, with quiet ‹ / › indicators when clipped.
func renderOptionPills(opts []string, selected string, s Styles, maxWidth int, maxVisible int) string {
	if len(opts) == 0 {
		return ""
	}
	if maxVisible < 1 {
		maxVisible = 1
	}

	activeIdx := 0
	for i, opt := range opts {
		if opt == selected {
			activeIdx = i
			break
		}
	}

	n := len(opts)
	arrowReserve := 0
	if activeIdx > 0 {
		arrowReserve += 2 // "‹ "
	}
	if activeIdx < n-1 {
		arrowReserve += 2 // " ›"
	}

	rendered := make([]string, n)
	widths := make([]int, n)
	for i, opt := range opts {
		pill := opt
		maxPillText := max(maxWidth-2, 1)
		if i == activeIdx {
			maxPillText = max(maxWidth-arrowReserve-2, 1)
		}
		if lipgloss.Width(pill) > maxPillText {
			pill = truncatePlain(pill, maxPillText)
		}
		if i == activeIdx {
			rendered[i] = s.OptActive.Render(pill)
		} else {
			rendered[i] = s.OptInactive.Render(pill)
		}
		widths[i] = lipgloss.Width(rendered[i])
	}

	start := activeIdx
	end := activeIdx
	for end-start+1 < maxVisible {
		expanded := false
		if start > 0 && end-start+1 < maxVisible && selectWindowWidth(widths, n, start-1, end) <= maxWidth {
			start--
			expanded = true
		}
		if end+1 < n && end-start+1 < maxVisible && selectWindowWidth(widths, n, start, end+1) <= maxWidth {
			end++
			expanded = true
		}
		if !expanded {
			break
		}
	}

	var b strings.Builder
	if start > 0 {
		b.WriteString(s.Dim.Render("‹ "))
	}
	b.WriteString(strings.Join(rendered[start:end+1], " "))
	if end < n-1 {
		b.WriteString(s.Dim.Render(" ›"))
	}
	return b.String()
}
