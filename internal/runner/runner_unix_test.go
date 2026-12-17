//go:build unix

package runner

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"os"
	"os/exec"
	"strings"
	"testing"
)

const envTestExecHelper = "AVO_TEST_SYSCALL_EXEC_HELPER"

// TestSyscallExecHelper runs inside a child test process spawned by
// TestRunUnixSyscallExecReplacesProcess so syscall.Exec can replace the child
// process without terminating the outer `go test` runner.
func TestSyscallExecHelper(t *testing.T) {
	mode := os.Getenv(envTestExecHelper)
	if mode == "" {
		return
	}

	switch mode {
	case "pid":
		fmt.Printf("before=%d\n", os.Getpid())
		err := Run(context.Background(), `echo "after=$$"`, Options{
			Shell:       "sh",
			Interactive: false,
		})
		// syscall.Exec never returns on success.
		t.Fatalf("Run() unexpectedly returned: %v", err)

	case "exitcode":
		err := Run(context.Background(), "exit 19", Options{
			Shell:       "sh",
			Interactive: false,
		})
		t.Fatalf("Run() unexpectedly returned: %v", err)
	}
}

func TestRunUnixSyscallExecReplacesProcess(t *testing.T) {
	t.Run("replaces process with identical PID", func(t *testing.T) {
		cmd := exec.Command(os.Args[0], "-test.run=^TestSyscallExecHelper$")
		cmd.Env = append(os.Environ(), envTestExecHelper+"=pid")

		var out bytes.Buffer
		cmd.Stdout = &out
		cmd.Stderr = &out

		if err := cmd.Run(); err != nil {
			t.Fatalf("helper process failed: %v\noutput:\n%s", err, out.String())
		}

		var beforePID, afterPID string
		for _, line := range strings.Split(strings.TrimSpace(out.String()), "\n") {
			if v, ok := strings.CutPrefix(line, "before="); ok {
				beforePID = strings.TrimSpace(v)
			}
			if v, ok := strings.CutPrefix(line, "after="); ok {
				afterPID = strings.TrimSpace(v)
			}
		}
		if beforePID == "" || afterPID == "" {
			t.Fatalf("expected before/after PID lines, got:\n%s", out.String())
		}
		if beforePID != afterPID {
			t.Fatalf("PID changed across Run(): before=%s after=%s (expected syscall.Exec in-place replacement)", beforePID, afterPID)
		}
	})

	t.Run("propagates exact exit code directly from replaced shell", func(t *testing.T) {
		cmd := exec.Command(os.Args[0], "-test.run=^TestSyscallExecHelper$")
		cmd.Env = append(os.Environ(), envTestExecHelper+"=exitcode")

		err := cmd.Run()
		if err == nil {
			t.Fatal("expected non-zero exit status 19")
		}
		var exitErr *exec.ExitError
		if !errors.As(err, &exitErr) {
			t.Fatalf("unexpected error type %T: %v", err, err)
		}
		if exitErr.ExitCode() != 19 {
			t.Fatalf("exit code = %d, want 19", exitErr.ExitCode())
		}
	})
}
