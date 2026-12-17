package runner

import (
	"context"
	"errors"
	"fmt"
	"io"
	"os"
	"os/exec"
	"os/signal"
	"strings"

	"github.com/tortoise10h/avo/internal/config"
)

// ErrEmptyCommand is returned when Run is called with a blank command string.
var ErrEmptyCommand = errors.New("empty command")

// ExitError reports that a subprocess command exited with a non-zero status code.
type ExitError struct {
	Code int
	Err  error
}

func (e *ExitError) Error() string {
	if e.Err != nil {
		return e.Err.Error()
	}
	return fmt.Sprintf("exit status %d", e.Code)
}

func (e *ExitError) Unwrap() error {
	return e.Err
}

// Options configures how a rendered command is executed through the user's shell.
type Options struct {
	// Shell is the shell name or executable path (supported: fish, zsh, bash, sh).
	// When empty, ResolveShell uses $SHELL (if supported) and falls back to /bin/sh.
	Shell string

	// Interactive adds "-i" for fish/zsh/bash so user aliases and shell functions
	// are loaded. Set to false to opt out if interactive shell startup is slow.
	Interactive bool

	// Dir optionally sets the working directory of the executed command.
	Dir string

	// Stdin, Stdout, Stderr optionally override the command's I/O streams.
	// When all three are nil on Unix, Run replaces the current process via
	// syscall.Exec so the shell inherits the real TTY directly with zero
	// lingering parent process. When any stream is set (or on non-Unix), Run
	// spawns a child process with direct stream wiring.
	Stdin  io.Reader
	Stdout io.Writer
	Stderr io.Writer
}

// ResolveShell resolves the shell executable path using the precedence:
//  1. configured shell (if non-empty; must be fish, zsh, bash, or sh)
//  2. $SHELL environment variable (if set to a supported shell and resolvable)
//  3. /bin/sh (or sh on PATH)
func ResolveShell(configured string) (string, error) {
	if sh := strings.TrimSpace(configured); sh != "" {
		if !config.IsSupportedShell(sh) {
			return "", fmt.Errorf("unsupported shell %q (supported: fish, zsh, bash, sh)", sh)
		}
		path, err := exec.LookPath(sh)
		if err != nil {
			return "", fmt.Errorf("resolve shell %q: %w", sh, err)
		}
		return path, nil
	}

	if envShell := strings.TrimSpace(os.Getenv("SHELL")); envShell != "" && config.IsSupportedShell(envShell) {
		if path, err := exec.LookPath(envShell); err == nil {
			return path, nil
		}
	}

	for _, fallback := range []string{"/bin/sh", "sh"} {
		if path, err := exec.LookPath(fallback); err == nil {
			return path, nil
		}
	}

	return "", errors.New("no supported shell found (tried $SHELL and /bin/sh)")
}

// BuildArgs constructs the shell invocation arguments for executing command.
// Interactive mode ("-i") is applied for fish, zsh, and bash when interactive is true;
// fallback POSIX sh always runs with "-c" to avoid non-TTY prompt/job-control quirks.
func BuildArgs(shellPath string, interactive bool, command string) []string {
	if interactive {
		switch config.NormalizeShellName(shellPath) {
		case "fish", "zsh", "bash":
			return []string{"-i", "-c", command}
		}
	}
	return []string{"-c", command}
}

// Run executes command through the resolved shell. Callers MUST ensure any
// Bubble Tea program has completely exited and restored cooked terminal mode
// before calling Run.
//
// On Unix, when Stdin, Stdout, and Stderr are all nil, Run replaces the current
// process image in-place using syscall.Exec (leaving zero lingering parent
// process and giving ssh/docker/psql native TTY & signal ownership). Otherwise
// (custom I/O streams or non-Unix platforms), Run spawns a child subprocess.
func Run(ctx context.Context, command string, opts Options) error {
	if strings.TrimSpace(command) == "" {
		return ErrEmptyCommand
	}

	if ctx == nil {
		ctx = context.Background()
	}
	if err := ctx.Err(); err != nil {
		return err
	}

	shellPath, err := ResolveShell(opts.Shell)
	if err != nil {
		return err
	}

	args := BuildArgs(shellPath, opts.Interactive, command)

	// Production Unix TTY path: replace avo in-place via syscall.Exec (zero
	// lingering parent process). Fall back to runSubprocess on Windows (!unix)
	// or when callers inject custom I/O streams (e.g. buffers in unit tests).
	if supportsProcessReplace && opts.Stdin == nil && opts.Stdout == nil && opts.Stderr == nil {
		return replaceProcess(shellPath, args, opts.Dir)
	}

	return runSubprocess(ctx, shellPath, args, opts)
}

func runSubprocess(ctx context.Context, shellPath string, args []string, opts Options) error {
	cmd := exec.CommandContext(ctx, shellPath, args...)
	if opts.Dir != "" {
		cmd.Dir = opts.Dir
	}

	if opts.Stdin != nil {
		cmd.Stdin = opts.Stdin
	} else {
		cmd.Stdin = os.Stdin
	}
	if opts.Stdout != nil {
		cmd.Stdout = opts.Stdout
	} else {
		cmd.Stdout = os.Stdout
	}
	if opts.Stderr != nil {
		cmd.Stderr = opts.Stderr
	} else {
		cmd.Stderr = os.Stderr
	}

	// Keep the parent alive while the foreground child handles Ctrl+C directly.
	sigCh := make(chan os.Signal, 1)
	signal.Notify(sigCh, os.Interrupt)
	defer signal.Stop(sigCh)

	if err := cmd.Run(); err != nil {
		var execErr *exec.ExitError
		if errors.As(err, &execErr) {
			return &ExitError{
				Code: exitCodeFromExecError(execErr),
				Err:  execErr,
			}
		}
		return fmt.Errorf("execute command via %s: %w", shellPath, err)
	}

	return nil
}
