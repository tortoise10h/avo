package cmd

import (
	"errors"
	"fmt"
	"strconv"

	"github.com/spf13/cobra"

	"github.com/tortoise10h/avo/internal/config"
	"github.com/tortoise10h/avo/internal/history"
)

func newLastCmd(d execDeps) *cobra.Command {
	var confirm bool

	lastCmd := &cobra.Command{
		Use:     "last [N]",
		Aliases: []string{"r"},
		Short:   "Re-run the most recent command or pick from the last N runs",
		Args:    cobra.MaximumNArgs(1),
		RunE: func(cmd *cobra.Command, args []string) error {
			count := 0
			if len(args) == 1 {
				n, err := parsePositiveCount(args[0])
				if err != nil {
					return err
				}
				count = n
			}

			settings, err := config.LoadSettings()
			if err != nil {
				return err
			}

			hs, err := history.NewDefault()
			if err != nil {
				return err
			}

			if len(args) == 0 {
				entry, err := hs.Latest()
				if err != nil {
					if errors.Is(err, history.ErrNoHistory) {
						return errors.New("no execution history yet — run a command with avo first")
					}
					return err
				}

				if confirm {
					res, err := d.runLastConfirm(entry)
					if err != nil {
						return err
					}
					if res.Cancelled || res.Selected == nil {
						return nil
					}
					entry = *res.Selected
				}

				return executeCommand(cmd, d.runCmd, settings, entry.Command, entry.CommandID)
			}

			entries, err := hs.Recent(count)
			if err != nil {
				return err
			}
			if len(entries) == 0 {
				return errors.New("no execution history yet — run a command with avo first")
			}

			res, err := d.runLastTUI(entries, confirm)
			if err != nil {
				return err
			}
			if res.Cancelled || res.Selected == nil {
				return nil
			}

			entry := *res.Selected
			return executeCommand(cmd, d.runCmd, settings, entry.Command, entry.CommandID)
		},
	}

	lastCmd.Flags().BoolVarP(&confirm, "confirm", "c", false, "preview and confirm the command before running")

	return lastCmd
}

func parsePositiveCount(raw string) (int, error) {
	n, err := strconv.Atoi(raw)
	if err != nil || n <= 0 {
		return 0, fmt.Errorf("invalid count %q: must be a positive integer", raw)
	}
	return n, nil
}
