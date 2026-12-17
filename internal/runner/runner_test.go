package runner

import (
	"bytes"
	"context"
	"errors"
	"os/exec"
	"reflect"
	"strings"
	"testing"

	"github.com/tortoise10h/avo/internal/config"
)

func TestBuildArgs(t *testing.T) {
	cases := []struct {
		name        string
		shellPath   string
		interactive bool
		command     string
		want        []string
	}{
		{
			name:        "fish interactive",
			shellPath:   "/opt/homebrew/bin/fish",
			interactive: true,
			command:     "echo hi",
			want:        []string{"-i", "-c", "echo hi"},
		},
		{
			name:        "fish non-interactive",
			shellPath:   "fish",
			interactive: false,
			command:     "echo hi",
			want:        []string{"-c", "echo hi"},
		},
		{
			name:        "zsh interactive",
			shellPath:   "/bin/zsh",
			interactive: true,
			command:     "kubectl logs -n prod deploy/app",
			want:        []string{"-i", "-c", "kubectl logs -n prod deploy/app"},
		},
		{
			name:        "bash interactive",
			shellPath:   "/bin/bash",
			interactive: true,
			command:     "docker ps",
			want:        []string{"-i", "-c", "docker ps"},
		},
		{
			name:        "bash non-interactive",
			shellPath:   "/bin/bash",
			interactive: false,
			command:     "docker ps",
			want:        []string{"-c", "docker ps"},
		},
		{
			name:        "sh fallback omits -i even when interactive requested",
			shellPath:   "/bin/sh",
			interactive: true,
			command:     "echo fallback",
			want:        []string{"-c", "echo fallback"},
		},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			got := BuildArgs(tc.shellPath, tc.interactive, tc.command)
			if !reflect.DeepEqual(got, tc.want) {
				t.Fatalf("BuildArgs(%q, %v, %q) = %#v, want %#v", tc.shellPath, tc.interactive, tc.command, got, tc.want)
			}
		})
	}
}

func TestResolveShellPrecedence(t *testing.T) {
	t.Run("explicit configured shell wins over $SHELL", func(t *testing.T) {
		t.Setenv("SHELL", "/bin/zsh")
		got, err := ResolveShell("sh")
		if err != nil {
			t.Fatalf("ResolveShell(\"sh\") error = %v", err)
		}
		if config.NormalizeShellName(got) != "sh" {
			t.Fatalf("ResolveShell(\"sh\") = %q, want sh binary", got)
		}
	})

	t.Run("uses $SHELL when configured shell is empty", func(t *testing.T) {
		shPath, err := exec.LookPath("sh")
		if err != nil {
			t.Skip("sh not found in PATH")
		}
		t.Setenv("SHELL", shPath)
		got, err := ResolveShell("")
		if err != nil {
			t.Fatalf("ResolveShell(\"\") error = %v", err)
		}
		if got != shPath {
			t.Fatalf("ResolveShell(\"\") = %q, want %q", got, shPath)
		}
	})

	t.Run("falls back to /bin/sh when $SHELL is unset or unsupported", func(t *testing.T) {
		t.Setenv("SHELL", "/usr/bin/unsupported-shell")
		got, err := ResolveShell("")
		if err != nil {
			t.Fatalf("ResolveShell(\"\") fallback error = %v", err)
		}
		if config.NormalizeShellName(got) != "sh" {
			t.Fatalf("ResolveShell(\"\") fallback = %q, want sh", got)
		}
	})

	t.Run("rejects unsupported explicit shell", func(t *testing.T) {
		_, err := ResolveShell("tcsh")
		if err == nil || !strings.Contains(err.Error(), "unsupported shell") {
			t.Fatalf("ResolveShell(\"tcsh\") error = %v, want unsupported shell error", err)
		}
	})
}

func TestRunStreamsExitCodeAndEmptyCommand(t *testing.T) {
	t.Run("rejects empty command", func(t *testing.T) {
		err := Run(context.Background(), "   ", Options{Shell: "sh"})
		if !errors.Is(err, ErrEmptyCommand) {
			t.Fatalf("Run() error = %v, want ErrEmptyCommand", err)
		}
	})

	t.Run("wires stdin stdout stderr and shell env cleanly", func(t *testing.T) {
		t.Setenv("AVO_RUNNER_TEST_VAR", "avocado")
		var out, errOut bytes.Buffer

		err := Run(context.Background(), `read line; echo "in:$line env:$AVO_RUNNER_TEST_VAR"; echo "warn-msg" >&2`, Options{
			Shell:       "sh",
			Interactive: false,
			Stdin:       strings.NewReader("hello-tty\n"),
			Stdout:      &out,
			Stderr:      &errOut,
		})
		if err != nil {
			t.Fatalf("Run() error = %v", err)
		}
		if got, want := out.String(), "in:hello-tty env:avocado\n"; got != want {
			t.Fatalf("stdout = %q, want %q", got, want)
		}
		if got, want := errOut.String(), "warn-msg\n"; got != want {
			t.Fatalf("stderr = %q, want %q", got, want)
		}
	})

	t.Run("propagates exact non-zero exit code via ExitError", func(t *testing.T) {
		var out, errOut bytes.Buffer
		err := Run(context.Background(), "echo failing >&2; exit 42", Options{
			Shell:       "sh",
			Interactive: false,
			Stdin:       strings.NewReader(""),
			Stdout:      &out,
			Stderr:      &errOut,
		})
		if err == nil {
			t.Fatal("Run() error = nil, want *ExitError")
		}
		var exitErr *ExitError
		if !errors.As(err, &exitErr) {
			t.Fatalf("Run() error type = %T (%v), want *ExitError", err, err)
		}
		if exitErr.Code != 42 {
			t.Fatalf("ExitError.Code = %d, want 42", exitErr.Code)
		}
		if errOut.String() != "failing\n" {
			t.Fatalf("stderr = %q, want %q", errOut.String(), "failing\n")
		}
	})
}

func TestRunAcrossInstalledShellsInteractiveAndNonInteractive(t *testing.T) {
	shells := []string{"bash", "zsh", "fish"}

	for _, sh := range shells {
		if _, err := exec.LookPath(sh); err != nil {
			continue
		}
		for _, interactive := range []bool{false, true} {
			mode := "non-interactive"
			if interactive {
				mode = "interactive"
			}
			t.Run(sh+"/"+mode, func(t *testing.T) {
				var out, errOut bytes.Buffer
				err := Run(context.Background(), "echo avo-shell-ok", Options{
					Shell:       sh,
					Interactive: interactive,
					Stdin:       strings.NewReader(""),
					Stdout:      &out,
					Stderr:      &errOut,
				})
				if err != nil {
					t.Fatalf("Run(%s, interactive=%v) error = %v (stderr=%q)", sh, interactive, err, errOut.String())
				}
				if !strings.Contains(out.String(), "avo-shell-ok") {
					t.Fatalf("Run(%s, interactive=%v) stdout = %q, want substring %q", sh, interactive, out.String(), "avo-shell-ok")
				}
			})
		}
	}
}
