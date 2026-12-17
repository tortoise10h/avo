//go:build !unix

package runner

import "os/exec"

const supportsProcessReplace = false

func replaceProcess(shellPath string, args []string, dir string) error {
	return nil
}

func exitCodeFromExecError(err *exec.ExitError) int {
	if code := err.ExitCode(); code >= 0 {
		return code
	}
	return 1
}
