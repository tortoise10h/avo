package config

import (
	"bytes"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"strconv"
	"strings"
)

const (
	// ConfigFileName is the filename for avo runtime settings under Dir().
	ConfigFileName = "config.json"

	// EnvShell overrides the configured shell (e.g. "fish", "zsh", "bash").
	EnvShell = "AVO_SHELL"
	// EnvShellInteractive overrides whether the shell runs with -i ("true"/"false").
	EnvShellInteractive = "AVO_SHELL_INTERACTIVE"
)

// Settings holds user-configurable runtime preferences loaded from config.json.
type Settings struct {
	// Shell is the shell name or executable path used to execute commands
	// (supported: fish, zsh, bash, sh). Empty means auto-detect from $SHELL.
	Shell string `json:"shell,omitempty"`

	// Interactive controls whether the shell is invoked with -i so user aliases
	// and shell functions are available. Defaults to true when omitted; set to
	// false to opt out if interactive shell startup is slow.
	Interactive *bool `json:"interactive,omitempty"`
}

// DefaultSettings returns the default runtime settings (auto-detected shell,
// interactive mode enabled).
func DefaultSettings() Settings {
	interactive := true
	return Settings{
		Interactive: &interactive,
	}
}

// IsInteractive reports whether interactive shell mode (-i) is enabled.
func (s Settings) IsInteractive() bool {
	if s.Interactive == nil {
		return true
	}
	return *s.Interactive
}

// Validate checks that any configured values in Settings are valid.
func (s Settings) Validate() error {
	if sh := strings.TrimSpace(s.Shell); sh != "" {
		if !IsSupportedShell(sh) {
			return fmt.Errorf("unsupported shell %q (supported: fish, zsh, bash, sh)", sh)
		}
	}
	return nil
}

// IsSupportedShell reports whether shell (a name or executable path) refers to
// one of avo's supported shells: fish, zsh, bash, or sh.
func IsSupportedShell(shell string) bool {
	base := NormalizeShellName(shell)
	switch base {
	case "fish", "zsh", "bash", "sh":
		return true
	default:
		return false
	}
}

// NormalizeShellName extracts the lowercase base executable name from a shell
// name or path (e.g. "/opt/homebrew/bin/fish" -> "fish").
func NormalizeShellName(shell string) string {
	trimmed := strings.TrimSpace(shell)
	if trimmed == "" {
		return ""
	}
	base := strings.ToLower(filepath.Base(trimmed))
	return strings.TrimSuffix(base, ".exe")
}

// ConfigPath returns the full path to avo's config.json file.
func ConfigPath() (string, error) {
	dir, err := Dir()
	if err != nil {
		return "", err
	}
	return filepath.Join(dir, ConfigFileName), nil
}

// LoadSettings loads runtime settings from ConfigPath(), falling back to
// defaults when config.json does not exist, then applies environment overrides.
func LoadSettings() (Settings, error) {
	path, err := ConfigPath()
	if err != nil {
		return Settings{}, err
	}
	return LoadSettingsFrom(path)
}

// LoadSettingsFrom loads runtime settings from path (if present) and applies
// AVO_SHELL and AVO_SHELL_INTERACTIVE environment overrides.
func LoadSettingsFrom(path string) (Settings, error) {
	settings := DefaultSettings()

	data, err := os.ReadFile(path)
	if err != nil {
		if !errors.Is(err, os.ErrNotExist) {
			return Settings{}, fmt.Errorf("read config %q: %w", path, err)
		}
	} else if len(bytes.TrimSpace(data)) > 0 {
		var fileCfg Settings
		dec := json.NewDecoder(bytes.NewReader(data))
		dec.DisallowUnknownFields()
		if err := dec.Decode(&fileCfg); err != nil {
			return Settings{}, fmt.Errorf("decode config %q: %w", path, err)
		}
		if err := dec.Decode(&struct{}{}); err != io.EOF {
			if err == nil {
				return Settings{}, fmt.Errorf("decode config %q: unexpected trailing JSON content", path)
			}
			return Settings{}, fmt.Errorf("decode config %q: unexpected trailing content: %w", path, err)
		}
		settings.Shell = strings.TrimSpace(fileCfg.Shell)
		if fileCfg.Interactive != nil {
			v := *fileCfg.Interactive
			settings.Interactive = &v
		}
	}

	if envShell := strings.TrimSpace(os.Getenv(EnvShell)); envShell != "" {
		settings.Shell = envShell
	}

	if envInteractive := strings.TrimSpace(os.Getenv(EnvShellInteractive)); envInteractive != "" {
		v, err := strconv.ParseBool(envInteractive)
		if err != nil {
			return Settings{}, fmt.Errorf("parse %s=%q: must be a boolean (true/false)", EnvShellInteractive, envInteractive)
		}
		settings.Interactive = &v
	}

	if err := settings.Validate(); err != nil {
		return Settings{}, err
	}

	return settings, nil
}
