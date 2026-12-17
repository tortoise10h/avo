package config

import (
	"path/filepath"
	"testing"
)

func TestDirAndCommandsPathPrecedence(t *testing.T) {
	home := t.TempDir()
	xdg := filepath.Join(t.TempDir(), "xdg-config")
	custom := filepath.Join(t.TempDir(), "custom-avo")

	t.Run("default falls back to ~/.config/avo", func(t *testing.T) {
		t.Setenv("HOME", home)
		t.Setenv(EnvXDGConfigHome, "")
		t.Setenv(EnvConfigDir, "")

		dir, err := Dir()
		if err != nil {
			t.Fatalf("Dir() error: %v", err)
		}
		wantDir := filepath.Join(home, ".config", "avo")
		if dir != wantDir {
			t.Fatalf("Dir() = %q, want %q", dir, wantDir)
		}

		cmdPath, err := CommandsPath()
		if err != nil {
			t.Fatalf("CommandsPath() error: %v", err)
		}
		wantCmdPath := filepath.Join(wantDir, "commands.json")
		if cmdPath != wantCmdPath {
			t.Fatalf("CommandsPath() = %q, want %q", cmdPath, wantCmdPath)
		}

		histPath, err := HistoryPath()
		if err != nil {
			t.Fatalf("HistoryPath() error: %v", err)
		}
		wantHistPath := filepath.Join(wantDir, "history.json")
		if histPath != wantHistPath {
			t.Fatalf("HistoryPath() = %q, want %q", histPath, wantHistPath)
		}
	})

	t.Run("XDG_CONFIG_HOME overrides default home", func(t *testing.T) {
		t.Setenv("HOME", home)
		t.Setenv(EnvXDGConfigHome, xdg)
		t.Setenv(EnvConfigDir, "")

		dir, err := Dir()
		if err != nil {
			t.Fatalf("Dir() error: %v", err)
		}
		wantDir := filepath.Join(xdg, "avo")
		if dir != wantDir {
			t.Fatalf("Dir() = %q, want %q", dir, wantDir)
		}
	})

	t.Run("AVO_CONFIG_DIR overrides XDG_CONFIG_HOME", func(t *testing.T) {
		t.Setenv("HOME", home)
		t.Setenv(EnvXDGConfigHome, xdg)
		t.Setenv(EnvConfigDir, custom)

		dir, err := Dir()
		if err != nil {
			t.Fatalf("Dir() error: %v", err)
		}
		if dir != custom {
			t.Fatalf("Dir() = %q, want %q", dir, custom)
		}
	})

	t.Run("expands tilde in AVO_CONFIG_DIR and XDG_CONFIG_HOME", func(t *testing.T) {
		t.Setenv("HOME", home)
		t.Setenv(EnvXDGConfigHome, "~/.my-xdg")
		t.Setenv(EnvConfigDir, "")

		dir, err := Dir()
		if err != nil {
			t.Fatalf("Dir() error: %v", err)
		}
		wantXDG := filepath.Join(home, ".my-xdg", "avo")
		if dir != wantXDG {
			t.Fatalf("Dir() with tilde XDG = %q, want %q", dir, wantXDG)
		}

		t.Setenv(EnvConfigDir, "~/my-avo")
		dir, err = Dir()
		if err != nil {
			t.Fatalf("Dir() error: %v", err)
		}
		wantCustom := filepath.Join(home, "my-avo")
		if dir != wantCustom {
			t.Fatalf("Dir() with tilde AVO_CONFIG_DIR = %q, want %q", dir, wantCustom)
		}
	})
}
