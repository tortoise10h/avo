package cmd

import (
	"errors"
	"fmt"
	"io"
	"strings"

	"github.com/spf13/cobra"

	"github.com/tortoise10h/avo/internal/config"
	"github.com/tortoise10h/avo/internal/history"
	"github.com/tortoise10h/avo/internal/store"
	"github.com/tortoise10h/avo/internal/template"
)

func newSaveCmd(d execDeps) *cobra.Command {
	saveCmd := &cobra.Command{
		Use:   "save",
		Short: "Save a command via inline input, or use 'avo save last' for shell history",
		Args:  cobra.NoArgs,
		RunE: func(cmd *cobra.Command, args []string) error {
			res, err := d.runSaveTUI()
			if err != nil {
				return err
			}
			if res.Cancelled || strings.TrimSpace(res.Command) == "" {
				return nil
			}
			return saveRawCommand(cmd.OutOrStdout(), res.Command, res.Name)
		},
	}

	saveCmd.AddCommand(newSaveLastCmd(d))
	return saveCmd
}

func newSaveLastCmd(d execDeps) *cobra.Command {
	var (
		name        string
		shell       string
		historyFile string
	)

	lastCmd := &cobra.Command{
		Use:   "last",
		Short: "Save the most recent command from shell history automatically",
		Args:  cobra.NoArgs,
		RunE: func(cmd *cobra.Command, args []string) error {
			settings, err := config.LoadSettings()
			if err != nil {
				return err
			}

			targetShell := strings.TrimSpace(shell)
			if targetShell == "" {
				targetShell = settings.Shell
			}

			sc, err := d.readLastShellCmd(history.Options{
				Shell:       targetShell,
				HistoryFile: historyFile,
			})
			if err != nil {
				return err
			}

			return saveRawCommand(cmd.OutOrStdout(), sc.Command, name)
		},
	}

	lastCmd.Flags().StringVarP(&name, "name", "n", "", "optional display name for the saved command")
	lastCmd.Flags().StringVar(&shell, "shell", "", "override shell history format (fish, zsh, bash)")
	lastCmd.Flags().StringVar(&historyFile, "history-file", "", "override shell history file path")

	return lastCmd
}

func saveRawCommand(out io.Writer, rawCommand, customName string) error {
	raw := strings.TrimSpace(rawCommand)
	if raw == "" {
		return errors.New("command must not be empty")
	}

	s, err := store.NewDefault()
	if err != nil {
		return err
	}

	cf, err := s.Load()
	if err != nil {
		return err
	}

	trimmedName := strings.TrimSpace(customName)
	var id, displayName string
	if trimmedName != "" {
		baseID := store.SlugifyID(trimmedName)
		if baseID == "" {
			baseID = store.DeriveName(raw)
		}
		id = store.UniqueID(baseID, cf.Commands)
		displayName = trimmedName
	} else {
		baseName := store.DeriveName(raw)
		id = store.UniqueID(baseName, cf.Commands)
		displayName = id
	}

	newCmd := store.Command{
		ID:       id,
		Name:     displayName,
		Template: template.EscapeLiteral(raw),
	}

	cf.Commands = append(cf.Commands, newCmd)
	if err := s.Save(cf); err != nil {
		return err
	}

	if newCmd.Name == newCmd.ID {
		_, _ = fmt.Fprintf(out, "Saved %q\n", newCmd.Name)
	} else {
		_, _ = fmt.Fprintf(out, "Saved %q (%s)\n", newCmd.Name, newCmd.ID)
	}
	writeCommandEcho(out, raw)
	return nil
}
