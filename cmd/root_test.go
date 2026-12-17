package cmd

import (
	"bytes"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/tortoise10h/avo/internal/store"
	"github.com/tortoise10h/avo/internal/ui"
)

func TestExecuteHelp(t *testing.T) {
	for _, arg := range []string{"-h", "--help", "help"} {
		var out, errOut bytes.Buffer
		code := Execute([]string{arg}, &out, &errOut)
		if code != 0 {
			t.Fatalf("Execute(%q) exit code = %d, want 0", arg, code)
		}
		if !strings.Contains(out.String(), "Usage:") {
			t.Fatalf("Execute(%q) stdout = %q, want usage text", arg, out.String())
		}
		if errOut.Len() != 0 {
			t.Fatalf("Execute(%q) stderr = %q, want empty", arg, errOut.String())
		}
	}
}

func TestExecuteVersion(t *testing.T) {
	for _, arg := range []string{"-v", "--version", "version"} {
		var out, errOut bytes.Buffer
		code := Execute([]string{arg}, &out, &errOut)
		if code != 0 {
			t.Fatalf("Execute(%q) exit code = %d, want 0", arg, code)
		}
		want := "avo " + Version + "\n"
		if out.String() != want {
			t.Fatalf("Execute(%q) stdout = %q, want %q", arg, out.String(), want)
		}
		if errOut.Len() != 0 {
			t.Fatalf("Execute(%q) stderr = %q, want empty", arg, errOut.String())
		}
	}
}

func TestExecuteUnknownCommandAndFlag(t *testing.T) {
	for _, arg := range []string{"--does-not-exist", "unknown"} {
		var out, errOut bytes.Buffer
		code := Execute([]string{arg}, &out, &errOut)
		if code == 0 {
			t.Fatalf("Execute(%q) exit code = 0, want non-zero", arg)
		}
		if errOut.Len() == 0 {
			t.Fatalf("Execute(%q) stderr is empty, want error message", arg)
		}
	}
}

func TestExecuteNoArgsLoadsStoreAndRunsTUI(t *testing.T) {
	cfgDir := t.TempDir()
	t.Setenv("AVO_CONFIG_DIR", cfgDir)

	s := store.New(filepath.Join(cfgDir, "commands.json"))
	saved := store.Command{
		ID:       "git-fetch",
		Name:     "git-fetch",
		Template: "git fetch --all -p",
	}
	if _, err := s.Upsert(saved); err != nil {
		t.Fatalf("Upsert() error = %v", err)
	}

	t.Run("selected command prints summary", func(t *testing.T) {
		var out, errOut bytes.Buffer
		var gotCmds []store.Command

		code := executeWithRunner([]string{}, &out, &errOut, func(commands []store.Command) (ui.Result, error) {
			gotCmds = commands
			selected := commands[0]
			return ui.Result{Selected: &selected}, nil
		})

		if code != 0 {
			t.Fatalf("exit code = %d, want 0 (stderr=%q)", code, errOut.String())
		}
		if len(gotCmds) != 1 || gotCmds[0].ID != "git-fetch" {
			t.Fatalf("runner received %+v, want [git-fetch]", gotCmds)
		}
		want := "git-fetch: git fetch --all -p\n"
		if out.String() != want {
			t.Fatalf("stdout = %q, want %q", out.String(), want)
		}
	})

	t.Run("rendered command prints final command", func(t *testing.T) {
		var out, errOut bytes.Buffer

		code := executeWithRunner([]string{}, &out, &errOut, func(commands []store.Command) (ui.Result, error) {
			selected := commands[0]
			return ui.Result{
				Selected:        &selected,
				RenderedCommand: "git fetch --all -p",
			}, nil
		})

		if code != 0 {
			t.Fatalf("exit code = %d, want 0 (stderr=%q)", code, errOut.String())
		}
		if got, want := out.String(), "git fetch --all -p\n"; got != want {
			t.Fatalf("stdout = %q, want %q", got, want)
		}
	})

	t.Run("cancelled exits quietly", func(t *testing.T) {
		var out, errOut bytes.Buffer
		code := executeWithRunner([]string{}, &out, &errOut, func(commands []store.Command) (ui.Result, error) {
			return ui.Result{Cancelled: true}, nil
		})
		if code != 0 {
			t.Fatalf("exit code = %d, want 0", code)
		}
		if out.Len() != 0 || errOut.Len() != 0 {
			t.Fatalf("expected silent cancel, got stdout=%q stderr=%q", out.String(), errOut.String())
		}
	})

	t.Run("invalid commands.json returns error", func(t *testing.T) {
		badDir := t.TempDir()
		t.Setenv("AVO_CONFIG_DIR", badDir)
		if err := os.WriteFile(filepath.Join(badDir, "commands.json"), []byte(`{invalid`), 0o600); err != nil {
			t.Fatalf("WriteFile() error = %v", err)
		}

		var out, errOut bytes.Buffer
		code := executeWithRunner([]string{}, &out, &errOut, func(commands []store.Command) (ui.Result, error) {
			t.Fatal("TUI runner should not be called when store load fails")
			return ui.Result{}, nil
		})
		if code == 0 {
			t.Fatal("exit code = 0, want non-zero for invalid commands.json")
		}
		if errOut.Len() == 0 {
			t.Fatal("stderr is empty, want decode error")
		}
	})
}
