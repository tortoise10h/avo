package config

import (
	"fmt"
	"os"
	"path/filepath"
	"strings"
)

const (
	// EnvConfigDir overrides the avo configuration directory directly.
	EnvConfigDir = "AVO_CONFIG_DIR"
	// EnvXDGConfigHome is the standard XDG base config directory variable.
	EnvXDGConfigHome = "XDG_CONFIG_HOME"

	// AppDirName is the directory name created under the config root.
	AppDirName = "avo"
	// CommandsFileName is the filename for saved commands JSON storage.
	CommandsFileName = "commands.json"
	// HistoryFileName is the filename for avo execution history JSON storage.
	HistoryFileName = "history.json"
)

// Dir resolves the avo configuration directory using the following precedence:
//  1. $AVO_CONFIG_DIR (if set and non-empty)
//  2. $XDG_CONFIG_HOME/avo (if XDG_CONFIG_HOME is set and non-empty)
//  3. ~/.config/avo
func Dir() (string, error) {
	if custom := strings.TrimSpace(os.Getenv(EnvConfigDir)); custom != "" {
		expanded, err := expandTilde(custom)
		if err != nil {
			return "", fmt.Errorf("resolve %s: %w", EnvConfigDir, err)
		}
		return filepath.Clean(expanded), nil
	}

	if xdg := strings.TrimSpace(os.Getenv(EnvXDGConfigHome)); xdg != "" {
		expanded, err := expandTilde(xdg)
		if err != nil {
			return "", fmt.Errorf("resolve %s: %w", EnvXDGConfigHome, err)
		}
		return filepath.Join(filepath.Clean(expanded), AppDirName), nil
	}

	home, err := os.UserHomeDir()
	if err != nil {
		return "", fmt.Errorf("resolve user home directory: %w", err)
	}
	if strings.TrimSpace(home) == "" {
		return "", fmt.Errorf("resolve user home directory: empty home path")
	}

	return filepath.Join(home, ".config", AppDirName), nil
}

// CommandsPath returns the full path to avo's commands.json file.
func CommandsPath() (string, error) {
	dir, err := Dir()
	if err != nil {
		return "", err
	}
	return filepath.Join(dir, CommandsFileName), nil
}

// HistoryPath returns the full path to avo's history.json file.
func HistoryPath() (string, error) {
	dir, err := Dir()
	if err != nil {
		return "", err
	}
	return filepath.Join(dir, HistoryFileName), nil
}

func expandTilde(path string) (string, error) {
	if path == "~" {
		home, err := os.UserHomeDir()
		if err != nil {
			return "", err
		}
		return home, nil
	}
	if strings.HasPrefix(path, "~/") || strings.HasPrefix(path, `~\`) {
		home, err := os.UserHomeDir()
		if err != nil {
			return "", err
		}
		return filepath.Join(home, path[2:]), nil
	}
	return path, nil
}
