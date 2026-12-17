// Package cmd implements the Cobra CLI entrypoints and subcommands for avo.
package cmd

import (
	"fmt"
	"io"

	"github.com/spf13/cobra"

	"github.com/tortoise10h/avo/internal/store"
	"github.com/tortoise10h/avo/internal/ui"
)

// Version is the CLI version string, overridable at build time via -ldflags.
var Version = "dev"

type tuiRunner func(commands []store.Command) (ui.Result, error)

func defaultTUIRunner(commands []store.Command) (ui.Result, error) {
	return ui.Run(commands)
}

// NewRootCmd builds the root avo Cobra command.
func NewRootCmd() *cobra.Command {
	return newRootCmd(defaultTUIRunner)
}

func newRootCmd(runTUI tuiRunner) *cobra.Command {
	root := &cobra.Command{
		Use:          "avo",
		Short:        "Inline interactive parameterized command runner",
		Version:      Version,
		Args:         cobra.NoArgs,
		SilenceUsage: true,
		RunE: func(cmd *cobra.Command, args []string) error {
			s, err := store.NewDefault()
			if err != nil {
				return err
			}
			cmds, err := s.List()
			if err != nil {
				return err
			}

			res, err := runTUI(cmds)
			if err != nil {
				return err
			}
			if res.Cancelled || res.Selected == nil {
				return nil
			}

			if res.RenderedCommand != "" {
				_, err = fmt.Fprintf(cmd.OutOrStdout(), "%s\n", res.RenderedCommand)
				return err
			}
			_, err = fmt.Fprintf(cmd.OutOrStdout(), "%s: %s\n", res.Selected.Name, res.Selected.Template)
			return err
		},
	}

	root.SetVersionTemplate("avo {{.Version}}\n")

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
	return executeWithRunner(args, stdout, stderr, defaultTUIRunner)
}

func executeWithRunner(args []string, stdout, stderr io.Writer, runTUI tuiRunner) int {
	root := newRootCmd(runTUI)
	root.SetArgs(args)
	root.SetOut(stdout)
	root.SetErr(stderr)

	if err := root.Execute(); err != nil {
		return 1
	}
	return 0
}
