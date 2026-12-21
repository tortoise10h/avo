// Package cmd implements the Cobra CLI entrypoints and subcommands for avo.
package cmd

import (
	"context"
	"errors"
	"fmt"
	"io"
	"os"
	"time"

	"github.com/spf13/cobra"

	"github.com/tortoise10h/avo/internal/config"
	"github.com/tortoise10h/avo/internal/history"
	"github.com/tortoise10h/avo/internal/runner"
	"github.com/tortoise10h/avo/internal/store"
	"github.com/tortoise10h/avo/internal/template"
	"github.com/tortoise10h/avo/internal/ui"
)

// Version is the CLI version string, overridable at build time via -ldflags.
var Version = "dev"

type tuiRunner func(commands []store.Command) (ui.Result, error)
type lastTUIRunner func(entries []history.Entry, confirm bool) (ui.LastResult, error)
type lastConfirmRunner func(entry history.Entry) (ui.LastResult, error)
type saveTUIRunner func() (ui.SaveResult, error)
type newTUIRunner func() (ui.EditorResult, error)
type editTUIRunner func(cmd store.Command) (ui.EditorResult, error)
type lastShellCmdReader func(opts history.Options) (history.ShellCommand, error)
type cmdRunner func(ctx context.Context, command string, opts runner.Options) error

type execDeps struct {
	runTUI           tuiRunner
	runLastTUI       lastTUIRunner
	runLastConfirm   lastConfirmRunner
	runSaveTUI       saveTUIRunner
	runNewTUI        newTUIRunner
	runEditTUI       editTUIRunner
	readLastShellCmd lastShellCmdReader
	runCmd           cmdRunner
}

func defaultDeps() execDeps {
	return execDeps{
		runTUI:           defaultTUIRunner,
		runLastTUI:       defaultLastTUIRunner,
		runLastConfirm:   defaultLastConfirmRunner,
		runSaveTUI:       defaultSaveTUIRunner,
		runNewTUI:        defaultNewTUIRunner,
		runEditTUI:       defaultEditTUIRunner,
		readLastShellCmd: defaultLastShellCmdReader,
		runCmd:           defaultCmdRunner,
	}
}

func defaultTUIRunner(commands []store.Command) (ui.Result, error) {
	return ui.RunWithSave(commands, func(updated store.Command) error {
		s, err := store.NewDefault()
		if err != nil {
			return err
		}
		_, err = s.Upsert(updated)
		return err
	})
}

func defaultLastTUIRunner(entries []history.Entry, confirm bool) (ui.LastResult, error) {
	return ui.RunLast(entries, confirm)
}

func defaultLastConfirmRunner(entry history.Entry) (ui.LastResult, error) {
	return ui.RunLastConfirm(entry)
}

func defaultSaveTUIRunner() (ui.SaveResult, error) {
	return ui.RunSave()
}

func defaultNewTUIRunner() (ui.EditorResult, error) {
	return ui.RunNew()
}

func defaultEditTUIRunner(cmd store.Command) (ui.EditorResult, error) {
	return ui.RunEdit(cmd)
}

func defaultLastShellCmdReader(opts history.Options) (history.ShellCommand, error) {
	return history.LastShellCommand(opts)
}

func defaultCmdRunner(ctx context.Context, command string, opts runner.Options) error {
	return runner.Run(ctx, command, opts)
}

// NewRootCmd builds the root avo Cobra command.
func NewRootCmd() *cobra.Command {
	return newRootCmd(defaultDeps())
}

func newRootCmd(d execDeps) *cobra.Command {
	root := &cobra.Command{
		Use:           "avo",
		Short:         "Inline interactive parameterized command runner",
		Version:       Version,
		Args:          cobra.NoArgs,
		SilenceUsage:  true,
		SilenceErrors: true,
		RunE: func(cmd *cobra.Command, args []string) error {
			settings, err := config.LoadSettings()
			if err != nil {
				return err
			}

			s, err := store.NewDefault()
			if err != nil {
				return err
			}
			cmds, err := s.List()
			if err != nil {
				return err
			}

			// Run the inline Bubble Tea TUI to completion so terminal raw mode is
			// fully torn down and cooked mode restored BEFORE spawning any child process.
			res, err := d.runTUI(cmds)
			if err != nil {
				return err
			}
			if res.Cancelled || res.Selected == nil {
				return nil
			}

			finalCommand := res.RenderedCommand
			if finalCommand == "" {
				rendered, err := template.RenderStrict(*res.Selected, template.NewInput(*res.Selected))
				if err != nil {
					return err
				}
				finalCommand = rendered.Command
			}

			return executeCommand(cmd, d.runCmd, settings, finalCommand, res.Selected.ID)
		},
	}

	root.SetVersionTemplate("avo {{.Version}}\n")

	root.AddCommand(newLastCmd(d))
	root.AddCommand(newSaveCmd(d))
	root.AddCommand(newNewCmd(d))
	root.AddCommand(newEditCmd(d))

	root.AddCommand(&cobra.Command{
		Use:   "version",
		Short: "Print the avo version",
		Args:  cobra.NoArgs,
		RunE: func(cmd *cobra.Command, args []string) error {
			_, err := fmt.Fprintf(cmd.OutOrStdout(), "avo %s\n", Version)
			return err
		},
	})

	return root
}

// Execute runs the avo CLI with the provided arguments and returns a process exit code.
func Execute(args []string, stdout, stderr io.Writer) int {
	return executeWithAllDeps(args, stdout, stderr, defaultDeps())
}

func executeWithDeps(args []string, stdout, stderr io.Writer, runTUI tuiRunner, runCmd cmdRunner) int {
	d := defaultDeps()
	d.runTUI = runTUI
	d.runCmd = runCmd
	return executeWithAllDeps(args, stdout, stderr, d)
}

func executeWithAllDeps(args []string, stdout, stderr io.Writer, d execDeps) int {
	root := newRootCmd(d)
	root.SetArgs(args)
	root.SetOut(stdout)
	root.SetErr(stderr)

	if err := root.Execute(); err != nil {
		var exitErr *runner.ExitError
		if errors.As(err, &exitErr) {
			return exitErr.Code
		}
		_, _ = fmt.Fprintf(stderr, "Error: %v\n", err)
		return 1
	}
	return 0
}

// executeCommand persists the executed command to avo's run history and updates
// last_run_at on the matching saved command BEFORE invoking runCmd (critical on
// Unix where runner.Run replaces the process via syscall.Exec), echoes the
// command to stderr, and runs it through the shell.
func executeCommand(cmd *cobra.Command, runCmd cmdRunner, settings config.Settings, command, commandID string) error {
	ranAt := recordExecutionHistory(cmd.ErrOrStderr(), command, commandID)
	if commandID != "" {
		markCommandLastRun(cmd.ErrOrStderr(), commandID, ranAt)
	}
	writeCommandEcho(cmd.ErrOrStderr(), command)

	return runCmd(cmd.Context(), command, runner.Options{
		Shell:       settings.Shell,
		Interactive: settings.IsInteractive(),
	})
}

func recordExecutionHistory(stderr io.Writer, command, commandID string) time.Time {
	hs, err := history.NewDefault()
	if err != nil {
		_, _ = fmt.Fprintf(stderr, "Warning: failed to resolve history path: %v\n", err)
		return time.Now().UTC()
	}
	entry, err := hs.Record(command, commandID)
	if err != nil {
		_, _ = fmt.Fprintf(stderr, "Warning: failed to save execution history: %v\n", err)
		return time.Now().UTC()
	}
	return entry.RanAt
}

func markCommandLastRun(stderr io.Writer, commandID string, ranAt time.Time) {
	s, err := store.NewDefault()
	if err != nil {
		_, _ = fmt.Fprintf(stderr, "Warning: failed to resolve commands path: %v\n", err)
		return
	}
	if err := s.MarkRun(commandID, ranAt); err != nil && !errors.Is(err, store.ErrCommandNotFound) {
		_, _ = fmt.Fprintf(stderr, "Warning: failed to update last_run_at for %q: %v\n", commandID, err)
	}
}

func writeCommandEcho(w io.Writer, command string) {
	if isTerminalWriter(w) && os.Getenv("NO_COLOR") == "" {
		_, _ = fmt.Fprintln(w, ui.FormatCommandEcho(command))
		return
	}
	_, _ = fmt.Fprintf(w, "$ %s\n", command)
}

func isTerminalWriter(w io.Writer) bool {
	f, ok := w.(*os.File)
	if !ok {
		return false
	}
	info, err := f.Stat()
	if err != nil {
		return false
	}
	return (info.Mode() & os.ModeCharDevice) != 0
}
