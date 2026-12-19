package cmd

import (
	"bytes"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/tortoise10h/avo/internal/config"
	"github.com/tortoise10h/avo/internal/history"
	"github.com/tortoise10h/avo/internal/store"
	"github.com/tortoise10h/avo/internal/template"
	"github.com/tortoise10h/avo/internal/ui"
)

func TestExecuteSaveInteractive(t *testing.T) {
	t.Run("saves pasted command with auto-derived name", func(t *testing.T) {
		cfgDir := t.TempDir()
		t.Setenv(config.EnvConfigDir, cfgDir)

		rawCmd := `docker run --name mysql -e MYSQL_ROOT_PASSWORD="${DB_PASS}" -d -p 3306:3306 mysql:8.4`
		var out, errOut bytes.Buffer

		d := defaultDeps()
		d.runSaveTUI = func() (ui.SaveResult, error) {
			return ui.SaveResult{Command: rawCmd}, nil
		}

		code := executeWithAllDeps([]string{"save"}, &out, &errOut, d)
		if code != 0 {
			t.Fatalf("exit code = %d, want 0 (stderr=%q)", code, errOut.String())
		}
		if errOut.Len() != 0 {
			t.Fatalf("unexpected stderr: %q", errOut.String())
		}
		wantOut := "Saved \"docker-run\"\n$ " + rawCmd + "\n"
		if out.String() != wantOut {
			t.Fatalf("stdout = %q, want %q", out.String(), wantOut)
		}

		s := store.New(filepath.Join(cfgDir, config.CommandsFileName))
		saved, err := s.Get("docker-run")
		if err != nil {
			t.Fatalf("s.Get(docker-run) error = %v", err)
		}
		if saved.Name != "docker-run" {
			t.Fatalf("saved.Name = %q, want docker-run", saved.Name)
		}

		// Verify escaped template renders back to the exact original raw command.
		rendered, err := template.RenderStrict(saved, template.NewInput(saved))
		if err != nil {
			t.Fatalf("RenderStrict() error = %v", err)
		}
		if rendered.Command != rawCmd {
			t.Fatalf("rendered = %q, want %q", rendered.Command, rawCmd)
		}
	})

	t.Run("saves with custom name and disambiguates duplicate IDs without overwriting", func(t *testing.T) {
		cfgDir := t.TempDir()
		t.Setenv(config.EnvConfigDir, cfgDir)

		s := store.New(filepath.Join(cfgDir, config.CommandsFileName))
		if _, err := s.Upsert(store.Command{
			ID:       "trigger-staging-job",
			Name:     "Existing Job",
			Template: "echo existing",
		}); err != nil {
			t.Fatalf("seed Upsert() error = %v", err)
		}

		var out, errOut bytes.Buffer
		d := defaultDeps()
		d.runSaveTUI = func() (ui.SaveResult, error) {
			return ui.SaveResult{
				Command: `curl -s -X POST https://api.staging.io/v1/jobs`,
				Name:    "Trigger Staging Job",
			}, nil
		}

		code := executeWithAllDeps([]string{"save"}, &out, &errOut, d)
		if code != 0 {
			t.Fatalf("exit code = %d, want 0 (stderr=%q)", code, errOut.String())
		}
		if !strings.Contains(out.String(), `Saved "Trigger Staging Job" (trigger-staging-job-2)`) {
			t.Fatalf("unexpected stdout: %q", out.String())
		}

		cmds, err := s.List()
		if err != nil {
			t.Fatalf("s.List() error = %v", err)
		}
		if len(cmds) != 2 {
			t.Fatalf("len(cmds) = %d, want 2 (existing command must not be overwritten)", len(cmds))
		}
		if cmds[0].ID != "trigger-staging-job" || cmds[0].Template != "echo existing" {
			t.Fatalf("existing command was modified: %+v", cmds[0])
		}
		if cmds[1].ID != "trigger-staging-job-2" || cmds[1].Name != "Trigger Staging Job" {
			t.Fatalf("new command = %+v, unexpected id/name", cmds[1])
		}
	})

	t.Run("cancelled exits silently without writing commands.json", func(t *testing.T) {
		cfgDir := t.TempDir()
		t.Setenv(config.EnvConfigDir, cfgDir)

		var out, errOut bytes.Buffer
		d := defaultDeps()
		d.runSaveTUI = func() (ui.SaveResult, error) {
			return ui.SaveResult{Cancelled: true}, nil
		}

		code := executeWithAllDeps([]string{"save"}, &out, &errOut, d)
		if code != 0 {
			t.Fatalf("exit code = %d, want 0", code)
		}
		if out.Len() != 0 || errOut.Len() != 0 {
			t.Fatalf("expected silent cancel, got stdout=%q stderr=%q", out.String(), errOut.String())
		}

		s := store.New(filepath.Join(cfgDir, config.CommandsFileName))
		exists, err := s.Exists()
		if err != nil {
			t.Fatalf("Exists() error = %v", err)
		}
		if exists {
			t.Fatal("cancelled save should not create commands.json")
		}
	})

	t.Run("rejects unexpected positional arguments", func(t *testing.T) {
		cfgDir := t.TempDir()
		t.Setenv(config.EnvConfigDir, cfgDir)

		var out, errOut bytes.Buffer
		code := executeWithAllDeps([]string{"save", "echo hello"}, &out, &errOut, defaultDeps())
		if code == 0 {
			t.Fatal("expected non-zero exit code for unexpected positional argument")
		}
		if errOut.Len() == 0 {
			t.Fatal("expected error output for unexpected positional argument")
		}
	})
}

func TestExecuteSaveLastReadsShellHistoryAndSavesAutomatically(t *testing.T) {
	t.Run("reads real zsh history file and skips trailing avo save last", func(t *testing.T) {
		cfgDir := t.TempDir()
		t.Setenv(config.EnvConfigDir, cfgDir)
		t.Setenv(config.EnvShell, "")

		histPath := filepath.Join(t.TempDir(), ".zsh_history")
		histContent := strings.Join([]string{
			`: 1700000001:0;git status`,
			`: 1700000002:0;curl -s -H "Authorization: Bearer $API_TOKEN" -X POST https://api.staging.io/v1/jobs -d '{"env":"staging"}'`,
			`: 1700000003:0;avo save last`,
			"",
		}, "\n")
		if err := os.WriteFile(histPath, []byte(histContent), 0o600); err != nil {
			t.Fatalf("WriteFile(zsh_history) error = %v", err)
		}

		var out, errOut bytes.Buffer
		d := defaultDeps()
		d.runSaveTUI = func() (ui.SaveResult, error) {
			t.Fatal("runSaveTUI must not be called for `avo save last`")
			return ui.SaveResult{}, nil
		}

		code := executeWithAllDeps(
			[]string{"save", "last", "--shell", "zsh", "--history-file", histPath},
			&out,
			&errOut,
			d,
		)
		if code != 0 {
			t.Fatalf("exit code = %d, want 0 (stderr=%q)", code, errOut.String())
		}

		wantCmd := `curl -s -H "Authorization: Bearer $API_TOKEN" -X POST https://api.staging.io/v1/jobs -d '{"env":"staging"}'`
		wantOut := "Saved \"curl\"\n$ " + wantCmd + "\n"
		if out.String() != wantOut {
			t.Fatalf("stdout = %q, want %q", out.String(), wantOut)
		}

		s := store.New(filepath.Join(cfgDir, config.CommandsFileName))
		saved, err := s.Get("curl")
		if err != nil {
			t.Fatalf("s.Get(curl) error = %v", err)
		}
		if saved.Template != wantCmd {
			t.Fatalf("saved.Template = %q, want %q", saved.Template, wantCmd)
		}

		// Saving again with another curl command auto-disambiguates to curl-2.
		out.Reset()
		errOut.Reset()
		code = executeWithAllDeps(
			[]string{"save", "last", "--shell", "zsh", "--history-file", histPath},
			&out,
			&errOut,
			d,
		)
		if code != 0 {
			t.Fatalf("second save last exit code = %d, want 0 (stderr=%q)", code, errOut.String())
		}
		if !strings.Contains(out.String(), `Saved "curl-2"`) {
			t.Fatalf("second save last stdout = %q, want curl-2", out.String())
		}
	})

	t.Run("supports custom --name flag and respects configured shell", func(t *testing.T) {
		cfgDir := t.TempDir()
		t.Setenv(config.EnvConfigDir, cfgDir)
		t.Setenv(config.EnvShell, "fish")

		var gotOpts history.Options
		d := defaultDeps()
		d.readLastShellCmd = func(opts history.Options) (history.ShellCommand, error) {
			gotOpts = opts
			return history.ShellCommand{
				Command: "kubectl logs -n prod deploy/api --tail=200",
				Shell:   "fish",
			}, nil
		}

		var out, errOut bytes.Buffer
		code := executeWithAllDeps([]string{"save", "last", "-n", "Prod API Logs"}, &out, &errOut, d)
		if code != 0 {
			t.Fatalf("exit code = %d, want 0 (stderr=%q)", code, errOut.String())
		}
		if gotOpts.Shell != "fish" {
			t.Fatalf("readLastShellCmd received shell=%q, want fish", gotOpts.Shell)
		}
		if !strings.Contains(out.String(), `Saved "Prod API Logs" (prod-api-logs)`) {
			t.Fatalf("stdout = %q, want custom name confirmation", out.String())
		}

		s := store.New(filepath.Join(cfgDir, config.CommandsFileName))
		saved, err := s.Get("prod-api-logs")
		if err != nil {
			t.Fatalf("s.Get(prod-api-logs) error = %v", err)
		}
		if saved.Name != "Prod API Logs" || saved.Template != "kubectl logs -n prod deploy/api --tail=200" {
			t.Fatalf("unexpected saved command: %+v", saved)
		}
	})

	t.Run("returns helpful error when history file is missing or empty", func(t *testing.T) {
		cfgDir := t.TempDir()
		t.Setenv(config.EnvConfigDir, cfgDir)

		missingPath := filepath.Join(t.TempDir(), "does-not-exist")
		var out, errOut bytes.Buffer
		code := executeWithAllDeps(
			[]string{"save", "last", "--shell", "bash", "--history-file", missingPath},
			&out,
			&errOut,
			defaultDeps(),
		)
		if code != 1 {
			t.Fatalf("exit code = %d, want 1", code)
		}
		if !strings.Contains(errOut.String(), "shell history file not found") {
			t.Fatalf("stderr = %q, want history not found error", errOut.String())
		}
	})
}
