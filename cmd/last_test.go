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
	"github.com/tortoise10h/avo/internal/history"
	"github.com/tortoise10h/avo/internal/runner"
	"github.com/tortoise10h/avo/internal/store"
	"github.com/tortoise10h/avo/internal/ui"
)

func seedHistory(t *testing.T, cfgDir string, commands ...string) *history.Store {
	t.Helper()
	hs := history.New(filepath.Join(cfgDir, config.HistoryFileName))
	for _, c := range commands {
		if _, err := hs.Record(c, ""); err != nil {
			t.Fatalf("seed Record(%q) error = %v", c, err)
		}
	}
	return hs
}

func TestRootExecutionRecordsHistoryBeforeRunning(t *testing.T) {
	cfgDir := t.TempDir()
	t.Setenv(config.EnvConfigDir, cfgDir)

	s := store.New(filepath.Join(cfgDir, config.CommandsFileName))
	if _, err := s.Upsert(store.Command{
		ID:       "docker-ps",
		Name:     "docker-ps",
		Template: "docker ps -a",
	}); err != nil {
		t.Fatalf("Upsert() error = %v", err)
	}

	hs := history.New(filepath.Join(cfgDir, config.HistoryFileName))
	var out, errOut bytes.Buffer
	var historyPresentDuringExec bool
	var lastRunUpdatedDuringExec bool

	code := executeWithDeps(
		[]string{},
		&out,
		&errOut,
		func(commands []store.Command) (ui.Result, error) {
			selected := commands[0]
			return ui.Result{
				Selected:        &selected,
				RenderedCommand: "docker ps -a",
			}, nil
		},
		func(ctx context.Context, command string, opts runner.Options) error {
			// Verify history and command last_run_at are already persisted BEFORE runCmd (essential for syscall.Exec).
			latest, err := hs.Latest()
			if err == nil && latest.Command == "docker ps -a" && latest.CommandID == "docker-ps" {
				historyPresentDuringExec = true
			}
			savedCmd, err := s.Get("docker-ps")
			if err == nil && !savedCmd.LastRunAt.IsZero() && savedCmd.LastRunAt.Equal(latest.RanAt) {
				lastRunUpdatedDuringExec = true
			}
			return nil
		},
	)

	if code != 0 {
		t.Fatalf("exit code = %d, want 0 (stderr=%q)", code, errOut.String())
	}
	if !historyPresentDuringExec {
		t.Fatal("expected execution history to be persisted BEFORE invoking runner")
	}
	if !lastRunUpdatedDuringExec {
		t.Fatal("expected command last_run_at to be persisted BEFORE invoking runner")
	}
}

func TestExecuteLastImmediateRerun(t *testing.T) {
	cfgDir := t.TempDir()
	t.Setenv(config.EnvConfigDir, cfgDir)
	t.Setenv(config.EnvShell, "")
	t.Setenv(config.EnvShellInteractive, "")

	seedHistory(t, cfgDir, "echo older", "docker ps --all")

	var out, errOut bytes.Buffer
	var gotCommand string

	d := execDeps{
		runLastTUI: func(entries []history.Entry, confirm bool) (ui.LastResult, error) {
			t.Fatal("runLastTUI must not be called for `avo last` with no N")
			return ui.LastResult{}, nil
		},
		runLastConfirm: func(entry history.Entry) (ui.LastResult, error) {
			t.Fatal("runLastConfirm must not be called without --confirm")
			return ui.LastResult{}, nil
		},
		runCmd: func(ctx context.Context, command string, opts runner.Options) error {
			gotCommand = command
			return nil
		},
	}

	code := executeWithAllDeps([]string{"last"}, &out, &errOut, d)
	if code != 0 {
		t.Fatalf("exit code = %d, want 0 (stderr=%q)", code, errOut.String())
	}
	if gotCommand != "docker ps --all" {
		t.Fatalf("executed command = %q, want %q", gotCommand, "docker ps --all")
	}
	if got, want := errOut.String(), "$ docker ps --all\n"; got != want {
		t.Fatalf("stderr = %q, want %q", got, want)
	}

	// Verify short alias `avo r` behaves identically.
	out.Reset()
	errOut.Reset()
	gotCommand = ""
	code = executeWithAllDeps([]string{"r"}, &out, &errOut, d)
	if code != 0 {
		t.Fatalf("`avo r` exit code = %d, want 0 (stderr=%q)", code, errOut.String())
	}
	if gotCommand != "docker ps --all" {
		t.Fatalf("`avo r` executed command = %q, want %q", gotCommand, "docker ps --all")
	}

	// Re-running a history entry whose command_id no longer exists in commands.json
	// must succeed quietly without printing a warning.
	hs := history.New(filepath.Join(cfgDir, config.HistoryFileName))
	if _, err := hs.Record("echo ghost", "deleted-cmd-id"); err != nil {
		t.Fatalf("Record(ghost) error = %v", err)
	}
	out.Reset()
	errOut.Reset()
	gotCommand = ""
	code = executeWithAllDeps([]string{"last"}, &out, &errOut, d)
	if code != 0 {
		t.Fatalf("ghost command_id exit code = %d, want 0 (stderr=%q)", code, errOut.String())
	}
	if got, want := errOut.String(), "$ echo ghost\n"; got != want {
		t.Fatalf("stderr = %q, want %q (no warning for deleted command_id)", got, want)
	}
}

func TestExecuteLastWithConfirmFlag(t *testing.T) {
	cfgDir := t.TempDir()
	t.Setenv(config.EnvConfigDir, cfgDir)
	seedHistory(t, cfgDir, "echo first", "kubectl get pods -A")

	t.Run("confirmed runs command", func(t *testing.T) {
		var out, errOut bytes.Buffer
		var events []string
		var gotCommand string

		d := execDeps{
			runLastConfirm: func(entry history.Entry) (ui.LastResult, error) {
				events = append(events, "confirm:start")
				if entry.Command != "kubectl get pods -A" {
					t.Fatalf("confirm received %q, want latest command", entry.Command)
				}
				events = append(events, "confirm:accept")
				return ui.LastResult{Selected: &entry}, nil
			},
			runCmd: func(ctx context.Context, command string, opts runner.Options) error {
				events = append(events, "runner:exec")
				gotCommand = command
				return nil
			},
		}

		code := executeWithAllDeps([]string{"last", "--confirm"}, &out, &errOut, d)
		if code != 0 {
			t.Fatalf("exit code = %d, want 0 (stderr=%q)", code, errOut.String())
		}
		if gotCommand != "kubectl get pods -A" {
			t.Fatalf("executed command = %q, want %q", gotCommand, "kubectl get pods -A")
		}
		if want := "confirm:start,confirm:accept,runner:exec"; strings.Join(events, ",") != want {
			t.Fatalf("events = %v, want %s", events, want)
		}
	})

	t.Run("cancelled exits quietly without running", func(t *testing.T) {
		var out, errOut bytes.Buffer
		runnerCalled := false

		d := execDeps{
			runLastConfirm: func(entry history.Entry) (ui.LastResult, error) {
				return ui.LastResult{Cancelled: true}, nil
			},
			runCmd: func(ctx context.Context, command string, opts runner.Options) error {
				runnerCalled = true
				return nil
			},
		}

		code := executeWithAllDeps([]string{"last", "-c"}, &out, &errOut, d)
		if code != 0 {
			t.Fatalf("exit code = %d, want 0", code)
		}
		if runnerCalled {
			t.Fatal("runner must not be called when confirm is cancelled")
		}
		if out.Len() != 0 || errOut.Len() != 0 {
			t.Fatalf("expected silent cancel, got stdout=%q stderr=%q", out.String(), errOut.String())
		}
	})
}

func TestExecuteLastWithCountOpensSelectorAndPromotesSelection(t *testing.T) {
	cfgDir := t.TempDir()
	t.Setenv(config.EnvConfigDir, cfgDir)
	hs := seedHistory(t, cfgDir, "cmd-1", "cmd-2", "cmd-3", "cmd-4", "cmd-5")

	var out, errOut bytes.Buffer
	var gotEntries []history.Entry
	var gotConfirm bool
	var gotCommand string

	d := execDeps{
		runLastTUI: func(entries []history.Entry, confirm bool) (ui.LastResult, error) {
			gotEntries = entries
			gotConfirm = confirm
			chosen := entries[2] // cmd-3
			return ui.LastResult{Selected: &chosen}, nil
		},
		runCmd: func(ctx context.Context, command string, opts runner.Options) error {
			gotCommand = command
			return nil
		},
	}

	code := executeWithAllDeps([]string{"last", "3", "--confirm"}, &out, &errOut, d)
	if code != 0 {
		t.Fatalf("exit code = %d, want 0 (stderr=%q)", code, errOut.String())
	}
	if len(gotEntries) != 3 {
		t.Fatalf("selector received %d entries, want 3", len(gotEntries))
	}
	if gotEntries[0].Command != "cmd-5" || gotEntries[1].Command != "cmd-4" || gotEntries[2].Command != "cmd-3" {
		t.Fatalf("unexpected selector entries: %+v", gotEntries)
	}
	if !gotConfirm {
		t.Fatal("expected confirm=true to be passed to selector TUI")
	}
	if gotCommand != "cmd-3" {
		t.Fatalf("executed command = %q, want %q", gotCommand, "cmd-3")
	}

	// Verify re-running cmd-3 promoted it to index 0 without duplicating it.
	updated, err := hs.List()
	if err != nil {
		t.Fatalf("hs.List() error = %v", err)
	}
	if len(updated) != 5 || updated[0].Command != "cmd-3" {
		t.Fatalf("updated history = %+v, want cmd-3 promoted to head with len 5", updated)
	}
}

func TestExecuteLastErrorCases(t *testing.T) {
	t.Run("empty history returns helpful error", func(t *testing.T) {
		cfgDir := t.TempDir()
		t.Setenv(config.EnvConfigDir, cfgDir)

		for _, args := range [][]string{{"last"}, {"last", "5"}} {
			var out, errOut bytes.Buffer
			code := executeWithAllDeps(args, &out, &errOut, execDeps{
				runLastTUI: func(entries []history.Entry, confirm bool) (ui.LastResult, error) {
					t.Fatal("TUI should not open when history is empty")
					return ui.LastResult{}, nil
				},
				runCmd: func(ctx context.Context, command string, opts runner.Options) error {
					t.Fatal("runner should not be called when history is empty")
					return nil
				},
			})
			if code != 1 {
				t.Fatalf("Execute(%v) exit code = %d, want 1", args, code)
			}
			if !strings.Contains(errOut.String(), "no execution history yet") {
				t.Fatalf("Execute(%v) stderr = %q, want empty history error", args, errOut.String())
			}
		}
	})

	t.Run("invalid N arguments rejected", func(t *testing.T) {
		cfgDir := t.TempDir()
		t.Setenv(config.EnvConfigDir, cfgDir)
		seedHistory(t, cfgDir, "echo hi")

		for _, args := range [][]string{
			{"last", "0"},
			{"last", "abc"},
			{"last", "--", "-2"},
			{"last", "1", "2"},
		} {
			var out, errOut bytes.Buffer
			code := executeWithAllDeps(args, &out, &errOut, defaultDeps())
			if code == 0 {
				t.Fatalf("Execute(%v) exit code = 0, want non-zero", args)
			}
			if errOut.Len() == 0 {
				t.Fatalf("Execute(%v) stderr empty, want error message", args)
			}
		}
	})

	t.Run("corrupted history.json returns error", func(t *testing.T) {
		cfgDir := t.TempDir()
		t.Setenv(config.EnvConfigDir, cfgDir)
		if err := os.WriteFile(filepath.Join(cfgDir, config.HistoryFileName), []byte(`{corrupt`), 0o600); err != nil {
			t.Fatalf("WriteFile() error = %v", err)
		}

		var out, errOut bytes.Buffer
		code := executeWithAllDeps([]string{"last"}, &out, &errOut, defaultDeps())
		if code == 0 {
			t.Fatal("expected non-zero exit code for corrupted history.json")
		}
		if errOut.Len() == 0 {
			t.Fatal("expected error output for corrupted history.json")
		}
	})

	t.Run("propagates non-zero child exit code", func(t *testing.T) {
		cfgDir := t.TempDir()
		t.Setenv(config.EnvConfigDir, cfgDir)
		seedHistory(t, cfgDir, "exit 42")

		var out, errOut bytes.Buffer
		code := executeWithAllDeps([]string{"last"}, &out, &errOut, execDeps{
			runCmd: func(ctx context.Context, command string, opts runner.Options) error {
				return &runner.ExitError{Code: 42, Err: errors.New("exit status 42")}
			},
		})
		if code != 42 {
			t.Fatalf("exit code = %d, want 42", code)
		}
		if got, want := errOut.String(), "$ exit 42\n"; got != want {
			t.Fatalf("stderr = %q, want %q", got, want)
		}
	})
}
