package ui

import (
	"slices"
	"strings"

	tea "charm.land/bubbletea/v2"
	"charm.land/lipgloss/v2"

	"github.com/tortoise10h/avo/internal/store"
	"github.com/tortoise10h/avo/internal/template"
)

const (
	formLabelMaxWidth = 16
	formLabelColWidth = 18
	formPrefixWidth   = 2 + formLabelColWidth // "❯ " (2) + label col (18)
	defaultMaxFields  = 10
	minFormFields     = 3
	maxSelectVisible  = 3
)

type formField struct {
	param       store.Param
	input       lineInput
	selected    string
	enabled     bool
	pickerOpen  bool
	fileDirty   bool
	fileCursor  int
	fileOffset  int
	fileMatch   []fileEntry
	comboOpen   bool
	comboEdited bool
	comboCursor int
	comboOffset int
	comboMatch  []string
}

type formModel struct {
	cmd        store.Command
	fields     []formField
	cursor     int
	offset     int
	missingKey string

	// Optional trailing pipe/append field enabled via alt+| on ScreenSearch.
	pipeEnabled bool
	pipeInput   lineInput

	// Local files discovered lazily when the command has at least one file param.
	filesLoaded bool
	allFiles    []fileEntry
	fileRoot    string
	loadFiles   fileLoader
}

func newFormModel(cmd store.Command, fileRoot string, loader fileLoader) formModel {
	if loader == nil {
		loader = defaultFileLoader
	}

	fields := make([]formField, len(cmd.Params))
	for i, p := range cmd.Params {
		f := formField{
			param:   p,
			enabled: p.DefaultEnabled(),
		}
		switch p.Type {
		case store.ParamTypeSelect:
			f.selected = initialSelectValue(p)
		case store.ParamTypeText, store.ParamTypeCombobox, store.ParamTypeFile:
			f.input = newLineInput(p.Default.String())
		}
		fields[i] = f
	}

	m := formModel{
		cmd:       cmd,
		fields:    fields,
		fileRoot:  fileRoot,
		loadFiles: loader,
	}

	if len(m.fields) > 0 && m.fields[0].enabled {
		switch m.fields[0].param.Type {
		case store.ParamTypeFile:
			m.openFilePicker(0)
		case store.ParamTypeCombobox:
			m.openComboboxPicker(0, false)
		}
	}

	return m
}

func initialSelectValue(p store.Param) string {
	def := p.Default.String()
	if def != "" {
		for _, opt := range p.Options {
			if opt == def {
				return opt
			}
		}
	}
	if len(p.Options) > 0 {
		return p.Options[0]
	}
	return def
}

func (m *formModel) ensureFilesLoaded() {
	if m.filesLoaded {
		return
	}
	m.allFiles = m.loadFiles(m.fileRoot)
	m.filesLoaded = true
}

func (m *formModel) openFilePicker(idx int) {
	if idx < 0 || idx >= len(m.fields) {
		return
	}
	f := &m.fields[idx]
	if f.param.Type != store.ParamTypeFile || !f.enabled {
		return
	}
	m.ensureFilesLoaded()
	f.pickerOpen = true
	f.fileDirty = false
	m.refilterFileField(f)
}

func (m *formModel) refilterFileField(f *formField) {
	f.fileMatch = filterFileEntries(m.allFiles, f.input.Value())
	f.fileCursor = 0
	f.fileOffset = 0
}

func (m *formModel) closeFilePicker(idx int, commitIfDirty bool) {
	if idx < 0 || idx >= len(m.fields) {
		return
	}
	f := &m.fields[idx]
	if !f.pickerOpen {
		return
	}
	if commitIfDirty && f.fileDirty && len(f.fileMatch) > 0 && f.fileCursor >= 0 && f.fileCursor < len(f.fileMatch) {
		f.input.SetValue(f.fileMatch[f.fileCursor].Path)
	}
	f.pickerOpen = false
	f.fileDirty = false
}

func (m *formModel) openComboboxPicker(idx int, edited bool) {
	if idx < 0 || idx >= len(m.fields) {
		return
	}
	f := &m.fields[idx]
	if f.param.Type != store.ParamTypeCombobox || !f.enabled || len(f.param.Options) == 0 {
		return
	}
	f.comboOpen = true
	f.comboEdited = edited
	f.comboCursor = -1
	f.comboOffset = 0
	m.refilterComboboxField(f)
}

func (m *formModel) refilterComboboxField(f *formField) {
	if !f.comboEdited {
		f.comboMatch = slices.Clone(f.param.Options)
	} else {
		f.comboMatch = filterComboboxOptions(f.param.Options, f.input.Value())
	}
	f.comboCursor = -1
	f.comboOffset = 0
}

func (m *formModel) closeComboboxPicker(idx int, commitIfSelected bool) {
	if idx < 0 || idx >= len(m.fields) {
		return
	}
	f := &m.fields[idx]
	if !f.comboOpen {
		return
	}
	if commitIfSelected && f.comboCursor >= 0 && f.comboCursor < len(f.comboMatch) {
		f.input.SetValue(f.comboMatch[f.comboCursor])
	}
	f.comboOpen = false
	f.comboEdited = false
	f.comboCursor = -1
	f.comboOffset = 0
}

func (m formModel) totalRows() int {
	if m.pipeEnabled {
		return len(m.fields) + 1
	}
	return len(m.fields)
}

func (m formModel) onPipeRow() bool {
	return m.pipeEnabled && m.cursor == len(m.fields)
}

// FocusedKey returns the key of the currently focused parameter (or "" if none).
func (m formModel) FocusedKey() string {
	if m.onPipeRow() {
		return focusedSuffixKey
	}
	if m.cursor < 0 || m.cursor >= len(m.fields) {
		return ""
	}
	return m.fields[m.cursor].param.Key
}

// BuildInput converts the current form state into a template.Input suitable for
// template.Render or template.RenderStrict.
func (m formModel) BuildInput() template.Input {
	values := make(map[string]string, len(m.fields))
	enabled := make(map[string]bool, len(m.fields))

	for i, f := range m.fields {
		if f.param.IsToggleable() {
			enabled[f.param.Key] = f.enabled
		}
		switch f.param.Type {
		case store.ParamTypeBoolean:
			// Boolean params carry no string value.
		case store.ParamTypeSelect:
			values[f.param.Key] = f.selected
		case store.ParamTypeCombobox:
			if i == m.cursor && f.comboOpen && f.enabled && f.comboCursor >= 0 && f.comboCursor < len(f.comboMatch) {
				values[f.param.Key] = f.comboMatch[f.comboCursor]
			} else {
				values[f.param.Key] = f.input.Value()
			}
		case store.ParamTypeFile:
			if i == m.cursor && f.pickerOpen && f.enabled && len(f.fileMatch) > 0 && f.fileCursor >= 0 && f.fileCursor < len(f.fileMatch) {
				values[f.param.Key] = f.fileMatch[f.fileCursor].Path
			} else {
				values[f.param.Key] = f.input.Value()
			}
		default:
			values[f.param.Key] = f.input.Value()
		}
	}

	in := template.Input{
		Values:  values,
		Enabled: enabled,
	}
	if m.pipeEnabled {
		in.Suffix = m.pipeInput.Value()
	}
	return in
}

// RenderResult renders the command using current live form state.
func (m formModel) RenderResult() (template.Input, template.Result) {
	in := m.BuildInput()
	return in, template.Render(m.cmd, in)
}

type formAction int

const (
	formActionNone formAction = iota
	formActionBack
	formActionQuit
	formActionSubmit
)

func (m *formModel) Update(msg tea.Msg, termHeight int) formAction {
	if len(m.fields) == 0 {
		if kp, ok := msg.(tea.KeyPressMsg); ok {
			switch kp.String() {
			case "ctrl+c":
				return formActionQuit
			case "esc":
				return formActionBack
			case "enter":
				return formActionSubmit
			}
		}
		return formActionNone
	}

	if m.onPipeRow() {
		if kp, ok := msg.(tea.KeyPressMsg); ok {
			switch kp.String() {
			case "ctrl+c":
				return formActionQuit
			case "esc":
				return formActionBack
			case "tab", "down", "ctrl+n":
				m.moveField(1, termHeight)
				return formActionNone
			case "shift+tab", "up", "ctrl+p":
				m.moveField(-1, termHeight)
				return formActionNone
			case "enter":
				return m.trySubmit(termHeight)
			}
		}
		m.pipeInput.HandleMsg(msg, true, true)
		return formActionNone
	}

	f := &m.fields[m.cursor]

	if kp, ok := msg.(tea.KeyPressMsg); ok {
		switch kp.String() {
		case "ctrl+c":
			return formActionQuit

		case "esc":
			m.closeFilePicker(m.cursor, false)
			m.closeComboboxPicker(m.cursor, false)
			return formActionBack

		case "tab":
			m.moveField(1, termHeight)
			return formActionNone

		case "shift+tab":
			m.moveField(-1, termHeight)
			return formActionNone
		}

		// File picker active mode: up/down navigate file candidates, enter picks file.
		if f.param.Type == store.ParamTypeFile && f.pickerOpen && f.enabled {
			return m.updateFilePickerKey(kp, termHeight)
		}

		// Combobox picker active mode: typing fuzzy-filters presets, down steps into matches,
		// enter submits typed value when unselected or commits highlighted preset when selected.
		if f.param.Type == store.ParamTypeCombobox && f.comboOpen && f.enabled {
			return m.updateComboboxPickerKey(kp, termHeight)
		}

		switch kp.String() {
		case "up", "ctrl+p":
			m.moveField(-1, termHeight)
			return formActionNone

		case "down", "ctrl+n":
			if len(m.fields) == 1 && f.param.Type == store.ParamTypeCombobox && f.enabled && len(f.param.Options) > 0 {
				m.openComboboxPicker(m.cursor, false)
				if len(f.comboMatch) > 0 {
					f.comboCursor = 0
					m.clampComboOffset(f, termHeight)
				}
				return formActionNone
			}
			m.moveField(1, termHeight)
			return formActionNone

		case "enter":
			return m.trySubmit(termHeight)
		}

		return m.updateFieldKey(kp, termHeight)
	}

	// Non-key messages (e.g. tea.PasteMsg) route to editable fields.
	if _, ok := msg.(tea.PasteMsg); ok {
		return m.updateFieldPaste(msg)
	}

	return formActionNone
}

func (m *formModel) updateFilePickerKey(kp tea.KeyPressMsg, termHeight int) formAction {
	f := &m.fields[m.cursor]
	m.missingKey = ""

	switch kp.String() {
	case "up", "ctrl+p":
		m.moveFileCursor(f, -1, termHeight)
		return formActionNone

	case "down", "ctrl+n":
		m.moveFileCursor(f, 1, termHeight)
		return formActionNone

	case "pgup":
		m.pageFileCursor(f, -m.pickerVisibleRows(termHeight), termHeight)
		return formActionNone

	case "pgdown":
		m.pageFileCursor(f, m.pickerVisibleRows(termHeight), termHeight)
		return formActionNone

	case "enter":
		if len(f.fileMatch) > 0 && f.fileCursor >= 0 && f.fileCursor < len(f.fileMatch) {
			f.input.SetValue(f.fileMatch[f.fileCursor].Path)
		}
		f.pickerOpen = false
		f.fileDirty = false
		if m.cursor < len(m.fields)-1 {
			m.moveField(1, termHeight)
		}
		return formActionNone

	case "space", "ctrl+t":
		if f.param.Optional {
			f.enabled = !f.enabled
			if !f.enabled {
				f.pickerOpen = false
				f.fileDirty = false
			}
			return formActionNone
		}
		if kp.String() == "ctrl+t" {
			return formActionNone
		}
	}

	allowSpace := !f.param.Optional
	if _, changed := f.input.HandleMsg(kp, allowSpace, true); changed {
		f.fileDirty = true
		m.refilterFileField(f)
	}
	return formActionNone
}

func (m *formModel) updateComboboxPickerKey(kp tea.KeyPressMsg, termHeight int) formAction {
	f := &m.fields[m.cursor]
	m.missingKey = ""

	switch kp.String() {
	case "down", "ctrl+n":
		if len(f.comboMatch) == 0 {
			m.moveField(1, termHeight)
			return formActionNone
		}
		if f.comboCursor < 0 {
			f.comboCursor = 0
		} else {
			f.comboCursor = (f.comboCursor + 1) % len(f.comboMatch)
		}
		m.clampComboOffset(f, termHeight)
		return formActionNone

	case "up", "ctrl+p":
		if f.comboCursor < 0 {
			if len(m.fields) > 1 {
				m.moveField(-1, termHeight)
			} else if len(f.comboMatch) > 0 {
				f.comboCursor = len(f.comboMatch) - 1
				m.clampComboOffset(f, termHeight)
			}
			return formActionNone
		}
		if f.comboCursor == 0 {
			f.comboCursor = -1
			f.comboOffset = 0
			return formActionNone
		}
		f.comboCursor--
		m.clampComboOffset(f, termHeight)
		return formActionNone

	case "pgdown":
		if len(f.comboMatch) == 0 {
			return formActionNone
		}
		if f.comboCursor < 0 {
			f.comboCursor = 0
			m.clampComboOffset(f, termHeight)
		} else {
			m.pageComboCursor(f, m.pickerVisibleRows(termHeight), termHeight)
		}
		return formActionNone

	case "pgup":
		if f.comboCursor < 0 || len(f.comboMatch) == 0 {
			return formActionNone
		}
		m.pageComboCursor(f, -m.pickerVisibleRows(termHeight), termHeight)
		return formActionNone

	case "enter":
		if f.comboCursor >= 0 && f.comboCursor < len(f.comboMatch) {
			f.input.SetValue(f.comboMatch[f.comboCursor])
			f.comboOpen = false
			f.comboEdited = false
			f.comboCursor = -1
			f.comboOffset = 0
			if m.cursor < len(m.fields)-1 {
				m.moveField(1, termHeight)
			}
			return formActionNone
		}
		return m.trySubmit(termHeight)

	case "space", "ctrl+t":
		if f.param.Optional {
			f.enabled = !f.enabled
			if !f.enabled {
				f.comboOpen = false
				f.comboEdited = false
				f.comboCursor = -1
				f.comboOffset = 0
			}
			return formActionNone
		}
		if kp.String() == "ctrl+t" {
			return formActionNone
		}
	}

	allowSpace := !f.param.Optional
	if handled, changed := f.input.HandleMsg(kp, allowSpace, true); handled {
		if changed {
			f.comboEdited = true
			m.refilterComboboxField(f)
		} else {
			f.comboCursor = -1
		}
	}
	return formActionNone
}

func (m *formModel) updateFieldKey(kp tea.KeyPressMsg, termHeight int) formAction {
	f := &m.fields[m.cursor]
	keyStr := kp.String()

	switch f.param.Type {
	case store.ParamTypeBoolean:
		switch keyStr {
		case "space", "left", "right", "ctrl+t":
			f.enabled = !f.enabled
			m.missingKey = ""
		}
		return formActionNone

	case store.ParamTypeSelect:
		switch keyStr {
		case "space", "ctrl+t":
			if f.param.Optional {
				f.enabled = !f.enabled
				m.missingKey = ""
			}
		case "left", "h":
			m.cycleSelect(f, -1)
			m.missingKey = ""
		case "right", "l":
			m.cycleSelect(f, 1)
			m.missingKey = ""
		}
		return formActionNone

	case store.ParamTypeCombobox:
		switch keyStr {
		case "space", "ctrl+t":
			if f.param.Optional {
				f.enabled = !f.enabled
				if f.enabled {
					m.openComboboxPicker(m.cursor, false)
				} else {
					f.comboOpen = false
					f.comboEdited = false
					f.comboCursor = -1
					f.comboOffset = 0
				}
				m.missingKey = ""
				return formActionNone
			}
			if keyStr == "ctrl+t" {
				return formActionNone
			}
		}

		if f.param.Optional && !f.enabled {
			if hasPrintableNonSpaceText(kp) {
				f.enabled = true
				f.input.HandleMsg(kp, false, true)
				m.openComboboxPicker(m.cursor, true)
				m.missingKey = ""
			}
			return formActionNone
		}

		// Combobox picker was closed after committing a choice; editing re-opens it.
		if handled, changed := f.input.HandleMsg(kp, !f.param.Optional, true); handled && changed {
			m.openComboboxPicker(m.cursor, true)
			m.missingKey = ""
		}
		return formActionNone

	case store.ParamTypeFile:
		switch keyStr {
		case "space", "ctrl+t":
			if f.param.Optional {
				f.enabled = !f.enabled
				if f.enabled {
					m.openFilePicker(m.cursor)
				} else {
					f.pickerOpen = false
				}
				m.missingKey = ""
				return formActionNone
			}
			if keyStr == "ctrl+t" {
				return formActionNone
			}
		}

		if f.param.Optional && !f.enabled {
			if hasPrintableNonSpaceText(kp) {
				f.enabled = true
				f.input.HandleMsg(kp, false, true)
				m.openFilePicker(m.cursor)
				f.fileDirty = true
				m.missingKey = ""
			}
			return formActionNone
		}

		// File picker was closed after committing a choice; editing re-opens it.
		if handled, changed := f.input.HandleMsg(kp, !f.param.Optional, true); handled {
			if changed {
				m.openFilePicker(m.cursor)
				f.fileDirty = true
				m.missingKey = ""
			}
		}
		return formActionNone

	default: // ParamTypeText
		switch keyStr {
		case "ctrl+t":
			if f.param.Optional {
				f.enabled = !f.enabled
				m.missingKey = ""
			}
			return formActionNone
		case "space":
			if f.param.Optional {
				f.enabled = !f.enabled
				m.missingKey = ""
				return formActionNone
			}
		}

		if f.param.Optional && !f.enabled {
			if hasPrintableNonSpaceText(kp) {
				f.enabled = true
				f.input.HandleMsg(kp, false, true)
				m.missingKey = ""
			}
			return formActionNone
		}

		if _, changed := f.input.HandleMsg(kp, !f.param.Optional, true); changed {
			m.missingKey = ""
		}
		return formActionNone
	}
}

func (m *formModel) updateFieldPaste(msg tea.Msg) formAction {
	f := &m.fields[m.cursor]
	switch f.param.Type {
	case store.ParamTypeText, store.ParamTypeCombobox, store.ParamTypeFile:
		if f.param.Optional && !f.enabled {
			f.enabled = true
		}
		if _, changed := f.input.HandleMsg(msg, true, true); changed {
			m.missingKey = ""
			if f.param.Type == store.ParamTypeFile {
				if !f.pickerOpen {
					m.openFilePicker(m.cursor)
				} else {
					m.refilterFileField(f)
				}
				f.fileDirty = true
			}
			if f.param.Type == store.ParamTypeCombobox {
				if !f.comboOpen {
					m.openComboboxPicker(m.cursor, true)
				} else {
					f.comboEdited = true
					m.refilterComboboxField(f)
				}
			}
		}
	}
	return formActionNone
}

func (m *formModel) trySubmit(termHeight int) formAction {
	_, res := m.RenderResult()
	if len(res.Missing) > 0 {
		m.missingKey = res.Missing[0]
		for i, f := range m.fields {
			if f.param.Key == m.missingKey {
				m.focusField(i, termHeight)
				break
			}
		}
		return formActionNone
	}
	return formActionSubmit
}

func (m *formModel) moveField(delta int, termHeight int) {
	n := m.totalRows()
	if n == 0 {
		return
	}
	next := (m.cursor + delta%n + n) % n
	m.focusField(next, termHeight)
}

func (m *formModel) focusField(idx int, termHeight int) {
	if idx < 0 || idx >= m.totalRows() {
		return
	}
	moved := idx != m.cursor
	if moved {
		if m.cursor >= 0 && m.cursor < len(m.fields) {
			m.closeFilePicker(m.cursor, true)
			m.closeComboboxPicker(m.cursor, true)
		}
		m.cursor = idx
	}
	if m.cursor < len(m.fields) && m.fields[m.cursor].enabled {
		switch m.fields[m.cursor].param.Type {
		case store.ParamTypeFile:
			m.openFilePicker(m.cursor)
		case store.ParamTypeCombobox:
			if moved {
				m.openComboboxPicker(m.cursor, false)
			}
		}
	}
	m.clampOffset(termHeight)
}

func (m *formModel) cycleSelect(f *formField, delta int) {
	n := len(f.param.Options)
	if n == 0 {
		return
	}
	if f.param.Optional && !f.enabled {
		f.enabled = true
	}
	idx := 0
	for i, opt := range f.param.Options {
		if opt == f.selected {
			idx = i
			break
		}
	}
	f.selected = f.param.Options[(idx+delta%n+n)%n]
}

func (m *formModel) pageComboCursor(f *formField, delta int, termHeight int) {
	n := len(f.comboMatch)
	if n == 0 {
		f.comboCursor = -1
		f.comboOffset = 0
		return
	}
	f.comboCursor += delta
	if f.comboCursor < 0 {
		f.comboCursor = 0
	}
	if f.comboCursor >= n {
		f.comboCursor = n - 1
	}
	m.clampComboOffset(f, termHeight)
}

func (m formModel) clampComboOffset(f *formField, termHeight int) {
	vis := m.pickerVisibleRows(termHeight)
	if f.comboCursor >= 0 {
		if f.comboCursor < f.comboOffset {
			f.comboOffset = f.comboCursor
		}
		if f.comboCursor >= f.comboOffset+vis {
			f.comboOffset = f.comboCursor - vis + 1
		}
	}
	maxOff := len(f.comboMatch) - vis
	if maxOff < 0 {
		maxOff = 0
	}
	if f.comboOffset > maxOff {
		f.comboOffset = maxOff
	}
	if f.comboOffset < 0 {
		f.comboOffset = 0
	}
}

func (m *formModel) moveFileCursor(f *formField, delta int, termHeight int) {
	n := len(f.fileMatch)
	if n == 0 {
		f.fileCursor = 0
		f.fileOffset = 0
		return
	}
	f.fileCursor = (f.fileCursor + delta%n + n) % n
	f.fileDirty = true
	m.clampFileOffset(f, termHeight)
}

func (m *formModel) pageFileCursor(f *formField, delta int, termHeight int) {
	n := len(f.fileMatch)
	if n == 0 {
		f.fileCursor = 0
		f.fileOffset = 0
		return
	}
	f.fileCursor += delta
	if f.fileCursor < 0 {
		f.fileCursor = 0
	}
	if f.fileCursor >= n {
		f.fileCursor = n - 1
	}
	f.fileDirty = true
	m.clampFileOffset(f, termHeight)
}

func (m formModel) pickerVisibleRows(termHeight int) int {
	limit := defaultMaxPickerRows
	if termHeight > 0 {
		avail := termHeight - 13
		if avail < 2 {
			avail = 2
		}
		if avail < limit {
			limit = avail
		}
	}
	return limit
}

func (m formModel) clampFileOffset(f *formField, termHeight int) {
	vis := m.pickerVisibleRows(termHeight)
	if f.fileCursor < f.fileOffset {
		f.fileOffset = f.fileCursor
	}
	if f.fileCursor >= f.fileOffset+vis {
		f.fileOffset = f.fileCursor - vis + 1
	}
	maxOff := len(f.fileMatch) - vis
	if maxOff < 0 {
		maxOff = 0
	}
	if f.fileOffset > maxOff {
		f.fileOffset = maxOff
	}
	if f.fileOffset < 0 {
		f.fileOffset = 0
	}
}

func (m formModel) visibleFields(termHeight int) int {
	limit := defaultMaxFields
	if termHeight > 0 {
		avail := termHeight - 10
		if avail < minFormFields {
			avail = minFormFields
		}
		if avail < limit {
			limit = avail
		}
	}
	return limit
}

func (m *formModel) clampOffset(termHeight int) {
	vis := m.visibleFields(termHeight)
	if m.cursor < m.offset {
		m.offset = m.cursor
	}
	if m.cursor >= m.offset+vis {
		m.offset = m.cursor - vis + 1
	}
	maxOff := m.totalRows() - vis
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

func (m formModel) View(s Styles, inner int, termHeight int) string {
	titleBudget := max(inner-6, 1) // "avo / " = 6 cells
	header := s.Brand.Render("avo") + s.Dim.Render(" / ") + s.Bright.Render(truncatePlain(m.cmd.Name, titleBudget))

	in, res := m.RenderResult()
	preview := wrapText(s.Dim.Render("$ ")+highlightRendered(m.cmd, res, in, m.FocusedKey(), s), inner)

	vis := m.visibleFields(termHeight)
	offset := m.offset
	if m.cursor < offset {
		offset = m.cursor
	}
	if m.cursor >= offset+vis {
		offset = m.cursor - vis + 1
	}
	end := offset + vis
	if end > m.totalRows() {
		end = m.totalRows()
	}

	ctrlMax := max(inner-formPrefixWidth, 1)
	rows := make([]string, 0, (end-offset)+defaultMaxPickerRows)

	for i := offset; i < end; i++ {
		if i == len(m.fields) {
			focused := i == m.cursor
			ptr := "  "
			if focused {
				ptr = s.GreenBold.Render("❯ ")
			}
			labelText := "pipe"
			labelPad := strings.Repeat(" ", max(formLabelColWidth-lipgloss.Width(labelText), 0))
			var label string
			var ctrl string
			if focused {
				label = s.CreamBold.Render(labelText) + labelPad
				ctrl = m.pipeInput.RenderFocused(s, ctrlMax)
			} else {
				label = s.Muted.Render(labelText) + labelPad
				if val := m.pipeInput.Value(); val != "" {
					ctrl = s.Text.Render(truncatePlain(val, ctrlMax))
				} else {
					ctrl = s.Dim.Render(truncatePlain(pipePlaceholder, ctrlMax))
				}
			}
			rows = append(rows, ptr+label+ctrl)
			continue
		}

		f := m.fields[i]
		focused := i == m.cursor

		ptr := "  "
		if focused {
			ptr = s.GreenBold.Render("❯ ")
		}

		labelText := truncatePlain(f.param.DisplayLabel(), formLabelMaxWidth)
		labelPad := strings.Repeat(" ", max(formLabelColWidth-lipgloss.Width(labelText), 0))
		var label string
		switch {
		case focused && !f.enabled:
			label = s.Cream.Strikethrough(true).Render(labelText) + labelPad
		case focused:
			label = s.CreamBold.Render(labelText) + labelPad
		case !f.enabled:
			label = s.Dim.Strikethrough(true).Render(labelText) + labelPad
		default:
			label = s.Muted.Render(labelText) + labelPad
		}

		showRequiredHint := focused && m.missingKey != "" && m.missingKey == f.param.Key
		ctrl := m.renderControl(f, focused, showRequiredHint, s, ctrlMax)
		rows = append(rows, ptr+label+ctrl)

		if focused && f.param.Type == store.ParamTypeFile && f.pickerOpen && f.enabled {
			rows = append(rows, m.renderFilePickerRows(f, s, inner, termHeight)...)
		}
		if focused && f.param.Type == store.ParamTypeCombobox && f.comboOpen && f.enabled && len(f.param.Options) > 0 {
			rows = append(rows, m.renderComboboxPickerRows(f, s, inner, termHeight)...)
		}
	}

	help := renderHelp(s, m.helpPairs(), inner)

	return strings.Join([]string{
		header,
		preview,
		dividerLine(s, inner),
		strings.Join(rows, "\n"),
		"",
		help,
	}, "\n")
}

func (m formModel) helpPairs() [][2]string {
	submitLabel := "run"
	if m.cmd.Confirm {
		submitLabel = "confirm"
	}

	if m.onPipeRow() {
		var pairs [][2]string
		if m.totalRows() > 1 {
			pairs = append(pairs, [2]string{"↑↓", "field"})
		}
		pairs = append(pairs, [2]string{"↵", submitLabel}, [2]string{"esc", "back"})
		return pairs
	}

	if m.cursor < 0 || m.cursor >= len(m.fields) {
		return [][2]string{{"↵", submitLabel}, {"esc", "back"}}
	}

	f := m.fields[m.cursor]
	if f.param.Type == store.ParamTypeFile && f.pickerOpen && f.enabled {
		pairs := [][2]string{
			{"↑↓", "file"},
			{"↵", "select"},
		}
		if len(m.fields) > 1 {
			pairs = append(pairs, [2]string{"tab", "field"})
		}
		if f.param.Optional {
			pairs = append(pairs, [2]string{"space", "toggle"})
		}
		pairs = append(pairs, [2]string{"esc", "back"})
		return pairs
	}

	if f.param.Type == store.ParamTypeCombobox && f.comboOpen && f.enabled {
		var pairs [][2]string
		if len(f.comboMatch) > 0 {
			pairs = append(pairs, [2]string{"↑↓", "preset"})
			if len(m.fields) > 1 {
				pairs = append(pairs, [2]string{"tab", "field"})
			}
		} else if len(m.fields) > 1 {
			pairs = append(pairs, [2]string{"↑↓", "field"})
		}
		if f.param.Optional {
			pairs = append(pairs, [2]string{"space", "exclude"})
		}
		if f.comboCursor >= 0 {
			pairs = append(pairs, [2]string{"↵", "select"})
		} else {
			pairs = append(pairs, [2]string{"↵", submitLabel})
		}
		pairs = append(pairs, [2]string{"esc", "back"})
		return pairs
	}

	var pairs [][2]string
	if len(m.fields) > 1 {
		pairs = append(pairs, [2]string{"↑↓", "field"})
	}
	if f.param.Type == store.ParamTypeSelect {
		pairs = append(pairs, [2]string{"←→", "option"})
	}
	if f.param.IsToggleable() {
		label := "exclude"
		if !f.enabled {
			label = "include"
		}
		pairs = append(pairs, [2]string{"space", label})
	}
	pairs = append(pairs, [2]string{"↵", submitLabel}, [2]string{"esc", "back"})
	return pairs
}

func (m formModel) renderControl(f formField, focused bool, showRequired bool, s Styles, maxWidth int) string {
	if !focused {
		return renderUnfocusedControl(f, s, maxWidth)
	}

	switch f.param.Type {
	case store.ParamTypeBoolean:
		return renderBooleanControl(f, s, maxWidth)
	case store.ParamTypeSelect:
		return renderSelectControl(f, s, maxWidth)
	case store.ParamTypeCombobox:
		return renderTextControl(f, showRequired, s, maxWidth)
	case store.ParamTypeFile:
		return renderTextControl(f, showRequired, s, maxWidth)
	default:
		return renderTextControl(f, showRequired, s, maxWidth)
	}
}

// renderUnfocusedControl keeps inactive rows quiet and scannable: plain current
// value only, aligned in the exact same column as the focused control.
func renderUnfocusedControl(f formField, s Styles, maxWidth int) string {
	switch f.param.Type {
	case store.ParamTypeBoolean:
		if f.enabled {
			return s.Text.Render(truncatePlain("on", maxWidth))
		}
		return s.Dim.Render(truncatePlain("off", maxWidth))

	case store.ParamTypeSelect:
		if f.param.Optional && !f.enabled {
			return s.Dim.Strikethrough(true).Render(truncatePlain(f.selected, maxWidth))
		}
		return s.Text.Render(truncatePlain(f.selected, maxWidth))

	default: // text, combobox, file
		val := f.input.Value()
		if f.param.Optional {
			if !f.enabled {
				if val == "" {
					return s.Dim.Render(truncatePlain("off", maxWidth))
				}
				return s.Dim.Strikethrough(true).Render(truncatePlain(val, maxWidth))
			}
			if val == "" {
				return s.Dim.Render(truncatePlain("off", maxWidth))
			}
			return s.Text.Render(truncatePlain(val, maxWidth))
		}
		if val == "" {
			return s.Dim.Render(truncatePlain("{"+f.param.Key+"}", maxWidth))
		}
		return s.Text.Render(truncatePlain(val, maxWidth))
	}
}

func renderBooleanControl(f formField, s Styles, maxWidth int) string {
	if f.enabled {
		return s.Bright.Render(truncatePlain("on", maxWidth))
	}
	return s.Dim.Render(truncatePlain("off", maxWidth))
}

func renderTextControl(f formField, showRequired bool, s Styles, maxWidth int) string {
	val := f.input.Value()

	if f.param.Optional && !f.enabled {
		if val == "" {
			return s.Dim.Render(truncatePlain("off", maxWidth))
		}
		return s.Dim.Strikethrough(true).Render(truncatePlain(val, maxWidth))
	}

	if showRequired && val == "" && maxWidth >= 10 {
		return s.GreenBold.Render("▏") + " " + s.Cream.Render("required")
	}
	return f.input.RenderFocused(s, maxWidth)
}

func renderSelectControl(f formField, s Styles, maxWidth int) string {
	if f.param.Optional && !f.enabled {
		return s.Dim.Strikethrough(true).Render(truncatePlain(f.selected, maxWidth))
	}

	opts := f.param.Options
	if len(opts) == 0 {
		return ""
	}
	rem := maxWidth

	activeIdx := 0
	for i, opt := range opts {
		if opt == f.selected {
			activeIdx = i
			break
		}
	}

	// Render pills in an active-centered sliding window (max 3 visible options)
	// bounded by rem, with quiet ‹ / › indicators whenever options are clipped.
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
		maxPillText := max(rem-2, 1)
		if i == activeIdx {
			maxPillText = max(rem-arrowReserve-2, 1)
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
	for end-start+1 < maxSelectVisible {
		expanded := false
		if start > 0 && end-start+1 < maxSelectVisible && selectWindowWidth(widths, n, start-1, end) <= rem {
			start--
			expanded = true
		}
		if end+1 < n && end-start+1 < maxSelectVisible && selectWindowWidth(widths, n, start, end+1) <= rem {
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

func selectWindowWidth(widths []int, n, start, end int) int {
	w := 0
	if start > 0 {
		w += 2 // "‹ "
	}
	if end < n-1 {
		w += 2 // " ›"
	}
	for i := start; i <= end; i++ {
		if i > start {
			w++ // single space between pills
		}
		w += widths[i]
	}
	return w
}

func (m formModel) renderComboboxPickerRows(f formField, s Styles, inner int, termHeight int) []string {
	if len(f.comboMatch) == 0 {
		msg := "No matching presets (↵ to use custom value)"
		return []string{"      " + s.Dim.Render(truncatePlain(msg, max(inner-6, 1)))}
	}

	vis := m.pickerVisibleRows(termHeight)
	offset := f.comboOffset
	if f.comboCursor >= 0 {
		if f.comboCursor < offset {
			offset = f.comboCursor
		}
		if f.comboCursor >= offset+vis {
			offset = f.comboCursor - vis + 1
		}
	}
	end := offset + vis
	if end > len(f.comboMatch) {
		end = len(f.comboMatch)
	}

	curVal := f.input.Value()
	optMax := max(inner-6, 1)
	rows := make([]string, 0, end-offset)
	for i := offset; i < end; i++ {
		opt := f.comboMatch[i]
		optText := truncatePlain(string(sanitizeSingleLine(opt)), optMax)
		switch {
		case i == f.comboCursor:
			rows = append(rows, "    "+s.GreenBold.Render("❯ "+optText))
		case f.comboCursor < 0 && opt == curVal:
			rows = append(rows, "      "+s.Text.Render(optText))
		default:
			rows = append(rows, "      "+s.Muted.Render(optText))
		}
	}
	return rows
}

func (m formModel) renderFilePickerRows(f formField, s Styles, inner int, termHeight int) []string {
	if len(f.fileMatch) == 0 {
		msg := "No matching files (↵ to use typed path)"
		return []string{"      " + s.Dim.Render(truncatePlain(msg, max(inner-6, 1)))}
	}

	vis := m.pickerVisibleRows(termHeight)
	offset := f.fileOffset
	if f.fileCursor < offset {
		offset = f.fileCursor
	}
	if f.fileCursor >= offset+vis {
		offset = f.fileCursor - vis + 1
	}
	end := offset + vis
	if end > len(f.fileMatch) {
		end = len(f.fileMatch)
	}

	rows := make([]string, 0, end-offset)
	for i := offset; i < end; i++ {
		e := f.fileMatch[i]
		sel := i == f.fileCursor

		sizeW := lipgloss.Width(e.SizeLabel)
		// Left indent is 6 cells ("    ❯ " or "      "); keep at least 1 cell gap before size.
		pathMax := max(inner-6-sizeW-1, 1)
		pathText := truncatePlain(e.Path, pathMax)

		var left string
		if sel {
			left = "    " + s.GreenBold.Render("❯ "+pathText)
		} else {
			left = "      " + s.Muted.Render(pathText)
		}
		rows = append(rows, joinLR(left, s.Dim.Render(e.SizeLabel), inner))
	}
	return rows
}
