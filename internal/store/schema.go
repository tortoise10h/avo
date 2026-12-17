package store

import (
	"bytes"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"time"
)

// SchemaVersion is the current supported commands.json schema version.
const SchemaVersion = 1

// CommandFile is the top-level JSON structure stored in commands.json.
type CommandFile struct {
	Schema   string    `json:"$schema,omitempty"`
	Version  int       `json:"version"`
	Commands []Command `json:"commands"`
}

// NewCommandFile constructs a valid CommandFile initialized to SchemaVersion.
func NewCommandFile(commands ...Command) CommandFile {
	if commands == nil {
		commands = []Command{}
	}
	return CommandFile{
		Version:  SchemaVersion,
		Commands: commands,
	}
}

// Command defines a saved parameterized (or raw) shell command template.
type Command struct {
	ID          string    `json:"id"`
	Name        string    `json:"name"`
	Description string    `json:"description,omitempty"`
	Tags        []string  `json:"tags,omitempty"`
	Template    string    `json:"template"`
	Confirm     bool      `json:"confirm"`
	Params      []Param   `json:"params,omitempty"`
	LastRunAt   time.Time `json:"last_run_at,omitzero"`
}

// ParamType enumerates the supported typed parameter inputs.
type ParamType string

const (
	ParamTypeText     ParamType = "text"
	ParamTypeSelect   ParamType = "select"
	ParamTypeCombobox ParamType = "combobox"
	ParamTypeBoolean  ParamType = "boolean"
	ParamTypeFile     ParamType = "file"
)

// IsValid reports whether t is a recognized parameter type.
func (t ParamType) IsValid() bool {
	switch t {
	case ParamTypeText, ParamTypeSelect, ParamTypeCombobox, ParamTypeBoolean, ParamTypeFile:
		return true
	default:
		return false
	}
}

// Param defines one placeholder parameter in a Command template.
//
// Standalone boolean flags use Type="boolean" with Flag (e.g. "-d") and
// Default=BoolDefault(true|false). Value parameters ("text", "select",
// "combobox", "file") are required by default; set Optional=true (with optional
// Flag like "-v" or Format like "--tail={value}") for toggleable parameters.
type Param struct {
	Key      string       `json:"key"`
	Label    string       `json:"label,omitempty"`
	Type     ParamType    `json:"type"`
	Default  DefaultValue `json:"default,omitzero"`
	Options  []string     `json:"options,omitempty"`
	Optional bool         `json:"optional,omitempty"`
	Flag     string       `json:"flag,omitempty"`
	Format   string       `json:"format,omitempty"`
}

// DisplayLabel returns Label when set, falling back to Key.
func (p Param) DisplayLabel() string {
	if p.Label != "" {
		return p.Label
	}
	return p.Key
}

// IsRequired reports whether a non-empty value is required before execution.
func (p Param) IsRequired() bool {
	return p.Type != ParamTypeBoolean && !p.Optional
}

// IsToggleable reports whether the parameter can be toggled on/off in the form.
func (p Param) IsToggleable() bool {
	return p.Type == ParamTypeBoolean || p.Optional
}

// DefaultEnabled reports the initial runtime toggle state when the form opens.
//   - Boolean params use Default.Bool() (false if omitted).
//   - Required value params always return true.
//   - Optional value params start enabled when a non-empty Default is set.
func (p Param) DefaultEnabled() bool {
	if p.Type == ParamTypeBoolean {
		return p.Default.Bool()
	}
	if !p.Optional {
		return true
	}
	return p.Default.IsSet() && p.Default.String() != ""
}

// DefaultValue represents a strict JSON default value that is either a string
// (for text, select, combobox, file) or a boolean (for boolean).
type DefaultValue struct {
	set     bool
	isBool  bool
	strVal  string
	boolVal bool
}

// StringDefault creates a string DefaultValue.
func StringDefault(v string) DefaultValue {
	return DefaultValue{
		set:    true,
		strVal: v,
	}
}

// BoolDefault creates a boolean DefaultValue.
func BoolDefault(v bool) DefaultValue {
	return DefaultValue{
		set:     true,
		isBool:  true,
		boolVal: v,
	}
}

// IsSet reports whether a default value was explicitly provided.
func (d DefaultValue) IsSet() bool {
	return d.set
}

// IsZero implements json.isZeroer so encoding/json omits unset defaults with omitzero.
func (d DefaultValue) IsZero() bool {
	return !d.set
}

// IsBool reports whether the default value is a boolean.
func (d DefaultValue) IsBool() bool {
	return d.set && d.isBool
}

// String returns the string value (or "" if unset or boolean).
func (d DefaultValue) String() string {
	if !d.set || d.isBool {
		return ""
	}
	return d.strVal
}

// Bool returns the boolean value (or false if unset or string).
func (d DefaultValue) Bool() bool {
	if !d.set || !d.isBool {
		return false
	}
	return d.boolVal
}

// MarshalJSON encodes DefaultValue as a JSON string or boolean.
func (d DefaultValue) MarshalJSON() ([]byte, error) {
	if !d.set {
		return []byte("null"), nil
	}
	if d.isBool {
		return json.Marshal(d.boolVal)
	}
	return json.Marshal(d.strVal)
}

// UnmarshalJSON strictly decodes a JSON string, boolean, or null into DefaultValue.
func (d *DefaultValue) UnmarshalJSON(data []byte) error {
	trimmed := bytes.TrimSpace(data)
	if bytes.Equal(trimmed, []byte("null")) {
		*d = DefaultValue{}
		return nil
	}

	var b bool
	if err := json.Unmarshal(trimmed, &b); err == nil {
		*d = BoolDefault(b)
		return nil
	}

	var s string
	if err := json.Unmarshal(trimmed, &s); err == nil {
		*d = StringDefault(s)
		return nil
	}

	return fmt.Errorf("default must be a string or boolean, got %s", string(trimmed))
}

// UnmarshalCommandFile strictly parses and validates a commands.json payload.
// Unknown JSON fields and trailing tokens are rejected.
func UnmarshalCommandFile(data []byte) (CommandFile, error) {
	var cf CommandFile
	dec := json.NewDecoder(bytes.NewReader(data))
	dec.DisallowUnknownFields()

	if err := dec.Decode(&cf); err != nil {
		return CommandFile{}, fmt.Errorf("decode commands file: %w", err)
	}

	if err := dec.Decode(&struct{}{}); err != io.EOF {
		if err == nil {
			return CommandFile{}, errors.New("decode commands file: unexpected trailing JSON content")
		}
		return CommandFile{}, fmt.Errorf("decode commands file: unexpected trailing content: %w", err)
	}

	if cf.Commands == nil {
		cf.Commands = []Command{}
	}

	if err := cf.Validate(); err != nil {
		return CommandFile{}, err
	}

	return cf, nil
}

// MarshalCommandFile validates and encodes a CommandFile as human- and
// agent-readable 2-space indented JSON without HTML escaping.
func MarshalCommandFile(cf CommandFile) ([]byte, error) {
	if cf.Commands == nil {
		cf.Commands = []Command{}
	}

	if err := cf.Validate(); err != nil {
		return nil, err
	}

	var buf bytes.Buffer
	enc := json.NewEncoder(&buf)
	enc.SetEscapeHTML(false)
	enc.SetIndent("", "  ")

	if err := enc.Encode(cf); err != nil {
		return nil, fmt.Errorf("encode commands file: %w", err)
	}

	return buf.Bytes(), nil
}
