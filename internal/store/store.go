package store

import (
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"time"

	"github.com/tortoise10h/avo/internal/config"
)

const (
	defaultDirPerm  os.FileMode = 0o755
	defaultFilePerm os.FileMode = 0o600
)

var (
	// ErrCommandNotFound is returned when a command ID does not exist in storage.
	ErrCommandNotFound = errors.New("command not found")
	// ErrInvalidPath is returned when the store path is empty or invalid.
	ErrInvalidPath = errors.New("store path must not be empty")
)

// Store manages safe read/write persistence for a commands.json file.
type Store struct {
	path string
}

// New creates a Store backed by the given commands.json file path.
func New(path string) *Store {
	return &Store{path: strings.TrimSpace(path)}
}

// NewDefault creates a Store at the default commands.json path (~/.config/avo/commands.json).
func NewDefault() (*Store, error) {
	path, err := config.CommandsPath()
	if err != nil {
		return nil, fmt.Errorf("resolve default commands path: %w", err)
	}
	return New(path), nil
}

// Path returns the configured file path of the store.
func (s *Store) Path() string {
	return s.path
}

// Exists reports whether the commands file currently exists on disk.
func (s *Store) Exists() (bool, error) {
	if err := s.validatePath(); err != nil {
		return false, err
	}

	info, err := os.Stat(s.path)
	if err != nil {
		if errors.Is(err, os.ErrNotExist) {
			return false, nil
		}
		return false, fmt.Errorf("stat commands file %q: %w", s.path, err)
	}
	if info.IsDir() {
		return false, fmt.Errorf("commands path %q is a directory", s.path)
	}
	return true, nil
}

// EnsureInit ensures parent directories exist and initializes an empty valid
// commands.json if the file does not yet exist. Existing files are untouched.
func (s *Store) EnsureInit() error {
	exists, err := s.Exists()
	if err != nil {
		return err
	}
	if exists {
		return nil
	}

	return s.Save(NewCommandFile())
}

// Load reads and strictly validates commands.json.
// If the file does not exist yet, Load auto-initializes it with an empty
// schema-valid CommandFile and returns it.
func (s *Store) Load() (CommandFile, error) {
	if err := s.validatePath(); err != nil {
		return CommandFile{}, err
	}

	data, err := os.ReadFile(s.path)
	if err != nil {
		if errors.Is(err, os.ErrNotExist) {
			empty := NewCommandFile()
			if saveErr := s.Save(empty); saveErr != nil {
				return CommandFile{}, fmt.Errorf("initialize commands file %q: %w", s.path, saveErr)
			}
			return empty, nil
		}
		return CommandFile{}, fmt.Errorf("read commands file %q: %w", s.path, err)
	}

	cf, err := UnmarshalCommandFile(data)
	if err != nil {
		return CommandFile{}, fmt.Errorf("load commands file %q: %w", s.path, err)
	}

	return cf, nil
}

// Save validates cf and writes it atomically to disk.
// Validation runs before touching the filesystem so invalid data never corrupts
// an existing commands.json.
func (s *Store) Save(cf CommandFile) error {
	if err := s.validatePath(); err != nil {
		return err
	}

	data, err := MarshalCommandFile(cf)
	if err != nil {
		return fmt.Errorf("save commands file %q: %w", s.path, err)
	}

	if err := writeAtomic(s.path, data); err != nil {
		return fmt.Errorf("save commands file %q: %w", s.path, err)
	}

	return nil
}

// List loads the store and returns all saved commands.
func (s *Store) List() ([]Command, error) {
	cf, err := s.Load()
	if err != nil {
		return nil, err
	}
	return cf.Commands, nil
}

// Get loads the store and returns the command matching id.
func (s *Store) Get(id string) (Command, error) {
	cf, err := s.Load()
	if err != nil {
		return Command{}, err
	}

	for _, cmd := range cf.Commands {
		if cmd.ID == id {
			return cmd, nil
		}
	}

	return Command{}, fmt.Errorf("%w: %q", ErrCommandNotFound, id)
}

// Upsert validates cmd and inserts it if new or replaces the existing command
// with the same ID in place (preserving order). It returns created=true when a
// new command was appended and created=false when an existing command was updated.
func (s *Store) Upsert(cmd Command) (bool, error) {
	if err := s.validatePath(); err != nil {
		return false, err
	}
	if err := cmd.Validate(); err != nil {
		return false, fmt.Errorf("invalid command %q: %w", cmd.ID, err)
	}

	cf, err := s.Load()
	if err != nil {
		return false, err
	}

	for i := range cf.Commands {
		if cf.Commands[i].ID == cmd.ID {
			cf.Commands[i] = cmd
			if err := s.Save(cf); err != nil {
				return false, err
			}
			return false, nil
		}
	}

	cf.Commands = append(cf.Commands, cmd)
	if err := s.Save(cf); err != nil {
		return false, err
	}
	return true, nil
}

// Delete removes the command matching id and saves the updated file atomically.
func (s *Store) Delete(id string) error {
	if err := s.validatePath(); err != nil {
		return err
	}

	cf, err := s.Load()
	if err != nil {
		return err
	}

	idx := slices.IndexFunc(cf.Commands, func(cmd Command) bool {
		return cmd.ID == id
	})
	if idx == -1 {
		return fmt.Errorf("%w: %q", ErrCommandNotFound, id)
	}

	cf.Commands = slices.Delete(cf.Commands, idx, idx+1)
	return s.Save(cf)
}

// MarkRun updates LastRunAt for the command matching id to ranAt (UTC, defaulting
// to time.Now when zero) and persists commands.json atomically without altering
// command order on disk.
func (s *Store) MarkRun(id string, ranAt time.Time) error {
	if err := s.validatePath(); err != nil {
		return err
	}

	cf, err := s.Load()
	if err != nil {
		return err
	}

	idx := slices.IndexFunc(cf.Commands, func(cmd Command) bool {
		return cmd.ID == id
	})
	if idx == -1 {
		return fmt.Errorf("%w: %q", ErrCommandNotFound, id)
	}

	if ranAt.IsZero() {
		ranAt = time.Now()
	}
	cf.Commands[idx].LastRunAt = ranAt.UTC()
	return s.Save(cf)
}

func (s *Store) validatePath() error {
	if s == nil || strings.TrimSpace(s.path) == "" {
		return ErrInvalidPath
	}
	return nil
}

// resolveWriteTarget resolves symlinks (including dangling symlinks) so atomic
// rewrites update the symlink target rather than replacing the symlink itself,
// and returns the file permissions to preserve.
func resolveWriteTarget(path string) (string, os.FileMode, error) {
	cleaned := filepath.Clean(path)

	info, err := os.Lstat(cleaned)
	if err != nil {
		if errors.Is(err, os.ErrNotExist) {
			return cleaned, defaultFilePerm, nil
		}
		return "", 0, err
	}

	if info.Mode()&os.ModeSymlink != 0 {
		resolved, evalErr := filepath.EvalSymlinks(cleaned)
		if evalErr == nil {
			targetInfo, statErr := os.Stat(resolved)
			if statErr != nil {
				return "", 0, statErr
			}
			if targetInfo.IsDir() {
				return "", 0, fmt.Errorf("path %q points to a directory", path)
			}
			return resolved, targetInfo.Mode().Perm(), nil
		}
		if !errors.Is(evalErr, os.ErrNotExist) {
			return "", 0, evalErr
		}

		linkTarget, readErr := os.Readlink(cleaned)
		if readErr != nil {
			return "", 0, readErr
		}
		if !filepath.IsAbs(linkTarget) {
			linkTarget = filepath.Join(filepath.Dir(cleaned), linkTarget)
		}
		return filepath.Clean(linkTarget), defaultFilePerm, nil
	}

	if info.IsDir() {
		return "", 0, fmt.Errorf("path %q is a directory", path)
	}

	return cleaned, info.Mode().Perm(), nil
}

func writeAtomic(path string, data []byte) error {
	targetPath, mode, err := resolveWriteTarget(path)
	if err != nil {
		return err
	}

	dir := filepath.Dir(targetPath)
	if err := os.MkdirAll(dir, defaultDirPerm); err != nil {
		return fmt.Errorf("create directory %q: %w", dir, err)
	}

	tmp, err := os.CreateTemp(dir, ".avo-commands-*.tmp")
	if err != nil {
		return fmt.Errorf("create temp file: %w", err)
	}
	tmpPath := tmp.Name()
	committed := false
	closed := false

	defer func() {
		if !closed {
			_ = tmp.Close()
		}
		if !committed {
			_ = os.Remove(tmpPath)
		}
	}()

	if err := tmp.Chmod(mode); err != nil {
		return fmt.Errorf("set temp file mode: %w", err)
	}

	if _, err := tmp.Write(data); err != nil {
		return fmt.Errorf("write temp file: %w", err)
	}

	if err := tmp.Sync(); err != nil {
		return fmt.Errorf("sync temp file: %w", err)
	}

	if err := tmp.Close(); err != nil {
		return fmt.Errorf("close temp file: %w", err)
	}
	closed = true

	if err := os.Rename(tmpPath, targetPath); err != nil {
		return fmt.Errorf("replace commands file: %w", err)
	}
	committed = true

	return nil
}
