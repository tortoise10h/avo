package template

import "strings"

// TokenKind classifies a lexical token produced by Parse.
type TokenKind int

const (
	// TokenLiteral is literal template text (with escaped \{key} sequences unescaped to {key}).
	TokenLiteral TokenKind = iota
	// TokenPlaceholder is an unescaped {key} placeholder referencing a parameter key.
	TokenPlaceholder
)

// String returns a human-readable name for TokenKind.
func (k TokenKind) String() string {
	switch k {
	case TokenLiteral:
		return "literal"
	case TokenPlaceholder:
		return "placeholder"
	default:
		return "unknown"
	}
}

// Token represents one parsed span from a raw command template string.
type Token struct {
	Kind  TokenKind
	Key   string // Param key for TokenPlaceholder; empty for TokenLiteral.
	Text  string // Unescaped text for TokenLiteral; raw "{key}" for TokenPlaceholder.
	Raw   string // Original slice tmpl[Start:End].
	Start int    // Inclusive byte offset in the source template.
	End   int    // Exclusive byte offset in the source template.
}

// Parse scans tmpl in a single pass and returns a slice of literal and
// placeholder tokens.
//
// Rules (aligned with internal/store template validation):
//   - {key} where key is a valid param identifier is parsed as TokenPlaceholder.
//   - \{key} escapes a literal {key}; the leading backslash is removed in Token.Text.
//   - {{...}} (such as Go templates in docker/kubectl --format) is literal text.
//   - Braces whose content is not a valid param key (e.g. awk '{print $1}',
//     regex 'a\{2,4\}', or JSON '{"a": 1}') remain literal text untouched.
//   - Adjacent literal pieces are coalesced into a single TokenLiteral.
func Parse(tmpl string) []Token {
	if tmpl == "" {
		return nil
	}

	var tokens []Token
	var litBuf strings.Builder
	litStart := -1

	flushLiteral := func(end int) {
		if litStart == -1 {
			return
		}
		tokens = append(tokens, Token{
			Kind:  TokenLiteral,
			Text:  litBuf.String(),
			Raw:   tmpl[litStart:end],
			Start: litStart,
			End:   end,
		})
		litBuf.Reset()
		litStart = -1
	}

	appendLiteral := func(start int, text string) {
		if litStart == -1 {
			litStart = start
		}
		litBuf.WriteString(text)
	}

	n := len(tmpl)
	for i := 0; i < n; i++ {
		// Escaped placeholder: \{key} -> literal {key}
		if tmpl[i] == '\\' && i+1 < n && tmpl[i+1] == '{' {
			if end := matchPlaceholderClose(tmpl, i+1); end != -1 {
				appendLiteral(i, tmpl[i+1:end+1])
				i = end
				continue
			}
		}

		if tmpl[i] == '{' {
			// Preserve double-brace expressions like {{.Names}} or {{name}} as literal text.
			isDouble := (i > 0 && tmpl[i-1] == '{') || (i+1 < n && tmpl[i+1] == '{')
			if !isDouble {
				if end := matchPlaceholderClose(tmpl, i); end != -1 {
					flushLiteral(i)
					raw := tmpl[i : end+1]
					tokens = append(tokens, Token{
						Kind:  TokenPlaceholder,
						Key:   tmpl[i+1 : end],
						Text:  raw,
						Raw:   raw,
						Start: i,
						End:   end + 1,
					})
					i = end
					continue
				}
			}
		}

		appendLiteral(i, tmpl[i:i+1])
	}

	flushLiteral(n)
	return tokens
}

// Placeholders returns all placeholder keys referenced in tmpl in order of
// appearance (including duplicates if a key appears more than once).
func Placeholders(tmpl string) []string {
	tokens := Parse(tmpl)
	var keys []string
	for _, tok := range tokens {
		if tok.Kind == TokenPlaceholder {
			keys = append(keys, tok.Key)
		}
	}
	return keys
}

// EscapeLiteral escapes any raw shell text so that Parse/Render reproduces raw
// verbatim with zero placeholder tokens (e.g. "${API_TOKEN}" -> "$\{API_TOKEN}",
// "\{foo}" -> "\\{foo}"). Double-brace expressions like "{{.Names}}" and
// non-identifier braces like '{"env":"staging"}' are left untouched.
func EscapeLiteral(raw string) string {
	if raw == "" {
		return ""
	}

	var b strings.Builder
	b.Grow(len(raw))

	n := len(raw)
	for i := 0; i < n; i++ {
		if raw[i] == '\\' && i+1 < n && raw[i+1] == '{' {
			if end := matchPlaceholderClose(raw, i+1); end != -1 {
				b.WriteString(`\\`)
				b.WriteString(raw[i+1 : end+1])
				i = end
				continue
			}
		}

		if raw[i] == '{' {
			isDouble := (i > 0 && raw[i-1] == '{') || (i+1 < n && raw[i+1] == '{')
			if !isDouble {
				if end := matchPlaceholderClose(raw, i); end != -1 {
					b.WriteByte('\\')
					b.WriteString(raw[i : end+1])
					i = end
					continue
				}
			}
		}

		b.WriteByte(raw[i])
	}

	return b.String()
}

// matchPlaceholderClose checks whether tmpl[openIdx:] begins with a valid {key}
// token and returns the byte index of the closing '}', or -1 if not.
func matchPlaceholderClose(tmpl string, openIdx int) int {
	n := len(tmpl)
	if openIdx >= n || tmpl[openIdx] != '{' {
		return -1
	}
	for j := openIdx + 1; j < n; j++ {
		if tmpl[j] == '}' {
			if isValidParamKey(tmpl[openIdx+1 : j]) {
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
