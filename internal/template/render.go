package template

import (
	"errors"
	"fmt"
	"strings"

	"github.com/tortoise10h/avo/internal/store"
)

var (
	// ErrMissingRequired is returned by Result.Validate / RenderStrict when one
	// or more required parameters have an empty value.
	ErrMissingRequired = errors.New("missing required parameter values")

	// ErrUnknownPlaceholder is returned by Result.Validate / RenderStrict when
	// the template references a placeholder key not declared in Command.Params.
	ErrUnknownPlaceholder = errors.New("unknown template placeholder")
)

// SegmentKind identifies the semantic role of a rendered segment for single-pass
// TUI highlighting.
type SegmentKind int

const (
	// SegmentLiteral is static command text from the template.
	SegmentLiteral SegmentKind = iota
	// SegmentValue is a substituted parameter value (plain, flagged, or formatted).
	SegmentValue
	// SegmentFlag is a standalone enabled boolean flag (e.g. "-d").
	SegmentFlag
	// SegmentPlaceholder is an unfilled required (or undeclared) placeholder shown in preview.
	SegmentPlaceholder
	// SegmentSuffix is an optional one-off appended shell fragment (e.g. "| jq .").
	SegmentSuffix
)

// String returns a human-readable name for SegmentKind.
func (k SegmentKind) String() string {
	switch k {
	case SegmentLiteral:
		return "literal"
	case SegmentValue:
		return "value"
	case SegmentFlag:
		return "flag"
	case SegmentPlaceholder:
		return "placeholder"
	case SegmentSuffix:
		return "suffix"
	default:
		return "unknown"
	}
}

// Segment describes one contiguous span of the final rendered command string.
// For every Segment in Result.Segments, Result.Command[seg.Start:seg.End] == seg.Text.
type Segment struct {
	Kind     SegmentKind
	ParamKey string // Non-empty for SegmentValue, SegmentFlag, and SegmentPlaceholder.
	Text     string
	Start    int // Inclusive byte offset in Result.Command.
	End      int // Exclusive byte offset in Result.Command.
}

// Input holds runtime parameter values, toggle states, and an optional suffix
// for rendering a store.Command.
type Input struct {
	// Values maps param key to its runtime string value.
	// When a key is absent from Values, Param.Default.String() is used.
	// When a key is present with "", that explicit empty value overrides the default.
	Values map[string]string

	// Enabled maps param key to its runtime toggle state for boolean and optional params.
	// When a key is absent from Enabled, Param.DefaultEnabled() is used.
	// Ignored for required value params, which are always enabled.
	Enabled map[string]bool

	// Suffix is an optional one-off shell fragment appended to the command
	// (e.g. "| jq ." or "--dry-run"). Surrounding whitespace is trimmed.
	Suffix string
}

// NewInput constructs an Input pre-populated with each parameter's default
// value and initial toggle state from cmd.Params.
func NewInput(cmd store.Command) Input {
	values := make(map[string]string, len(cmd.Params))
	enabled := make(map[string]bool, len(cmd.Params))

	for _, p := range cmd.Params {
		if p.Type != store.ParamTypeBoolean {
			values[p.Key] = p.Default.String()
		}
		if p.IsToggleable() {
			enabled[p.Key] = p.DefaultEnabled()
		}
	}

	return Input{
		Values:  values,
		Enabled: enabled,
	}
}

// Result contains the rendered command string, structured highlight segments,
// and any validation diagnostics (missing required params or unknown placeholders).
type Result struct {
	Command  string
	Segments []Segment
	Missing  []string
	Unknown  []string
}

// Validate returns an error if the render result has any unknown placeholders
// or missing required parameter values.
func (r Result) Validate() error {
	if len(r.Unknown) > 0 {
		return fmt.Errorf("%w: %s", ErrUnknownPlaceholder, strings.Join(r.Unknown, ", "))
	}
	if len(r.Missing) > 0 {
		return fmt.Errorf("%w: %s", ErrMissingRequired, strings.Join(r.Missing, ", "))
	}
	return nil
}

// Render parses cmd.Template and renders it using input, falling back to
// parameter defaults for any keys not present in input.
//
// Render never fails and is safe to call on every keystroke in a live preview:
// missing required parameters are rendered as SegmentPlaceholder tokens and
// recorded in Result.Missing. Call RenderStrict or Result.Validate before executing.
func Render(cmd store.Command, input Input) Result {
	paramsByKey := make(map[string]store.Param, len(cmd.Params))
	for _, p := range cmd.Params {
		paramsByKey[p.Key] = p
	}

	tokens := Parse(cmd.Template)
	items := make([]renderItem, 0, len(tokens))

	var missing []string
	seenMissing := make(map[string]struct{})
	var unknown []string
	seenUnknown := make(map[string]struct{})

	for _, tok := range tokens {
		if tok.Kind == TokenLiteral {
			if tok.Text != "" {
				items = append(items, renderItem{
					seg: Segment{
						Kind: SegmentLiteral,
						Text: tok.Text,
					},
				})
			}
			continue
		}

		p, ok := paramsByKey[tok.Key]
		if !ok {
			if _, dup := seenUnknown[tok.Key]; !dup {
				seenUnknown[tok.Key] = struct{}{}
				unknown = append(unknown, tok.Key)
			}
			items = append(items, renderItem{
				seg: Segment{
					Kind:     SegmentPlaceholder,
					ParamKey: tok.Key,
					Text:     tok.Raw,
				},
			})
			continue
		}

		item, isMissing := resolveParamItem(p, input)
		if isMissing {
			if _, dup := seenMissing[p.Key]; !dup {
				seenMissing[p.Key] = struct{}{}
				missing = append(missing, p.Key)
			}
		}
		items = append(items, item)
	}

	segments := collapseAndMerge(items)

	if suffix := strings.TrimSpace(input.Suffix); suffix != "" {
		if len(segments) > 0 {
			if last := &segments[len(segments)-1]; last.Kind == SegmentLiteral {
				if !endsWithHorizSpace(last.Text) {
					last.Text += " "
				}
			} else {
				segments = append(segments, Segment{
					Kind: SegmentLiteral,
					Text: " ",
				})
			}
		}
		segments = append(segments, Segment{
			Kind: SegmentSuffix,
			Text: suffix,
		})
	}

	var b strings.Builder
	for i := range segments {
		start := b.Len()
		b.WriteString(segments[i].Text)
		segments[i].Start = start
		segments[i].End = b.Len()
	}

	return Result{
		Command:  b.String(),
		Segments: segments,
		Missing:  missing,
		Unknown:  unknown,
	}
}

// RenderStrict renders cmd using input and validates that no placeholders are
// undeclared and no required parameters are missing.
func RenderStrict(cmd store.Command, input Input) (Result, error) {
	res := Render(cmd, input)
	if err := res.Validate(); err != nil {
		return res, err
	}
	return res, nil
}

type renderItem struct {
	omitted bool
	seg     Segment
}

func resolveParamItem(p store.Param, input Input) (renderItem, bool) {
	if p.Type == store.ParamTypeBoolean {
		if resolveEnabled(p, input) {
			return renderItem{
				seg: Segment{
					Kind:     SegmentFlag,
					ParamKey: p.Key,
					Text:     p.Flag,
				},
			}, false
		}
		return renderItem{omitted: true}, false
	}

	val := resolveValue(p, input)

	if p.Optional {
		if !resolveEnabled(p, input) || val == "" {
			return renderItem{omitted: true}, false
		}
		return renderItem{
			seg: Segment{
				Kind:     SegmentValue,
				ParamKey: p.Key,
				Text:     formatParamValue(p, val),
			},
		}, false
	}

	// Required value parameter.
	if val == "" {
		return renderItem{
			seg: Segment{
				Kind:     SegmentPlaceholder,
				ParamKey: p.Key,
				Text:     formatParamValue(p, "{"+p.Key+"}"),
			},
		}, true
	}

	return renderItem{
		seg: Segment{
			Kind:     SegmentValue,
			ParamKey: p.Key,
			Text:     formatParamValue(p, val),
		},
	}, false
}

func resolveEnabled(p store.Param, input Input) bool {
	if input.Enabled != nil {
		if v, ok := input.Enabled[p.Key]; ok {
			return v
		}
	}
	return p.DefaultEnabled()
}

func resolveValue(p store.Param, input Input) string {
	if input.Values != nil {
		if v, ok := input.Values[p.Key]; ok {
			return v
		}
	}
	return p.Default.String()
}

// formatParamValue applies Param.Format or Param.Flag to val.
//   - Format: replaces "{value}" with val (e.g. "-vf scale={value}" -> "-vf scale=1280:-1").
//   - Flag ending with "=" or ":": concatenates directly (e.g. "--env=" + "prod" -> "--env=prod").
//   - Other Flag: joins with a single space (e.g. "-v" + "data:/var/lib/mysql").
//   - Neither: returns val as-is.
func formatParamValue(p store.Param, val string) string {
	if p.Format != "" {
		return strings.ReplaceAll(p.Format, "{value}", val)
	}
	if p.Flag != "" {
		if strings.HasSuffix(p.Flag, "=") || strings.HasSuffix(p.Flag, ":") {
			return p.Flag + val
		}
		return p.Flag + " " + val
	}
	return val
}

// collapseAndMerge removes omitted items, collapses redundant horizontal
// whitespace immediately adjacent to omitted spans without altering unrelated
// literal spacing, and merges adjacent SegmentLiteral segments.
func collapseAndMerge(items []renderItem) []Segment {
	// Work on a shallow copy so we can trim right-neighbor literals in place.
	work := make([]renderItem, len(items))
	copy(work, items)

	out := make([]Segment, 0, len(work))

	for i := 0; i < len(work); i++ {
		if !work[i].omitted {
			if work[i].seg.Text != "" {
				out = appendMergedSegment(out, work[i].seg)
			}
			continue
		}

		// Extend across consecutive omitted items separated only by horizontal spaces.
		end := i
		for k := i + 1; k < len(work); k++ {
			if work[k].omitted {
				end = k
				continue
			}
			if work[k].seg.Kind == SegmentLiteral && isHorizSpaceOnly(work[k].seg.Text) {
				continue
			}
			break
		}

		hasLeft := len(out) > 0
		hasRight := end+1 < len(work)

		switch {
		case !hasLeft && hasRight:
			// Omitted span at start of command: trim leading space from right literal.
			if work[end+1].seg.Kind == SegmentLiteral {
				work[end+1].seg.Text = trimLeftHorizSpace(work[end+1].seg.Text)
			}

		case hasLeft && !hasRight:
			// Omitted span at end of command: trim trailing space from left literal.
			out = trimTrailingLiteralSpace(out)

		case hasLeft && hasRight:
			leftHasSpace := out[len(out)-1].Kind == SegmentLiteral && endsWithHorizSpace(out[len(out)-1].Text)
			rightIsLit := work[end+1].seg.Kind == SegmentLiteral
			rightHasSpace := rightIsLit && startsWithHorizSpace(work[end+1].seg.Text)

			if leftHasSpace && rightHasSpace {
				work[end+1].seg.Text = trimLeftHorizSpace(work[end+1].seg.Text)
				// If trimming emptied the final literal at the end of the template,
				// also trim the now-trailing space on the left.
				if work[end+1].seg.Text == "" && end+1 == len(work)-1 {
					out = trimTrailingLiteralSpace(out)
				}
			}
		}

		i = end
	}

	return out
}

func appendMergedSegment(out []Segment, seg Segment) []Segment {
	if len(out) > 0 && seg.Kind == SegmentLiteral && out[len(out)-1].Kind == SegmentLiteral {
		out[len(out)-1].Text += seg.Text
		return out
	}
	return append(out, seg)
}

func trimTrailingLiteralSpace(out []Segment) []Segment {
	if len(out) == 0 || out[len(out)-1].Kind != SegmentLiteral {
		return out
	}
	trimmed := trimRightHorizSpace(out[len(out)-1].Text)
	if trimmed == "" {
		return out[:len(out)-1]
	}
	out[len(out)-1].Text = trimmed
	return out
}

func isHorizSpaceByte(b byte) bool {
	return b == ' ' || b == '\t'
}

func isHorizSpaceOnly(s string) bool {
	if s == "" {
		return false
	}
	for i := 0; i < len(s); i++ {
		if !isHorizSpaceByte(s[i]) {
			return false
		}
	}
	return true
}

func startsWithHorizSpace(s string) bool {
	return len(s) > 0 && isHorizSpaceByte(s[0])
}

func endsWithHorizSpace(s string) bool {
	return len(s) > 0 && isHorizSpaceByte(s[len(s)-1])
}

func trimLeftHorizSpace(s string) string {
	i := 0
	for i < len(s) && isHorizSpaceByte(s[i]) {
		i++
	}
	return s[i:]
}

func trimRightHorizSpace(s string) string {
	i := len(s)
	for i > 0 && isHorizSpaceByte(s[i-1]) {
		i--
	}
	return s[:i]
}
