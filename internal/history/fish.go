package history

import "strings"

const fishCmdPrefix = "- cmd: "

// ParseFish parses Fish's line-oriented YAML-like history file
// (~/.local/share/fish/fish_history) and returns commands in chronological
// order (oldest first, newest last) with Fish's escape sequences decoded.
func ParseFish(data []byte) []string {
	lines := splitLines(data)
	if len(lines) == 0 {
		return nil
	}

	var commands []string
	for _, line := range lines {
		if !strings.HasPrefix(line, fishCmdPrefix) {
			continue
		}
		cmd := unescapeFishHistory(line[len(fishCmdPrefix):])
		if strings.TrimSpace(cmd) == "" {
			continue
		}
		commands = append(commands, cmd)
	}
	return commands
}

// unescapeFishHistory decodes Fish's history value escaping in a single pass:
// "\\" -> "\" and "\n" -> newline. A single pass ensures "\\n" decodes to a
// literal "\n" rather than a backslash followed by a newline.
func unescapeFishHistory(raw string) string {
	if !strings.ContainsRune(raw, '\\') {
		return raw
	}

	var b strings.Builder
	b.Grow(len(raw))
	for i := 0; i < len(raw); i++ {
		if raw[i] == '\\' && i+1 < len(raw) {
			switch raw[i+1] {
			case '\\':
				b.WriteByte('\\')
				i++
				continue
			case 'n':
				b.WriteByte('\n')
				i++
				continue
			}
		}
		b.WriteByte(raw[i])
	}
	return b.String()
}
