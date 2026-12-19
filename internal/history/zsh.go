package history

import "strings"

// ParseZsh parses Zsh history files (~/.zsh_history), supporting:
//   - Zsh metafication (0x83 escape bytes used for UTF-8 and control bytes)
//   - Extended history headers (": <timestamp>:<elapsed>;<command>")
//   - Plain (non-extended) entries, including mixed files
//   - Multiline entries joined by trailing backslash continuations
func ParseZsh(data []byte) []string {
	if len(data) == 0 {
		return nil
	}

	lines := splitLines(unmetafyZsh(data))
	if len(lines) == 0 {
		return nil
	}

	var commands []string
	for i := 0; i < len(lines); i++ {
		line := stripZshExtendedPrefix(lines[i])

		// In Zsh's savehistfile(), embedded newlines are encoded as "\" + "\n"
		// (and commands legitimately ending in "\" get a trailing space added).
		// Therefore a trailing "\" immediately before "\n" unambiguously marks
		// a multiline continuation.
		if strings.HasSuffix(line, `\`) && i+1 < len(lines) {
			var b strings.Builder
			b.WriteString(line[:len(line)-1])
			for i+1 < len(lines) {
				i++
				next := lines[i]
				b.WriteByte('\n')
				if strings.HasSuffix(next, `\`) && i+1 < len(lines) {
					b.WriteString(next[:len(next)-1])
					continue
				}
				b.WriteString(next)
				break
			}
			line = b.String()
		}

		if strings.TrimSpace(line) == "" {
			continue
		}
		commands = append(commands, line)
	}

	return commands
}

// unmetafyZsh reverses Zsh's internal history metafication: any 0x83 byte
// escapes the next byte by XORing it with 0x20.
func unmetafyZsh(data []byte) []byte {
	hasMeta := false
	for _, b := range data {
		if b == 0x83 {
			hasMeta = true
			break
		}
	}
	if !hasMeta {
		return data
	}

	out := make([]byte, 0, len(data))
	for i := 0; i < len(data); i++ {
		if data[i] == 0x83 && i+1 < len(data) {
			i++
			out = append(out, data[i]^0x20)
			continue
		}
		out = append(out, data[i])
	}
	return out
}

// stripZshExtendedPrefix removes Zsh's ": <start_ts>:<elapsed>;" prefix if
// present, returning the command body unchanged otherwise.
func stripZshExtendedPrefix(line string) string {
	if !strings.HasPrefix(line, ": ") {
		return line
	}

	rest := line[2:]
	colon := strings.IndexByte(rest, ':')
	if colon <= 0 || !isAllDigits(rest[:colon]) {
		return line
	}

	afterColon := rest[colon+1:]
	semi := strings.IndexByte(afterColon, ';')
	if semi <= 0 || !isAllDigits(afterColon[:semi]) {
		return line
	}

	return afterColon[semi+1:]
}

func isAllDigits(s string) bool {
	if len(s) == 0 {
		return false
	}
	for i := 0; i < len(s); i++ {
		if s[i] < '0' || s[i] > '9' {
			return false
		}
	}
	return true
}
