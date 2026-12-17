//go:build unix

package runner

import (
	"fmt"
	"os"
	"os/exec"
	"syscall"
)

const supportsProcessReplace = true

// replaceProcess replaces the current avo process image with shellPath via
// syscall.Exec so the executed command owns the TTY and signals directly with
// zero lingering parent process. Only returns on error.
func replaceProcess(shellPath string, args []string, dir string) error {
	if dir != "" {
		if err := os.Chdir(dir); err != nil {
			return fmt.Errorf("change directory to %q: %w", dir, err)
		}
	}

	argv := make([]string, 0, len(args)+1)
	argv = append(argv, shellPath)
	argv = append(argv, args...)

	if err := syscall.Exec(shellPath, argv, os.Environ()); err != nil {
		return fmt.Errorf("exec %s: %w", shellPath, err)
	}
	return nil
}

func exitCodeFromExecError(err *exec.ExitError) int {
	if code := err.ExitCode(); code >= 0 {
		return code
	}
	if ws, ok := err.Sys().(syscall.WaitStatus); ok && ws.Signaled() {
		return 128 + int(ws.Signal())
	}
	return 1
}
