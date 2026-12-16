package store

import (
	"fmt"
	"slices"
	"strings"
)

const formatValueToken = "{value}"

// Validate checks the entire CommandFile against the strict avo schema rules.
func (cf CommandFile) Validate() error {
	if cf.Version != SchemaVersion {
		return fmt.Errorf("unsupported schema version %d (expected %d)", cf.Version, SchemaVersion)
	}

	seenIDs := make(map[string]int, len(cf.Commands))
	for i, cmd := range cf.Commands {
		if err := cmd.Validate(); err != nil {
			if cmd.ID != "" {
				return fmt.Errorf("command[%d] (%q): %w", i, cmd.ID, err)
			}
			return fmt.Errorf("command[%d]: %w", i, err)
		}
		if prev, exists := seenIDs[cmd.ID]; exists {
			return fmt.Errorf("command[%d] (%q): duplicate id already used by command[%d]", i, cmd.ID, prev)
		}
		seenIDs[cmd.ID] = i
	}

	return nil
}

// Validate checks a single Command's metadata, parameters, and template placeholders.
func (c Command) Validate() error {
	if !isValidID(c.ID) {
		return fmt.Errorf("invalid id %q: must start with alphanumeric and contain only letters, digits, '.', '_', or '-'", c.ID)
	}

	if strings.TrimSpace(c.Name) == "" {
		return fmt.Errorf("name must not be empty")
	}

	if strings.TrimSpace(c.Template) == "" {
		return fmt.Errorf("template must not be empty")
	}

	seenTags := make(map[string]struct{}, len(c.Tags))
	for i, tag := range c.Tags {
		if strings.TrimSpace(tag) == "" {
			return fmt.Errorf("tags[%d] must not be empty", i)
		}
		if _, dup := seenTags[tag]; dup {
			return fmt.Errorf("duplicate tag %q", tag)
		}
		seenTags[tag] = struct{}{}
	}

	declared := make(map[string]struct{}, len(c.Params))
	for i, p := range c.Params {
		if err := p.Validate(); err != nil {
			if p.Key != "" {
				return fmt.Errorf("param %q: %w", p.Key, err)
			}
			return fmt.Errorf("params[%d]: %w", i, err)
		}
		if _, dup := declared[p.Key]; dup {
			return fmt.Errorf("duplicate param key %q", p.Key)
		}
		declared[p.Key] = struct{}{}
	}

	placeholders := extractTemplatePlaceholders(c.Template)
	used := make(map[string]struct{}, len(placeholders))
	for _, key := range placeholders {
		used[key] = struct{}{}
		if _, ok := declared[key]; !ok {
			return fmt.Errorf("template placeholder {%s} has no matching param definition", key)
		}
	}

	for _, p := range c.Params {
		if _, ok := used[p.Key]; !ok {
			return fmt.Errorf("param %q is not referenced in template", p.Key)
		}
	}

	return nil
}

// Validate checks a single Param's type, constraints, options, defaults, and flag rules.
func (p Param) Validate() error {
	if !isValidParamKey(p.Key) {
		return fmt.Errorf("invalid key %q: must start with a letter or '_' and contain only letters, digits, '_', or '-'", p.Key)
	}

	if !p.Type.IsValid() {
		return fmt.Errorf("invalid type %q (expected text, select, combobox, boolean, or file)", p.Type)
	}

	if p.Flag != "" && p.Format != "" {
		return fmt.Errorf("flag and format cannot both be set")
	}

	if p.Flag != "" && strings.TrimSpace(p.Flag) == "" {
		return fmt.Errorf("flag must not be whitespace-only")
	}

	if p.Format != "" {
		if strings.TrimSpace(p.Format) == "" {
			return fmt.Errorf("format must not be whitespace-only")
		}
		if !strings.Contains(p.Format, formatValueToken) {
			return fmt.Errorf("format %q must contain %s placeholder", p.Format, formatValueToken)
		}
	}

	switch p.Type {
	case ParamTypeBoolean:
		if strings.TrimSpace(p.Flag) == "" {
			return fmt.Errorf("boolean param requires a non-empty flag")
		}
		if p.Format != "" {
			return fmt.Errorf("boolean param cannot use format; use flag instead")
		}
		if len(p.Options) > 0 {
			return fmt.Errorf("boolean param cannot define options")
		}
		if p.Default.IsSet() && !p.Default.IsBool() {
			return fmt.Errorf("boolean param default must be a boolean")
		}

	case ParamTypeSelect, ParamTypeCombobox:
		if err := validateValueParamCommon(p); err != nil {
			return err
		}
		if len(p.Options) == 0 {
			return fmt.Errorf("%s param requires at least one option", p.Type)
		}
		seenOpts := make(map[string]struct{}, len(p.Options))
		for i, opt := range p.Options {
			if strings.TrimSpace(opt) == "" {
				return fmt.Errorf("options[%d] must not be empty", i)
			}
			if _, dup := seenOpts[opt]; dup {
				return fmt.Errorf("duplicate option %q", opt)
			}
			seenOpts[opt] = struct{}{}
		}
		if p.Type == ParamTypeSelect && p.Default.IsSet() && p.Default.String() != "" {
			if !slices.Contains(p.Options, p.Default.String()) {
				return fmt.Errorf("default %q must be one of options", p.Default.String())
			}
		}

	case ParamTypeText, ParamTypeFile:
		if err := validateValueParamCommon(p); err != nil {
			return err
		}
		if len(p.Options) > 0 {
			return fmt.Errorf("%s param cannot define options", p.Type)
		}
	}

	return nil
}

func validateValueParamCommon(p Param) error {
	if p.Default.IsSet() && p.Default.IsBool() {
		return fmt.Errorf("%s param default must be a string", p.Type)
	}
	return nil
}

func isValidID(id string) bool {
	if id == "" {
		return false
	}
	for i := 0; i < len(id); i++ {
		ch := id[i]
		if i == 0 {
			if !isASCIIAlphaNum(ch) {
				return false
			}
			continue
		}
		if !isASCIIAlphaNum(ch) && ch != '.' && ch != '_' && ch != '-' {
			return false
		}
	}
	return true
}

func isValidParamKey(key string) bool {
	if key == "" {
		return false
	}
	for i := 0; i < len(key); i++ {
		ch := key[i]
		if i == 0 {
			if !isASCIIAlpha(ch) && ch != '_' {
				return false
			}
			continue
		}
		if !isASCIIAlphaNum(ch) && ch != '_' && ch != '-' {
			return false
		}
	}
	return true
}

func isASCIIAlpha(ch byte) bool {
	return (ch >= 'a' && ch <= 'z') || (ch >= 'A' && ch <= 'Z')
}

func isASCIIAlphaNum(ch byte) bool {
	return isASCIIAlpha(ch) || (ch >= '0' && ch <= '9')
}

// extractTemplatePlaceholders scans tmpl in a single pass and returns every
// unescaped {key} placeholder key found.
//
// Rules:
//   - \{key} escapes a literal {key} so it is not treated as a placeholder.
//   - {{...}} (such as Go template expressions in docker/kubectl --format) is
//     treated as literal text, not a placeholder.
//   - Any {content} where content is not a valid param key (e.g. awk '{print $1}'
//     or JSON '{"a": 1}') is treated as literal text.
func extractTemplatePlaceholders(tmpl string) []string {
	var keys []string
	n := len(tmpl)

	for i := 0; i < n; i++ {
		if tmpl[i] == '\\' && i+1 < n && tmpl[i+1] == '{' {
			if end := matchPlaceholderClose(tmpl, i+1); end != -1 {
				i = end
				continue
			}
		}

		if tmpl[i] != '{' {
			continue
		}

		// Skip double-brace expressions like {{.Names}} or {{end}}.
		if i > 0 && tmpl[i-1] == '{' {
			continue
		}
		if i+1 < n && tmpl[i+1] == '{' {
			continue
		}

		end := matchPlaceholderClose(tmpl, i)
		if end == -1 {
			continue
		}

		keys = append(keys, tmpl[i+1:end])
		i = end
	}

	return keys
}

// matchPlaceholderClose checks if tmpl[openIdx:] starts with a valid {key}
// token and returns the index of the closing '}', or -1 if not.
func matchPlaceholderClose(tmpl string, openIdx int) int {
	n := len(tmpl)
	if openIdx >= n || tmpl[openIdx] != '{' {
		return -1
	}
	for j := openIdx + 1; j < n; j++ {
		if tmpl[j] == '}' {
			key := tmpl[openIdx+1 : j]
			if isValidParamKey(key) {
				return j
			}
			return -1
		}
		if tmpl[j] == '{' {
			return -1
		}
	}
	return -1
}
