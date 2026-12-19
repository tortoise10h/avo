package history

import "strings"

// ParseBash parses Bash history files (~/.bash_history), supporting:
//   - Plain one-command-per-line entries
//   - Timestamped entries written when HISTTIMEFORMAT is set ("#<unix_ts>"
//     followed by one or more lines belonging to that command)
//   - Mixed files where older plain entries precede timestamped entries
//   - Multiline commands ending with a backslash line continuation in plain mode
func ParseBash(data []byte) []string {
	lines := splitLines(data)
	if len(lines) == 0 {
		return nil
	}

	var commands []string
	var pending []string
	inTimestamped := false

	flushTimestamped := func() {
		if len(pending) == 0 {
			return
		}
		cmd := strings.Join(pending, "\n")
		pending = nil
		if strings.TrimSpace(cmd) != "" {
			commands = append(commands, cmd)
		}
	}

	for i := 0; i < len(lines); i++ {
		line := lines[i]

		if isBashTimestamp(line) {
			flushTimestamped()
			inTimestamped = true
			continue
		}

		if inTimestamped {
			pending = append(pending, line)
			continue
		}

		// Plain Bash history: join explicit trailing "\" line continuations
		// (an odd number of trailing backslashes) verbatim.
		if hasOddTrailingBackslashes(line) && i+1 < len(lines) {
			var b strings.Builder
			b.WriteString(line)
			for i+1 < len(lines) {
				next := lines[i+1]
				if isBashTimestamp(next) {
					break
				}
				i++
				b.WriteByte('\n')
				b.WriteString(next)
				if !hasOddTrailingBackslashes(next) {
					break
				}
			}
			line = b.String()
		}

		if strings.TrimSpace(line) == "" {
			continue
		}
		commands = append(commands, line)
	}

	flushTimestamped()
	return commands
}

// isBashTimestamp reports whether line is a Bash HISTTIMEFORMAT timestamp
// header ("#<unix_seconds>", e.g. "#1700000000"). Requiring at least 9 digits
// covers Unix timestamps from 1973 onward without misclassifying short comments
// like "#1" or "#42".
func isBashTimestamp(line string) bool {
	if len(line) < 10 || line[0] != '#' {
		return false
	}
	return isAllDigits(line[1:])
}

func hasOddTrailingBackslashes(s string) bool {
	count := 0
	for i := len(s) - 1; i >= 0 && s[i] == '\\'; i-- {
		count++
	}
	return count%2 == 1
}
