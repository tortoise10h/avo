package store

import (
	"fmt"
	"path/filepath"
	"strings"
)

const (
	defaultCommandID = "command"
	maxSlugIDLen     = 64
	maxSubcmdWordLen = 24
)

// DeriveName produces a concise, readable default command name from a raw shell
// command (e.g. "docker run --name mysql ..." -> "docker-run",
// "AWS_PROFILE=prod aws s3 sync ..." -> "aws-s3", "curl -s https://..." -> "curl").
// Returns "" if raw contains no recognizable command token.
func DeriveName(raw string) string {
	words := scanCommandWords(raw)
	if len(words) == 0 {
		return ""
	}

	idx := 0
	inEnv := false
	for idx < len(words) {
		w := words[idx]
		if !w.quoted && isEnvVarAssignment(w.text) {
			idx++
			continue
		}
		if inEnv {
			if !w.quoted && strings.HasPrefix(w.text, "-") {
				if envFlagTakesArg(w.text) && idx+1 < len(words) {
					idx += 2
				} else {
					idx++
				}
				continue
			}
			inEnv = false
		}
		if !w.quoted && w.text == "env" {
			inEnv = true
			idx++
			continue
		}
		if !w.quoted && (w.text == "command" || w.text == "exec") {
			idx++
			continue
		}
		if !w.quoted && w.text == "sudo" && idx+1 < len(words) && !strings.HasPrefix(words[idx+1].text, "-") {
			idx++
			continue
		}
		break
	}

	if idx >= len(words) {
		return ""
	}

	bin := baseCommandToken(words[idx].text)
	binSlug := SlugifyID(bin)
	if binSlug == "" {
		return ""
	}

	if idx+1 < len(words) {
		next := words[idx+1]
		if !next.quoted && isSubcommandWord(next.text) {
			subSlug := SlugifyID(next.text)
			if subSlug != "" {
				return binSlug + "-" + subSlug
			}
		}
	}

	return binSlug
}

// SlugifyID converts an arbitrary human-readable name into a valid Command.ID
// (lowercase ASCII starting with alphanumeric, containing only letters, digits,
// '.', '_', or '-'). Returns "" when name has no ASCII alphanumeric characters.
func SlugifyID(name string) string {
	var b strings.Builder
	prevSep := false

	for i := 0; i < len(name); i++ {
		ch := name[i]
		if ch >= 'A' && ch <= 'Z' {
			ch += 'a' - 'A'
		}

		switch {
		case isASCIIAlphaNum(ch):
			if b.Len() == 0 {
				prevSep = false
			} else if prevSep {
				if last := b.String()[b.Len()-1]; last != '.' && last != '_' && last != '-' {
					b.WriteByte('-')
				}
				prevSep = false
			}
			b.WriteByte(ch)

		case ch == '.' || ch == '_' || ch == '-':
			if b.Len() == 0 {
				continue
			}
			if prevSep {
				continue
			}
			// Collapse consecutive separators into a single character.
			if last := b.String()[b.Len()-1]; last == '.' || last == '_' || last == '-' {
				continue
			}
			b.WriteByte(ch)

		default:
			if b.Len() > 0 {
				prevSep = true
			}
		}
	}

	slug := strings.TrimRight(b.String(), "-._")
	if len(slug) > maxSlugIDLen {
		slug = strings.TrimRight(slug[:maxSlugIDLen], "-._")
	}
	if !isValidID(slug) {
		return ""
	}
	return slug
}

// UniqueID returns a schema-valid Command.ID derived from base that does not
// collide with any command ID in existing. Collisions receive numeric suffixes
// ("-2", "-3", ...).
func UniqueID(base string, existing []Command) string {
	id := SlugifyID(base)
	if id == "" {
		id = defaultCommandID
	}

	used := make(map[string]struct{}, len(existing))
	for _, cmd := range existing {
		used[cmd.ID] = struct{}{}
	}

	if _, exists := used[id]; !exists {
		return id
	}

	for n := 2; ; n++ {
		candidate := fmt.Sprintf("%s-%d", id, n)
		if _, exists := used[candidate]; !exists {
			return candidate
		}
	}
}

type scannedWord struct {
	text   string
	quoted bool
}

func scanCommandWords(raw string) []scannedWord {
	var words []scannedWord
	var cur strings.Builder
	inWord := false
	wordQuoted := false
	var quote byte

	flush := func() {
		if inWord {
			words = append(words, scannedWord{text: cur.String(), quoted: wordQuoted})
			cur.Reset()
			inWord = false
			wordQuoted = false
		}
	}

	for i := 0; i < len(raw); i++ {
		b := raw[i]
		if quote != 0 {
			if quote == '"' && b == '\\' && i+1 < len(raw) {
				i++
				cur.WriteByte(raw[i])
				continue
			}
			if b == quote {
				quote = 0
				continue
			}
			cur.WriteByte(b)
			continue
		}

		switch b {
		case '\n', '\r', ';', '|', '&', '>', '<':
			flush()
			return words
		case ' ', '\t':
			flush()
		case '\'', '"':
			quote = b
			inWord = true
			wordQuoted = true
		case '\\':
			if i+1 < len(raw) {
				i++
				cur.WriteByte(raw[i])
				inWord = true
			}
		default:
			cur.WriteByte(b)
			inWord = true
		}
	}

	flush()
	return words
}

func baseCommandToken(tok string) string {
	// Normalize both POSIX and Windows path separators before taking the base name.
	if idx := strings.LastIndexAny(tok, `/\`); idx >= 0 {
		tok = tok[idx+1:]
	}
	base := filepath.Base(tok)
	if base == "." || base == string(filepath.Separator) {
		return ""
	}
	return strings.TrimSuffix(base, ".exe")
}

func isSubcommandWord(tok string) bool {
	if len(tok) == 0 || len(tok) > maxSubcmdWordLen {
		return false
	}
	for i := 0; i < len(tok); i++ {
		ch := tok[i]
		if i == 0 {
			if !isASCIIAlpha(ch) {
				return false
			}
			continue
		}
		if !isASCIIAlphaNum(ch) && ch != '-' && ch != '_' {
			return false
		}
	}
	return true
}

func envFlagTakesArg(flag string) bool {
	switch flag {
	case "-u", "-C", "-S", "--unset", "--chdir", "--split-string":
		return true
	default:
		return false
	}
}

func isEnvVarAssignment(tok string) bool {
	eq := strings.IndexByte(tok, '=')
	if eq <= 0 {
		return false
	}
	name := tok[:eq]
	for i := 0; i < len(name); i++ {
		ch := name[i]
		if i == 0 {
			if !isASCIIAlpha(ch) && ch != '_' {
				return false
			}
			continue
		}
		if !isASCIIAlphaNum(ch) && ch != '_' {
			return false
		}
	}
	return true
}
