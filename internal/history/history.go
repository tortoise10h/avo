package history

import (
	"bytes"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"strings"
	"time"

	"github.com/tortoise10h/avo/internal/config"
)

const (
	// SchemaVersion is the current supported history.json schema version.
	SchemaVersion = 1

	// MaxEntries is the maximum number of deduplicated execution entries retained.
	MaxEntries = 20

	defaultDirPerm  os.FileMode = 0o755
	defaultFilePerm os.FileMode = 0o600
)

var (
	// ErrNoHistory is returned when no commands have been recorded in avo history yet.
	ErrNoHistory = errors.New("no execution history yet")
	// ErrEmptyCommand is returned when attempting to record a blank command.
	ErrEmptyCommand = errors.New("history command must not be empty")
	// ErrInvalidPath is returned when the history store path is empty or invalid.
	ErrInvalidPath = errors.New("history path must not be empty")
)

// Entry represents a single command executed via avo.
type Entry struct {
	Command   string    `json:"command"`
	CommandID string    `json:"command_id,omitempty"`
	RanAt     time.Time `json:"ran_at"`
}

// File is the top-level JSON structure stored in history.json.
// Entries are ordered from most recent (index 0) to oldest.
type File struct {
	Version int     `json:"version"`
	Entries []Entry `json:"entries"`
}

// NewFile constructs a valid File initialized to SchemaVersion.
func NewFile(entries ...Entry) File {
	if entries == nil {
		entries = []Entry{}
	}
	return File{
		Version: SchemaVersion,
		Entries: entries,
	}
}

// Validate checks that the history file version and every entry are valid.
func (f File) Validate() error {
	if f.Version != SchemaVersion {
		return fmt.Errorf("unsupported history schema version %d (expected %d)", f.Version, SchemaVersion)
	}
	for i, e := range f.Entries {
		if strings.TrimSpace(e.Command) == "" {
			return fmt.Errorf("entries[%d].command must not be empty", i)
		}
		if e.RanAt.IsZero() {
			return fmt.Errorf("entries[%d].ran_at must not be zero", i)
		}
	}
	return nil
}

// UnmarshalFile strictly parses and validates a history.json payload.
// Unknown JSON fields and trailing tokens are rejected.
func UnmarshalFile(data []byte) (File, error) {
	var f File
	dec := json.NewDecoder(bytes.NewReader(data))
	dec.DisallowUnknownFields()

	if err := dec.Decode(&f); err != nil {
		return File{}, fmt.Errorf("decode history file: %w", err)
	}

	if err := dec.Decode(&struct{}{}); err != io.EOF {
		if err == nil {
			return File{}, errors.New("decode history file: unexpected trailing JSON content")
		}
		return File{}, fmt.Errorf("decode history file: unexpected trailing content: %w", err)
	}

	if f.Entries == nil {
		f.Entries = []Entry{}
	}

	if err := f.Validate(); err != nil {
		return File{}, err
	}

	return f, nil
}

// MarshalFile validates and encodes a File as human- and agent-readable
// 2-space indented JSON without HTML escaping.
func MarshalFile(f File) ([]byte, error) {
	if f.Entries == nil {
		f.Entries = []Entry{}
	}

	if err := f.Validate(); err != nil {
		return nil, err
	}

	var buf bytes.Buffer
	enc := json.NewEncoder(&buf)
	enc.SetEscapeHTML(false)
	enc.SetIndent("", "  ")

	if err := enc.Encode(f); err != nil {
		return nil, fmt.Errorf("encode history file: %w", err)
	}

	return buf.Bytes(), nil
}

// Store manages safe read/write persistence for an avo history.json file.
type Store struct {
	path       string
	maxEntries int
	now        func() time.Time
}

// New creates a Store backed by the given history.json file path.
func New(path string) *Store {
	return &Store{
		path:       strings.TrimSpace(path),
		maxEntries: MaxEntries,
		now:        time.Now,
	}
}

// NewDefault creates a Store at the default history.json path (~/.config/avo/history.json).
func NewDefault() (*Store, error) {
	path, err := config.HistoryPath()
	if err != nil {
		return nil, fmt.Errorf("resolve default history path: %w", err)
	}
	return New(path), nil
}

// Path returns the configured file path of the history store.
func (s *Store) Path() string {
	return s.path
}

// Load reads and validates history.json. If the file does not exist yet,
// Load returns an empty File without creating a file on disk.
func (s *Store) Load() (File, error) {
	if err := s.validatePath(); err != nil {
		return File{}, err
	}

	data, err := os.ReadFile(s.path)
	if err != nil {
		if errors.Is(err, os.ErrNotExist) {
			return NewFile(), nil
		}
		return File{}, fmt.Errorf("read history file %q: %w", s.path, err)
	}

	f, err := UnmarshalFile(data)
	if err != nil {
		return File{}, fmt.Errorf("load history file %q: %w", s.path, err)
	}

	return f, nil
}

// Save validates f and writes it atomically to disk.
func (s *Store) Save(f File) error {
	if err := s.validatePath(); err != nil {
		return err
	}

	data, err := MarshalFile(f)
	if err != nil {
		return fmt.Errorf("save history file %q: %w", s.path, err)
	}

	if err := writeAtomic(s.path, data); err != nil {
		return fmt.Errorf("save history file %q: %w", s.path, err)
	}

	return nil
}

// List returns all recorded entries ordered from most recent to oldest.
func (s *Store) List() ([]Entry, error) {
	f, err := s.Load()
	if err != nil {
		return nil, err
	}
	return f.Entries, nil
}

// Recent returns up to n of the most recently executed entries.
func (s *Store) Recent(n int) ([]Entry, error) {
	if n <= 0 {
		return []Entry{}, nil
	}
	entries, err := s.List()
	if err != nil {
		return nil, err
	}
	if len(entries) > n {
		return entries[:n], nil
	}
	return entries, nil
}

// Latest returns the most recently executed entry, or ErrNoHistory when empty.
func (s *Store) Latest() (Entry, error) {
	entries, err := s.List()
	if err != nil {
		return Entry{}, err
	}
	if len(entries) == 0 {
		return Entry{}, ErrNoHistory
	}
	return entries[0], nil
}

// Record stores command at the head of execution history with the current UTC
// timestamp, deduplicates any prior identical command, caps the list to
// MaxEntries (20), and persists atomically to disk.
func (s *Store) Record(command, commandID string) (Entry, error) {
	if err := s.validatePath(); err != nil {
		return Entry{}, err
	}

	trimmed := strings.TrimSpace(command)
	if trimmed == "" {
		return Entry{}, ErrEmptyCommand
	}

	f, err := s.Load()
	if err != nil {
		return Entry{}, err
	}

	clock := s.now
	if clock == nil {
		clock = time.Now
	}

	entry := Entry{
		Command:   trimmed,
		CommandID: strings.TrimSpace(commandID),
		RanAt:     clock().UTC(),
	}

	limit := s.maxEntries
	if limit <= 0 {
		limit = MaxEntries
	}

	next := make([]Entry, 0, min(len(f.Entries)+1, limit))
	next = append(next, entry)

	seen := make(map[string]struct{}, limit)
	seen[entry.Command] = struct{}{}

	for _, existing := range f.Entries {
		if len(next) >= limit {
			break
		}
		if _, dup := seen[existing.Command]; dup {
			continue
		}
		seen[existing.Command] = struct{}{}
		next = append(next, existing)
	}

	if err := s.Save(NewFile(next...)); err != nil {
		return Entry{}, err
	}

	return entry, nil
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

	tmp, err := os.CreateTemp(dir, ".avo-history-*.tmp")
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
		return fmt.Errorf("replace history file: %w", err)
	}
	committed = true

	return nil
}
