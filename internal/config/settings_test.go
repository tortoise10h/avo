package config

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestLoadSettingsDefaultsWhenMissing(t *testing.T) {
	dir := t.TempDir()
	t.Setenv(EnvConfigDir, dir)
	t.Setenv(EnvShell, "")
	t.Setenv(EnvShellInteractive, "")

	path, err := ConfigPath()
	if err != nil {
		t.Fatalf("ConfigPath() error = %v", err)
	}
	if want := filepath.Join(dir, ConfigFileName); path != want {
		t.Fatalf("ConfigPath() = %q, want %q", path, want)
	}

	got, err := LoadSettings()
	if err != nil {
		t.Fatalf("LoadSettings() error = %v", err)
	}
	if got.Shell != "" {
		t.Fatalf("Shell = %q, want empty default", got.Shell)
	}
	if !got.IsInteractive() {
		t.Fatal("IsInteractive() = false, want true by default")
	}
}

func TestLoadSettingsFromFileAndEnvOverrides(t *testing.T) {
	t.Run("loads shell and interactive=false from config.json", func(t *testing.T) {
		dir := t.TempDir()
		t.Setenv(EnvConfigDir, dir)
		t.Setenv(EnvShell, "")
		t.Setenv(EnvShellInteractive, "")

		cfgPath := filepath.Join(dir, ConfigFileName)
		if err := os.WriteFile(cfgPath, []byte(`{"shell": "/opt/homebrew/bin/fish", "interactive": false}`), 0o600); err != nil {
			t.Fatalf("WriteFile() error = %v", err)
		}

		got, err := LoadSettings()
		if err != nil {
			t.Fatalf("LoadSettings() error = %v", err)
		}
		if got.Shell != "/opt/homebrew/bin/fish" {
			t.Fatalf("Shell = %q, want %q", got.Shell, "/opt/homebrew/bin/fish")
		}
		if got.IsInteractive() {
			t.Fatal("IsInteractive() = true, want false")
		}
	})

	t.Run("env vars override config.json", func(t *testing.T) {
		dir := t.TempDir()
		t.Setenv(EnvConfigDir, dir)
		t.Setenv(EnvShell, "zsh")
		t.Setenv(EnvShellInteractive, "true")

		cfgPath := filepath.Join(dir, ConfigFileName)
		if err := os.WriteFile(cfgPath, []byte(`{"shell": "bash", "interactive": false}`), 0o600); err != nil {
			t.Fatalf("WriteFile() error = %v", err)
		}

		got, err := LoadSettings()
		if err != nil {
			t.Fatalf("LoadSettings() error = %v", err)
		}
		if got.Shell != "zsh" {
			t.Fatalf("Shell = %q, want %q", got.Shell, "zsh")
		}
		if !got.IsInteractive() {
			t.Fatal("IsInteractive() = false, want true via AVO_SHELL_INTERACTIVE")
		}
	})
}

func TestLoadSettingsValidationErrors(t *testing.T) {
	cases := []struct {
		name           string
		fileContent    string
		envShell       string
		envInteractive string
		wantErrSubstr  string
	}{
		{
			name:          "unknown JSON field rejected",
			fileContent:   `{"shell": "zsh", "interative": false}`,
			wantErrSubstr: "unknown field",
		},
		{
			name:          "trailing JSON rejected",
			fileContent:   `{"shell": "zsh"} {"extra": 1}`,
			wantErrSubstr: "trailing",
		},
		{
			name:          "unsupported shell in file rejected",
			fileContent:   `{"shell": "powershell"}`,
			wantErrSubstr: "unsupported shell",
		},
		{
			name:          "unsupported shell in env rejected",
			envShell:      "zhs",
			wantErrSubstr: "unsupported shell",
		},
		{
			name:           "invalid bool in env rejected",
			envInteractive: "maybe",
			wantErrSubstr:  EnvShellInteractive,
		},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			dir := t.TempDir()
			t.Setenv(EnvConfigDir, dir)
			t.Setenv(EnvShell, tc.envShell)
			t.Setenv(EnvShellInteractive, tc.envInteractive)

			if tc.fileContent != "" {
				if err := os.WriteFile(filepath.Join(dir, ConfigFileName), []byte(tc.fileContent), 0o600); err != nil {
					t.Fatalf("WriteFile() error = %v", err)
				}
			}

			_, err := LoadSettings()
			if err == nil {
				t.Fatalf("LoadSettings() = nil, want error containing %q", tc.wantErrSubstr)
			}
			if !strings.Contains(err.Error(), tc.wantErrSubstr) {
				t.Fatalf("LoadSettings() error = %q, want substring %q", err.Error(), tc.wantErrSubstr)
			}
		})
	}
}
