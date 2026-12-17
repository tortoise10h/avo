package cmd

import (
	"bytes"
	"context"
	"errors"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/tortoise10h/avo/internal/config"
	"github.com/tortoise10h/avo/internal/runner"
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

func TestExecuteNoArgsLoadsStoreRunsTUIAndExecutesAfterTeardown(t *testing.T) {
	cfgDir := t.TempDir()
	t.Setenv(config.EnvConfigDir, cfgDir)
	t.Setenv(config.EnvShell, "")
	t.Setenv(config.EnvShellInteractive, "")

	s := store.New(filepath.Join(cfgDir, "commands.json"))
	saved := store.Command{
		ID:       "docker-ps",
		Name:     "docker-ps",
		Template: "docker ps --format {{.Names}}",
	}
	if _, err := s.Upsert(saved); err != nil {
		t.Fatalf("Upsert() error = %v", err)
	}

	t.Run("runs rendered command strictly after TUI exits with config.json options", func(t *testing.T) {
		if err := os.WriteFile(filepath.Join(cfgDir, config.ConfigFileName), []byte(`{"shell": "fish", "interactive": false}`), 0o600); err != nil {
			t.Fatalf("WriteFile(config.json) error = %v", err)
		}
		t.Cleanup(func() { _ = os.Remove(filepath.Join(cfgDir, config.ConfigFileName)) })

		var out, errOut bytes.Buffer
		var events []string
		var gotCmds []store.Command
		var gotCommand string
		var gotOpts runner.Options

		code := executeWithDeps(
			[]string{},
			&out,
			&errOut,
			func(commands []store.Command) (ui.Result, error) {
				events = append(events, "tui:start")
				gotCmds = commands
				selected := commands[0]
				events = append(events, "tui:exit")
				return ui.Result{
					Selected:        &selected,
					RenderedCommand: "docker ps --format {{.Names}}",
				}, nil
			},
			func(ctx context.Context, command string, opts runner.Options) error {
				events = append(events, "runner:exec")
				gotCommand = command
				gotOpts = opts
				return nil
			},
		)

		if code != 0 {
			t.Fatalf("exit code = %d, want 0 (stderr=%q)", code, errOut.String())
		}
		if len(gotCmds) != 1 || gotCmds[0].ID != "docker-ps" {
			t.Fatalf("TUI received %+v, want [docker-ps]", gotCmds)
		}
		if wantOrder := "tui:start,tui:exit,runner:exec"; strings.Join(events, ",") != wantOrder {
			t.Fatalf("execution order = %v, want %s", events, wantOrder)
		}
		if gotCommand != "docker ps --format {{.Names}}" {
			t.Fatalf("executed command = %q, want %q", gotCommand, "docker ps --format {{.Names}}")
		}
		if gotOpts.Shell != "fish" || gotOpts.Interactive {
			t.Fatalf("runner opts = %+v, want Shell=fish Interactive=false", gotOpts)
		}
		if gotOpts.Stdin != nil || gotOpts.Stdout != nil || gotOpts.Stderr != nil {
			t.Fatalf("expected nil stream overrides so runner wires os.Stdin/Stdout/Stderr directly, got %+v", gotOpts)
		}
		if out.Len() != 0 {
			t.Fatalf("stdout = %q, want empty (command echo must go to stderr)", out.String())
		}
		if got, want := errOut.String(), "$ docker ps --format {{.Names}}\n"; got != want {
			t.Fatalf("stderr echo = %q, want %q", got, want)
		}
	})

	t.Run("propagates child non-zero exit code without extra avo error noise", func(t *testing.T) {
		var out, errOut bytes.Buffer

		code := executeWithDeps(
			[]string{},
			&out,
			&errOut,
			func(commands []store.Command) (ui.Result, error) {
				selected := commands[0]
				return ui.Result{
					Selected:        &selected,
					RenderedCommand: "exit 7",
				}, nil
			},
			func(ctx context.Context, command string, opts runner.Options) error {
				return &runner.ExitError{Code: 7, Err: errors.New("exit status 7")}
			},
		)

		if code != 7 {
			t.Fatalf("exit code = %d, want 7", code)
		}
		if got, want := errOut.String(), "$ exit 7\n"; got != want {
			t.Fatalf("stderr = %q, want only command echo %q without extra Error line", got, want)
		}
	})

	t.Run("cancelled exits quietly without invoking runner", func(t *testing.T) {
		var out, errOut bytes.Buffer
		runnerCalled := false

		code := executeWithDeps(
			[]string{},
			&out,
			&errOut,
			func(commands []store.Command) (ui.Result, error) {
				return ui.Result{Cancelled: true}, nil
			},
			func(ctx context.Context, command string, opts runner.Options) error {
				runnerCalled = true
				return nil
			},
		)

		if code != 0 {
			t.Fatalf("exit code = %d, want 0", code)
		}
		if runnerCalled {
			t.Fatal("runner must not be called when TUI is cancelled")
		}
		if out.Len() != 0 || errOut.Len() != 0 {
			t.Fatalf("expected silent cancel, got stdout=%q stderr=%q", out.String(), errOut.String())
		}
	})

	t.Run("invalid commands.json returns error without calling TUI or runner", func(t *testing.T) {
		badDir := t.TempDir()
		t.Setenv(config.EnvConfigDir, badDir)
		if err := os.WriteFile(filepath.Join(badDir, "commands.json"), []byte(`{invalid`), 0o600); err != nil {
			t.Fatalf("WriteFile() error = %v", err)
		}

		var out, errOut bytes.Buffer
		code := executeWithDeps(
			[]string{},
			&out,
			&errOut,
			func(commands []store.Command) (ui.Result, error) {
				t.Fatal("TUI runner should not be called when store load fails")
				return ui.Result{}, nil
			},
			func(ctx context.Context, command string, opts runner.Options) error {
				t.Fatal("command runner should not be called when store load fails")
				return nil
			},
		)
		if code == 0 {
			t.Fatal("exit code = 0, want non-zero for invalid commands.json")
		}
		if errOut.Len() == 0 {
			t.Fatal("stderr is empty, want decode error")
		}
	})

	t.Run("invalid config.json fails fast before opening TUI", func(t *testing.T) {
		badDir := t.TempDir()
		t.Setenv(config.EnvConfigDir, badDir)
		if err := os.WriteFile(filepath.Join(badDir, config.ConfigFileName), []byte(`{"shell": "bogus"}`), 0o600); err != nil {
			t.Fatalf("WriteFile() error = %v", err)
		}

		var out, errOut bytes.Buffer
		code := executeWithDeps(
			[]string{},
			&out,
			&errOut,
			func(commands []store.Command) (ui.Result, error) {
				t.Fatal("TUI runner should not be called when config.json is invalid")
				return ui.Result{}, nil
			},
			func(ctx context.Context, command string, opts runner.Options) error {
				t.Fatal("command runner should not be called when config.json is invalid")
				return nil
			},
		)
		if code == 0 {
			t.Fatal("exit code = 0, want non-zero for invalid config.json")
		}
		if !strings.Contains(errOut.String(), "unsupported shell") {
			t.Fatalf("stderr = %q, want unsupported shell error", errOut.String())
		}
	})
}
