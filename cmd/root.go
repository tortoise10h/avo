// Package cmd implements the Cobra CLI entrypoints and subcommands for avo.
package cmd

import (
	"fmt"
	"io"

	"github.com/spf13/cobra"
)

// Version is the CLI version string, overridable at build time via -ldflags.
var Version = "dev"

// NewRootCmd builds the root avo Cobra command.
func NewRootCmd() *cobra.Command {
	root := &cobra.Command{
		Use:          "avo",
		Short:        "Inline interactive parameterized command runner",
		Version:      Version,
		Args:         cobra.NoArgs,
		SilenceUsage: true,
		RunE: func(cmd *cobra.Command, args []string) error {
			_, err := fmt.Fprintln(cmd.OutOrStdout(), `avo: interactive TUI runner is not implemented yet (run "avo --help" for usage)`)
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
	root := NewRootCmd()
	root.SetArgs(args)
	root.SetOut(stdout)
	root.SetErr(stderr)

	if err := root.Execute(); err != nil {
		return 1
	}
	return 0
}
