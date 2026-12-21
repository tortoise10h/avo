package ui

import (
	"strings"

	"charm.land/lipgloss/v2"

	"github.com/tortoise10h/avo/internal/store"
	"github.com/tortoise10h/avo/internal/template"
)

// highlightTemplate tokenizes cmd.Template in a single pass via template.Parse
// and applies Avocado palette styles once (never regex-matching over ANSI output).
func highlightTemplate(cmd store.Command, s Styles) string {
	return highlightTemplateFocused(cmd, "", s)
}

// highlightTemplateFocused tokenizes cmd.Template in a single pass via
// template.Parse and emphasizes placeholders matching focusedKey with TokActive.
func highlightTemplateFocused(cmd store.Command, focusedKey string, s Styles) string {
	paramsByKey := make(map[string]store.Param, len(cmd.Params))
	for _, p := range cmd.Params {
		paramsByKey[p.Key] = p
	}

	tokens := template.Parse(cmd.Template)
	var b strings.Builder
	seenBinary := false
	atWordStart := true

	for _, tok := range tokens {
		if tok.Kind == template.TokenLiteral {
			writeHighlightedLiteral(&b, tok.Text, s, s.Text, s.Muted, &seenBinary, &atWordStart)
			continue
		}

		// Placeholder token.
		seenBinary = true
		focused := focusedKey != "" && tok.Key == focusedKey
		p, ok := paramsByKey[tok.Key]
		if !ok {
			writeHighlightedValue(&b, tok.Raw, focused, s.Cream, s)
			atWordStart = false
			continue
		}

		switch {
		case p.Type == store.ParamTypeBoolean:
			flagText := p.Flag
			if flagText == "" {
				flagText = "{" + p.Key + "}"
			}
			writeHighlightedValue(&b, "["+flagText+"]", focused, s.Green, s)
		case p.Optional:
			writeHighlightedValue(&b, "["+formatPlaceholderPreview(p)+"]", focused, s.Green, s)
		default:
			writeRequiredPlaceholder(&b, p, focused, s, &seenBinary, &atWordStart)
		}
		atWordStart = false
	}

	return b.String()
}

// focusedSuffixKey is an internal sentinel passed to highlightRendered to
// emphasize SegmentSuffix without colliding with user parameter keys.
const focusedSuffixKey = "\x00suffix"

// highlightRendered styles a rendered template.Result in a single pass using
// structured Segments (never running regexes over ANSI output). The currently
// focused parameter's value or flag is emphasized with TokActive.
func highlightRendered(cmd store.Command, res template.Result, input template.Input, focusedKey string, s Styles) string {
	paramsByKey := make(map[string]store.Param, len(cmd.Params))
	for _, p := range cmd.Params {
		paramsByKey[p.Key] = p
	}

	var b strings.Builder
	seenBinary := false
	atWordStart := true

	for _, seg := range res.Segments {
		switch seg.Kind {
		case template.SegmentLiteral:
			writeHighlightedLiteral(&b, seg.Text, s, s.Muted, s.Muted, &seenBinary, &atWordStart)

		case template.SegmentFlag:
			seenBinary = true
			if focusedKey != "" && seg.ParamKey == focusedKey {
				b.WriteString(s.TokActive.Render(seg.Text))
			} else {
				b.WriteString(s.Green.Render(seg.Text))
			}
			atWordStart = false

		case template.SegmentValue:
			seenBinary = true
			focused := focusedKey != "" && seg.ParamKey == focusedKey
			p, ok := paramsByKey[seg.ParamKey]
			if ok {
				rawVal := resolveInputValue(p, input)
				writeHighlightedParamSegment(&b, p, seg.Text, rawVal, focused, s.Green, s, &seenBinary, &atWordStart)
			} else {
				writeHighlightedValue(&b, seg.Text, focused, s.Green, s)
				atWordStart = false
			}

		case template.SegmentPlaceholder:
			seenBinary = true
			focused := focusedKey != "" && seg.ParamKey == focusedKey
			p, ok := paramsByKey[seg.ParamKey]
			if ok {
				ph := "{" + p.Key + "}"
				writeHighlightedParamSegment(&b, p, seg.Text, ph, focused, s.Cream, s, &seenBinary, &atWordStart)
			} else {
				writeHighlightedValue(&b, seg.Text, focused, s.Cream, s)
				atWordStart = false
			}

		case template.SegmentSuffix:
			seenBinary = true
			writeHighlightedValue(&b, seg.Text, focusedKey == focusedSuffixKey, s.Cream, s)
			atWordStart = false
		}
	}

	return b.String()
}

// highlightRawCommand styles a raw shell command string in a single pass
// (bright binary, muted flags, body text arguments) without regexes over ANSI output.
func highlightRawCommand(command string, s Styles) string {
	var b strings.Builder
	seenBinary := false
	atWordStart := true
	writeHighlightedLiteral(&b, command, s, s.Text, s.Muted, &seenBinary, &atWordStart)
	return b.String()
}

func writeHighlightedParamSegment(
	b *strings.Builder,
	p store.Param,
	segText string,
	innerVal string,
	focused bool,
	valueStyle lipgloss.Style,
	s Styles,
	seenBinary, atWordStart *bool,
) {
	if p.Format != "" && strings.ReplaceAll(p.Format, "{value}", innerVal) == segText {
		parts := strings.Split(p.Format, "{value}")
		for i, part := range parts {
			if part != "" {
				writeHighlightedLiteral(b, part, s, s.Muted, s.Muted, seenBinary, atWordStart)
			}
			if i < len(parts)-1 {
				writeHighlightedValue(b, innerVal, focused, valueStyle, s)
				*atWordStart = false
			}
		}
		return
	}

	if p.Flag != "" {
		sep := " "
		if strings.HasSuffix(p.Flag, "=") || strings.HasSuffix(p.Flag, ":") {
			sep = ""
		}
		prefix := p.Flag + sep
		if strings.HasPrefix(segText, prefix) {
			b.WriteString(s.Muted.Render(p.Flag))
			b.WriteString(sep)
			writeHighlightedValue(b, segText[len(prefix):], focused, valueStyle, s)
			*atWordStart = false
			return
		}
	}

	writeHighlightedValue(b, segText, focused, valueStyle, s)
	*atWordStart = false
}

func writeHighlightedValue(b *strings.Builder, text string, focused bool, normalStyle lipgloss.Style, s Styles) {
	if focused {
		b.WriteString(s.TokActive.Render(text))
		return
	}
	b.WriteString(normalStyle.Render(text))
}

func resolveInputValue(p store.Param, input template.Input) string {
	if input.Values != nil {
		if v, ok := input.Values[p.Key]; ok {
			return v
		}
	}
	return p.Default.String()
}

// writeHighlightedLiteral scans raw literal text in one pass, preserving spaces
// verbatim and styling each non-whitespace word once.
func writeHighlightedLiteral(b *strings.Builder, text string, s Styles, wordStyle, flagStyle lipgloss.Style, seenBinary, atWordStart *bool) {
	n := len(text)
	i := 0
	for i < n {
		if isTemplateSpace(text[i]) {
			start := i
			for i < n && isTemplateSpace(text[i]) {
				i++
			}
			b.WriteString(text[start:i])
			*atWordStart = true
			continue
		}

		start := i
		for i < n && !isTemplateSpace(text[i]) {
			i++
		}
		word := text[start:i]

		switch {
		case !*seenBinary:
			b.WriteString(s.Bright.Render(word))
			*seenBinary = true
		case *atWordStart && strings.HasPrefix(word, "-"):
			b.WriteString(flagStyle.Render(word))
		default:
			b.WriteString(wordStyle.Render(word))
		}
		*atWordStart = false
	}
}

// writeRequiredPlaceholder renders a required value parameter's template preview,
// preserving any Flag or Format prefix/suffix with single-pass styling. When
// focused in the template editor, the full owned span (flag/format + placeholder)
// is highlighted together so its binding to the parameter is visually clear.
func writeRequiredPlaceholder(b *strings.Builder, p store.Param, focused bool, s Styles, seenBinary, atWordStart *bool) {
	if focused {
		b.WriteString(s.TokActive.Render(formatPlaceholderPreview(p)))
		*atWordStart = false
		return
	}

	placeholder := "{" + p.Key + "}"

	if p.Format != "" {
		parts := strings.Split(p.Format, "{value}")
		for i, part := range parts {
			if part != "" {
				writeHighlightedLiteral(b, part, s, s.Text, s.Muted, seenBinary, atWordStart)
			}
			if i < len(parts)-1 {
				b.WriteString(s.Cream.Render(placeholder))
				*atWordStart = false
			}
		}
		return
	}

	if p.Flag != "" {
		b.WriteString(s.Muted.Render(p.Flag))
		if !strings.HasSuffix(p.Flag, "=") && !strings.HasSuffix(p.Flag, ":") {
			b.WriteByte(' ')
		}
		b.WriteString(s.Cream.Render(placeholder))
		return
	}

	b.WriteString(s.Cream.Render(placeholder))
}

func formatPlaceholderPreview(p store.Param) string {
	placeholder := "{" + p.Key + "}"
	if p.Format != "" {
		return strings.ReplaceAll(p.Format, "{value}", placeholder)
	}
	if p.Flag != "" {
		if strings.HasSuffix(p.Flag, "=") || strings.HasSuffix(p.Flag, ":") {
			return p.Flag + placeholder
		}
		return p.Flag + " " + placeholder
	}
	return placeholder
}

func isTemplateSpace(b byte) bool {
	return b == ' ' || b == '\t' || b == '\n' || b == '\r'
}
