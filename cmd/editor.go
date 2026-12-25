package cmd

import (
	"errors"
	"fmt"
	"io"
	"strings"

	"github.com/spf13/cobra"

	"github.com/tortoise10h/avo/internal/store"
	"github.com/tortoise10h/avo/internal/ui"
)

func newNewCmd(d execDeps) *cobra.Command {
	return &cobra.Command{
		Use:   "new",
		Short: "Create a new parameterized command interactively",
		Args:  cobra.NoArgs,
		RunE: func(cmd *cobra.Command, args []string) error {
			res, err := d.runNewTUI()
			if err != nil {
				return err
			}
			if res.Cancelled {
				return nil
			}
			return createSavedCommand(cmd.OutOrStdout(), res.Command)
		},
	}
}

func newEditCmd(d execDeps) *cobra.Command {
	return &cobra.Command{
		Use:   "edit <command>",
		Short: "Edit an existing command by id or query (or press ctrl+o in 'avo')",
		Args:  cobra.ExactArgs(1),
		RunE: func(cmd *cobra.Command, args []string) error {
			query := strings.TrimSpace(args[0])
			if query == "" {
				return errors.New("command id or query must not be empty")
			}

			s, err := store.NewDefault()
			if err != nil {
				return err
			}
			cmds, err := s.List()
			if err != nil {
				return err
			}
			if len(cmds) == 0 {
				return errors.New("no saved commands yet — run 'avo new' or 'avo save' first")
			}

			target, err := resolveEditTarget(cmds, query)
			if err != nil {
				return err
			}

			res, err := d.runEditTUI(target)
			if err != nil {
				return err
			}
			if res.Cancelled {
				return nil
			}

			return updateSavedCommand(cmd.OutOrStdout(), s, res.Command)
		},
	}
}

func resolveEditTarget(cmds []store.Command, query string) (store.Command, error) {
	if target, ok := matchCommandExact(cmds, query); ok {
		return target, nil
	}

	matches := ui.FilterCommands(cmds, query)
	switch len(matches) {
	case 0:
		return store.Command{}, fmt.Errorf("%w: %q", store.ErrCommandNotFound, query)
	case 1:
		return matches[0].Command, nil
	default:
		ids := make([]string, 0, min(len(matches), 5))
		for i := 0; i < len(matches) && i < 5; i++ {
			ids = append(ids, matches[i].Command.ID)
		}
		suffix := strings.Join(ids, ", ")
		if len(matches) > 5 {
			suffix += ", ..."
		}
		return store.Command{}, fmt.Errorf("multiple commands match %q (%s) — specify an exact id or press ctrl+o in 'avo'", query, suffix)
	}
}

func createSavedCommand(out io.Writer, draft store.Command) error {
	s, err := store.NewDefault()
	if err != nil {
		return err
	}
	cf, err := s.Load()
	if err != nil {
		return err
	}

	baseID := store.SlugifyID(draft.Name)
	if baseID == "" {
		baseID = store.DeriveName(draft.Template)
	}
	draft.ID = store.UniqueID(baseID, cf.Commands)

	cf.Commands = append(cf.Commands, draft)
	if err := s.Save(cf); err != nil {
		return err
	}

	writeSavedCommandSummary(out, "Created", draft)
	return nil
}

func updateSavedCommand(out io.Writer, s *store.Store, updated store.Command) error {
	if _, err := s.Upsert(updated); err != nil {
		return err
	}
	writeSavedCommandSummary(out, "Updated", updated)
	return nil
}

func writeSavedCommandSummary(out io.Writer, verb string, cmd store.Command) {
	if cmd.Name == cmd.ID {
		_, _ = fmt.Fprintf(out, "%s %q\n", verb, cmd.Name)
	} else {
		_, _ = fmt.Fprintf(out, "%s %q (%s)\n", verb, cmd.Name, cmd.ID)
	}
	writeCommandEcho(out, cmd.Template)
}

func matchCommandExact(cmds []store.Command, query string) (store.Command, bool) {
	for _, c := range cmds {
		if c.ID == query {
			return c, true
		}
	}
	for _, c := range cmds {
		if strings.EqualFold(c.ID, query) {
			return c, true
		}
	}
	var matched store.Command
	nameHits := 0
	for _, c := range cmds {
		if strings.EqualFold(c.Name, query) {
			matched = c
			nameHits++
		}
	}
	if nameHits == 1 {
		return matched, true
	}
	return store.Command{}, false
}
