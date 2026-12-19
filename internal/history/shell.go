package history

import (
	"bytes"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"strings"

	"github.com/tortoise10h/avo/internal/config"
)

var (
	// ErrUnsupportedShell is returned when the resolved shell is not Fish, Zsh, or Bash.
	ErrUnsupportedShell = errors.New("unsupported shell for history reading")

	// ErrHistoryNotFound is returned when the resolved shell history file does not exist.
	ErrHistoryNotFound = errors.New("shell history file not found")

	// ErrNoCommand is returned when a shell history file contains no usable commands.
	ErrNoCommand = errors.New("no command found in shell history")
)

// Options configures how shell history is located and read.
type Options struct {
	// Shell is the shell name or executable path ("fish", "zsh", "bash").
	// When empty, auto-detected from $SHELL.
	Shell string

	// HistoryFile overrides the shell's default history file path when non-empty.
	HistoryFile string

	// IncludeSelf, when false (the default), skips trailing self-invocations
	// of avo (e.g. "avo save", "./avo save --last") so "avo save" captures the
	// command executed immediately before it.
	IncludeSelf bool
}

// ReadResult contains all commands parsed from a shell history file in
// chronological order (oldest first, newest last).
type ReadResult struct {
	Shell    string
	Path     string
	Commands []string
}

// ShellCommand represents a single command retrieved from shell history.
type ShellCommand struct {
	Command string
	Shell   string
	Path    string
}

// ResolveShell determines which supported shell ("fish", "zsh", or "bash") to
// read history from, preferring configured over $SHELL.
func ResolveShell(configured string) (string, error) {
	if raw := strings.TrimSpace(configured); raw != "" {
		name := config.NormalizeShellName(raw)
		if isHistoryShell(name) {
			return name, nil
		}
		return "", fmt.Errorf("%w %q (supported: fish, zsh, bash)", ErrUnsupportedShell, raw)
	}

	if envShell := strings.TrimSpace(os.Getenv("SHELL")); envShell != "" {
		name := config.NormalizeShellName(envShell)
		if isHistoryShell(name) {
			return name, nil
		}
		return "", fmt.Errorf("%w %q from $SHELL (supported: fish, zsh, bash)", ErrUnsupportedShell, envShell)
	}

	return "", fmt.Errorf("%w: could not detect shell from config or $SHELL (supported: fish, zsh, bash)", ErrUnsupportedShell)
}

// ResolveHistoryFile resolves the history file path for shell ("fish", "zsh", or "bash").
// When explicitPath is non-empty, it is returned directly after tilde expansion.
func ResolveHistoryFile(shell string, explicitPath string) (string, error) {
	name := config.NormalizeShellName(shell)
	if !isHistoryShell(name) {
		return "", fmt.Errorf("%w %q (supported: fish, zsh, bash)", ErrUnsupportedShell, shell)
	}

	if custom := strings.TrimSpace(explicitPath); custom != "" {
		expanded, err := expandTilde(custom)
		if err != nil {
			return "", fmt.Errorf("resolve history path %q: %w", custom, err)
		}
		return filepath.Clean(expanded), nil
	}

	switch name {
	case "fish":
		return resolveFishHistoryPath()
	case "zsh":
		return resolveZshHistoryPath()
	case "bash":
		return resolveBashHistoryPath()
	default:
		return "", fmt.Errorf("%w %q (supported: fish, zsh, bash)", ErrUnsupportedShell, shell)
	}
}

// ReadShellHistory reads and parses all commands from the resolved shell history
// file in chronological order (oldest first, newest last).
func ReadShellHistory(opts Options) (ReadResult, error) {
	shell, err := ResolveShell(opts.Shell)
	if err != nil {
		return ReadResult{}, err
	}

	path, err := ResolveHistoryFile(shell, opts.HistoryFile)
	if err != nil {
		return ReadResult{}, err
	}

	data, err := os.ReadFile(path)
	if err != nil {
		if errors.Is(err, os.ErrNotExist) {
			return ReadResult{}, fmt.Errorf("%w: %s (%s)", ErrHistoryNotFound, path, shell)
		}
		return ReadResult{}, fmt.Errorf("read %s history %q: %w", shell, path, err)
	}

	var cmds []string
	switch shell {
	case "fish":
		cmds = ParseFish(data)
	case "zsh":
		cmds = ParseZsh(data)
	case "bash":
		cmds = ParseBash(data)
	default:
		return ReadResult{}, fmt.Errorf("%w %q (supported: fish, zsh, bash)", ErrUnsupportedShell, shell)
	}

	return ReadResult{
		Shell:    shell,
		Path:     path,
		Commands: cmds,
	}, nil
}

// LastShellCommand fetches the most recently executed command from Fish, Zsh,
// or Bash history. Unless opts.IncludeSelf is true, trailing avo invocations
// (such as "avo save") are skipped.
func LastShellCommand(opts Options) (ShellCommand, error) {
	res, err := ReadShellHistory(opts)
	if err != nil {
		return ShellCommand{}, err
	}

	for i := len(res.Commands) - 1; i >= 0; i-- {
		cmd := res.Commands[i]
		if strings.TrimSpace(cmd) == "" {
			continue
		}
		if !opts.IncludeSelf && isSelfInvocation(cmd) {
			continue
		}
		return ShellCommand{
			Command: cmd,
			Shell:   res.Shell,
			Path:    res.Path,
		}, nil
	}

	return ShellCommand{}, fmt.Errorf("%w in %s (%s)", ErrNoCommand, res.Path, res.Shell)
}

func isHistoryShell(name string) bool {
	switch name {
	case "fish", "zsh", "bash":
		return true
	default:
		return false
	}
}

func resolveFishHistoryPath() (string, error) {
	session := strings.TrimSpace(os.Getenv("fish_history"))
	if session == "none" {
		return "", fmt.Errorf("%w: fish history is disabled (fish_history=none)", ErrHistoryNotFound)
	}

	filename := "fish_history"
	if session != "" && session != "default" {
		filename = session + "_history"
	}

	if xdg := strings.TrimSpace(os.Getenv("XDG_DATA_HOME")); xdg != "" {
		expanded, err := expandTilde(xdg)
		if err != nil {
			return "", fmt.Errorf("resolve XDG_DATA_HOME: %w", err)
		}
		return filepath.Join(filepath.Clean(expanded), "fish", filename), nil
	}

	home, err := userHomeDir()
	if err != nil {
		return "", err
	}

	primary := filepath.Join(home, ".local", "share", "fish", filename)
	if fileExists(primary) {
		return primary, nil
	}

	// Legacy Fish (<2.3) stored history under ~/.config/fish/.
	legacy := filepath.Join(home, ".config", "fish", filename)
	if fileExists(legacy) {
		return legacy, nil
	}

	return primary, nil
}

func resolveZshHistoryPath() (string, error) {
	if histFile := strings.TrimSpace(os.Getenv("HISTFILE")); histFile != "" && envHistFileMatchesShell("zsh") {
		expanded, err := expandTilde(histFile)
		if err != nil {
			return "", fmt.Errorf("resolve HISTFILE: %w", err)
		}
		return filepath.Clean(expanded), nil
	}

	if zdotdir := strings.TrimSpace(os.Getenv("ZDOTDIR")); zdotdir != "" {
		expanded, err := expandTilde(zdotdir)
		if err != nil {
			return "", fmt.Errorf("resolve ZDOTDIR: %w", err)
		}
		dir := filepath.Clean(expanded)
		primary := filepath.Join(dir, ".zsh_history")
		if fileExists(primary) {
			return primary, nil
		}
		alt := filepath.Join(dir, ".zhistory")
		if fileExists(alt) {
			return alt, nil
		}
		return primary, nil
	}

	home, err := userHomeDir()
	if err != nil {
		return "", err
	}

	primary := filepath.Join(home, ".zsh_history")
	if fileExists(primary) {
		return primary, nil
	}
	alt := filepath.Join(home, ".zhistory")
	if fileExists(alt) {
		return alt, nil
	}
	return primary, nil
}

func resolveBashHistoryPath() (string, error) {
	if histFile := strings.TrimSpace(os.Getenv("HISTFILE")); histFile != "" && envHistFileMatchesShell("bash") {
		expanded, err := expandTilde(histFile)
		if err != nil {
			return "", fmt.Errorf("resolve HISTFILE: %w", err)
		}
		return filepath.Clean(expanded), nil
	}

	home, err := userHomeDir()
	if err != nil {
		return "", err
	}
	return filepath.Join(home, ".bash_history"), nil
}

// envHistFileMatchesShell avoids reading e.g. Zsh's $HISTFILE when the caller
// explicitly asked for Bash history from inside a Zsh session.
func envHistFileMatchesShell(targetShell string) bool {
	envShell := config.NormalizeShellName(os.Getenv("SHELL"))
	return envShell == "" || envShell == targetShell
}

func userHomeDir() (string, error) {
	home, err := os.UserHomeDir()
	if err != nil {
		return "", fmt.Errorf("resolve user home directory: %w", err)
	}
	if strings.TrimSpace(home) == "" {
		return "", errors.New("resolve user home directory: empty home path")
	}
	return home, nil
}

func expandTilde(path string) (string, error) {
	if path == "~" {
		return userHomeDir()
	}
	if strings.HasPrefix(path, "~/") || strings.HasPrefix(path, `~\`) {
		home, err := userHomeDir()
		if err != nil {
			return "", err
		}
		return filepath.Join(home, path[2:]), nil
	}
	return path, nil
}

func fileExists(path string) bool {
	info, err := os.Stat(path)
	return err == nil && !info.IsDir()
}

// splitLines splits data on '\n', stripping a trailing '\r' from each line and
// omitting a trailing empty element when data ends with '\n'.
func splitLines(data []byte) []string {
	if len(data) == 0 {
		return nil
	}
	if data[len(data)-1] == '\n' {
		data = data[:len(data)-1]
	}
	raw := bytes.Split(data, []byte{'\n'})
	lines := make([]string, len(raw))
	for i, line := range raw {
		if len(line) > 0 && line[len(line)-1] == '\r' {
			line = line[:len(line)-1]
		}
		lines[i] = string(line)
	}
	return lines
}

// isSelfInvocation reports whether cmd invokes avo directly (allowing leading
// KEY=VAL environment assignments and simple command/exec/env wrappers).
func isSelfInvocation(cmd string) bool {
	tokens := scanLeadingShellTokens(cmd)
	inEnv := false
	for _, tok := range tokens {
		if isEnvAssignment(tok) {
			continue
		}
		if inEnv {
			if strings.HasPrefix(tok, "-") {
				continue
			}
			inEnv = false
		}
		if tok == "env" {
			inEnv = true
			continue
		}
		if tok == "command" || tok == "exec" {
			continue
		}
		return config.NormalizeShellName(tok) == "avo"
	}
	return false
}

// scanLeadingShellTokens splits the first line of cmd into unquoted shell words
// sufficient to inspect leading env assignments, wrappers, and the command name.
func scanLeadingShellTokens(cmd string) []string {
	var tokens []string
	var cur strings.Builder
	inToken := false
	var quote byte

	for i := 0; i < len(cmd); i++ {
		b := cmd[i]
		if quote != 0 {
			if quote == '"' && b == '\\' && i+1 < len(cmd) {
				i++
				cur.WriteByte(cmd[i])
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
		case '\n', '\r', ';', '|', '&':
			if inToken {
				tokens = append(tokens, cur.String())
			}
			return tokens
		case ' ', '\t':
			if inToken {
				tokens = append(tokens, cur.String())
				cur.Reset()
				inToken = false
			}
		case '\'', '"':
			quote = b
			inToken = true
		case '\\':
			if i+1 < len(cmd) {
				i++
				cur.WriteByte(cmd[i])
				inToken = true
			}
		default:
			cur.WriteByte(b)
			inToken = true
		}
	}

	if inToken {
		tokens = append(tokens, cur.String())
	}
	return tokens
}

func isEnvAssignment(tok string) bool {
	eq := strings.IndexByte(tok, '=')
	if eq <= 0 {
		return false
	}
	name := tok[:eq]
	for i := 0; i < len(name); i++ {
		c := name[i]
		isLetter := (c >= 'a' && c <= 'z') || (c >= 'A' && c <= 'Z') || c == '_'
		isDigit := c >= '0' && c <= '9'
		if i == 0 && !isLetter {
			return false
		}
		if !isLetter && !isDigit {
			return false
		}
	}
	return true
}
