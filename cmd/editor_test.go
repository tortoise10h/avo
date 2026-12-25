package cmd

import (
	"bytes"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/tortoise10h/avo/internal/config"
	"github.com/tortoise10h/avo/internal/store"
	"github.com/tortoise10h/avo/internal/ui"
)

func TestExecuteNewCommand(t *testing.T) {
	t.Run("creates parameterized command and disambiguates duplicate IDs", func(t *testing.T) {
		cfgDir := t.TempDir()
		t.Setenv(config.EnvConfigDir, cfgDir)

		s := store.New(filepath.Join(cfgDir, config.CommandsFileName))
		if _, err := s.Upsert(store.Command{
			ID:       "mysql-docker",
			Name:     "Existing MySQL",
			Template: "echo existing",
		}); err != nil {
			t.Fatalf("seed Upsert() error = %v", err)
		}

		draft := store.Command{
			Name:        "MySQL Docker",
			Description: "Run local MySQL",
			Tags:        []string{"docker", "db"},
			Template:    "docker run --name {name} {detached} mysql:{tag}",
			Confirm:     true,
			Params: []store.Param{
				{Key: "name", Type: store.ParamTypeText, Default: store.StringDefault("mysql")},
				{Key: "detached", Type: store.ParamTypeBoolean, Flag: "-d", Default: store.BoolDefault(true)},
				{Key: "tag", Type: store.ParamTypeSelect, Options: []string{"8.4", "8.0"}, Default: store.StringDefault("8.4")},
			},
		}

		var out, errOut bytes.Buffer
		d := defaultDeps()
		d.runNewTUI = func() (ui.EditorResult, error) {
			return ui.EditorResult{Command: draft, IsNew: true}, nil
		}

		code := executeWithAllDeps([]string{"new"}, &out, &errOut, d)
		if code != 0 {
			t.Fatalf("exit code = %d, want 0 (stderr=%q)", code, errOut.String())
		}
		if errOut.Len() != 0 {
			t.Fatalf("unexpected stderr: %q", errOut.String())
		}
		if !strings.Contains(out.String(), `Created "MySQL Docker" (mysql-docker-2)`) {
			t.Fatalf("unexpected stdout: %q", out.String())
		}

		saved, err := s.Get("mysql-docker-2")
		if err != nil {
			t.Fatalf("s.Get(mysql-docker-2) error = %v", err)
		}
		if saved.Name != "MySQL Docker" || !saved.Confirm || len(saved.Params) != 3 {
			t.Fatalf("unexpected saved command: %+v", saved)
		}
	})

	t.Run("cancelled new exits silently without creating commands.json", func(t *testing.T) {
		cfgDir := t.TempDir()
		t.Setenv(config.EnvConfigDir, cfgDir)

		var out, errOut bytes.Buffer
		d := defaultDeps()
		d.runNewTUI = func() (ui.EditorResult, error) {
			return ui.EditorResult{IsNew: true, Cancelled: true}, nil
		}

		code := executeWithAllDeps([]string{"new"}, &out, &errOut, d)
		if code != 0 {
			t.Fatalf("exit code = %d, want 0", code)
		}
		if out.Len() != 0 || errOut.Len() != 0 {
			t.Fatalf("expected silent cancel, got stdout=%q stderr=%q", out.String(), errOut.String())
		}

		exists, err := store.New(filepath.Join(cfgDir, config.CommandsFileName)).Exists()
		if err != nil {
			t.Fatalf("Exists() error = %v", err)
		}
		if exists {
			t.Fatal("cancelled new must not create commands.json")
		}
	})
}

func TestExecuteEditCommand(t *testing.T) {
	seedStore := func(t *testing.T, cfgDir string) (*store.Store, time.Time) {
		t.Helper()
		ranAt := time.Date(2026, 12, 18, 12, 0, 0, 0, time.UTC)
		s := store.New(filepath.Join(cfgDir, config.CommandsFileName))
		cf := store.NewCommandFile(
			store.Command{
				ID:        "mysql-docker",
				Name:      "MySQL Docker",
				Template:  "docker run mysql:{tag}",
				Params:    []store.Param{{Key: "tag", Type: store.ParamTypeText, Default: store.StringDefault("8.4")}},
				LastRunAt: ranAt,
			},
			store.Command{
				ID:       "postgres-docker",
				Name:     "Postgres Docker",
				Template: "docker run postgres:{tag}",
				Params:   []store.Param{{Key: "tag", Type: store.ParamTypeText, Default: store.StringDefault("16")}},
			},
		)
		if err := s.Save(cf); err != nil {
			t.Fatalf("seed Save() error = %v", err)
		}
		return s, ranAt
	}

	t.Run("requires a command argument", func(t *testing.T) {
		cfgDir := t.TempDir()
		t.Setenv(config.EnvConfigDir, cfgDir)
		seedStore(t, cfgDir)

		var out, errOut bytes.Buffer
		code := executeWithAllDeps([]string{"edit"}, &out, &errOut, defaultDeps())
		if code == 0 {
			t.Fatal("expected non-zero exit code when 'avo edit' is called with no arguments")
		}
		if errOut.Len() == 0 {
			t.Fatal("expected usage/arg error on stderr")
		}
	})

	t.Run("exact id opens direct editor and updates command in place preserving metadata", func(t *testing.T) {
		cfgDir := t.TempDir()
		t.Setenv(config.EnvConfigDir, cfgDir)
		s, ranAt := seedStore(t, cfgDir)

		directCalled := false
		var out, errOut bytes.Buffer
		d := defaultDeps()
		d.runEditTUI = func(target store.Command) (ui.EditorResult, error) {
			directCalled = true
			if target.ID != "mysql-docker" {
				t.Fatalf("target.ID = %q, want mysql-docker", target.ID)
			}
			target.Name = "MySQL Dev"
			target.Confirm = true
			return ui.EditorResult{Command: target}, nil
		}

		code := executeWithAllDeps([]string{"edit", "mysql-docker"}, &out, &errOut, d)
		if code != 0 || !directCalled {
			t.Fatalf("code=%d directCalled=%v stderr=%q", code, directCalled, errOut.String())
		}
		if !strings.Contains(out.String(), `Updated "MySQL Dev" (mysql-docker)`) {
			t.Fatalf("unexpected stdout: %q", out.String())
		}

		cmds, err := s.List()
		if err != nil {
			t.Fatalf("s.List() error = %v", err)
		}
		if len(cmds) != 2 || cmds[0].ID != "mysql-docker" || cmds[0].Name != "MySQL Dev" || !cmds[0].Confirm || !cmds[0].LastRunAt.Equal(ranAt) {
			t.Fatalf("unexpected updated commands: %+v", cmds)
		}
	})

	t.Run("unique fuzzy query opens direct editor; ambiguous query returns helpful error", func(t *testing.T) {
		cfgDir := t.TempDir()
		t.Setenv(config.EnvConfigDir, cfgDir)
		seedStore(t, cfgDir)

		// Unique fuzzy match ("mysql") -> direct editor.
		var out, errOut bytes.Buffer
		d := defaultDeps()
		var gotTarget string
		d.runEditTUI = func(target store.Command) (ui.EditorResult, error) {
			gotTarget = target.ID
			return ui.EditorResult{Cancelled: true}, nil
		}
		code := executeWithAllDeps([]string{"edit", "mysql"}, &out, &errOut, d)
		if code != 0 || gotTarget != "mysql-docker" {
			t.Fatalf("unique fuzzy query: code=%d gotTarget=%q stderr=%q", code, gotTarget, errOut.String())
		}

		// Ambiguous query ("docker" matches both) -> clean error listing matches & ctrl+o hint.
		out.Reset()
		errOut.Reset()
		code = executeWithAllDeps([]string{"edit", "docker"}, &out, &errOut, d)
		if code != 1 {
			t.Fatalf("ambiguous query exit code = %d, want 1", code)
		}
		if !strings.Contains(errOut.String(), "multiple commands match") || !strings.Contains(errOut.String(), "ctrl+o") {
			t.Fatalf("stderr = %q, want ambiguous match message with ctrl+o hint", errOut.String())
		}
	})

	t.Run("unknown command query returns not found error", func(t *testing.T) {
		cfgDir := t.TempDir()
		t.Setenv(config.EnvConfigDir, cfgDir)
		seedStore(t, cfgDir)

		var out, errOut bytes.Buffer
		code := executeWithAllDeps([]string{"edit", "nonexistent"}, &out, &errOut, defaultDeps())
		if code != 1 {
			t.Fatalf("exit code = %d, want 1", code)
		}
		if !strings.Contains(errOut.String(), "command not found") {
			t.Fatalf("stderr = %q, want command not found", errOut.String())
		}
	})

	t.Run("empty store returns helpful error", func(t *testing.T) {
		cfgDir := t.TempDir()
		t.Setenv(config.EnvConfigDir, cfgDir)

		var out, errOut bytes.Buffer
		code := executeWithAllDeps([]string{"edit", "anything"}, &out, &errOut, defaultDeps())
		if code != 1 {
			t.Fatalf("exit code = %d, want 1", code)
		}
		if !strings.Contains(errOut.String(), "no saved commands yet") {
			t.Fatalf("stderr = %q, want helpful empty store message", errOut.String())
		}
	})
}
