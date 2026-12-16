package ui

import (
	"strings"

	"github.com/tortoise10h/avo/internal/store"
	"github.com/tortoise10h/avo/internal/template"
)

// highlightTemplate tokenizes cmd.Template in a single pass via template.Parse
// and applies Avocado palette styles once (never regex-matching over ANSI output).
func highlightTemplate(cmd store.Command, s Styles) string {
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
			writeHighlightedLiteral(&b, tok.Text, s, &seenBinary, &atWordStart)
			continue
		}

		// Placeholder token.
		seenBinary = true
		p, ok := paramsByKey[tok.Key]
		if !ok {
			b.WriteString(s.Cream.Render(tok.Raw))
			atWordStart = false
			continue
		}

		switch {
		case p.Type == store.ParamTypeBoolean:
			b.WriteString(s.Green.Render("[" + p.Flag + "]"))
		case p.Optional:
			b.WriteString(s.Green.Render("[" + formatPlaceholderPreview(p) + "]"))
		default:
			writeRequiredPlaceholder(&b, p, s, &seenBinary, &atWordStart)
		}
		atWordStart = false
	}

	return b.String()
}

// writeHighlightedLiteral scans raw literal text in one pass, preserving spaces
// verbatim and styling each non-whitespace word once.
func writeHighlightedLiteral(b *strings.Builder, text string, s Styles, seenBinary, atWordStart *bool) {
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
			b.WriteString(s.Muted.Render(word))
		default:
			b.WriteString(s.Text.Render(word))
		}
		*atWordStart = false
	}
}

// writeRequiredPlaceholder renders a required value parameter's template preview,
// preserving any Flag or Format prefix/suffix with single-pass styling.
func writeRequiredPlaceholder(b *strings.Builder, p store.Param, s Styles, seenBinary, atWordStart *bool) {
	placeholder := "{" + p.Key + "}"

	if p.Format != "" {
		parts := strings.Split(p.Format, "{value}")
		for i, part := range parts {
			if part != "" {
				writeHighlightedLiteral(b, part, s, seenBinary, atWordStart)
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
