package history

import (
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"testing"
	"time"

	"github.com/tortoise10h/avo/internal/config"
)

func TestStoreMissingFileReturnsEmptyWithoutCreatingFile(t *testing.T) {
	path := filepath.Join(t.TempDir(), "history.json")
	s := New(path)

	f, err := s.Load()
	if err != nil {
		t.Fatalf("Load() error = %v", err)
	}
	if f.Version != SchemaVersion || len(f.Entries) != 0 {
		t.Fatalf("Load() = %+v, want version=%d and empty entries", f, SchemaVersion)
	}

	if _, err := os.Stat(path); !errors.Is(err, os.ErrNotExist) {
		t.Fatalf("expected missing history.json to stay uncreated on Load, stat err = %v", err)
	}

	if _, err := s.Latest(); !errors.Is(err, ErrNoHistory) {
		t.Fatalf("Latest() error = %v, want ErrNoHistory", err)
	}

	recent, err := s.Recent(5)
	if err != nil {
		t.Fatalf("Recent(5) error = %v", err)
	}
	if len(recent) != 0 {
		t.Fatalf("Recent(5) = %+v, want empty", recent)
	}
}

func TestStoreRecordDeduplicatesPromotesAndCapsAt20(t *testing.T) {
	path := filepath.Join(t.TempDir(), "nested", "history.json")
	s := New(path)

	now := time.Date(2026, 12, 17, 12, 0, 0, 0, time.UTC)
	s.now = func() time.Time {
		now = now.Add(time.Minute)
		return now
	}

	// Record 25 unique commands.
	for i := 1; i <= 25; i++ {
		cmd := fmt.Sprintf("echo cmd-%02d && true > /dev/null", i)
		id := fmt.Sprintf("id-%02d", i)
		if _, err := s.Record(cmd, id); err != nil {
			t.Fatalf("Record(%d) error = %v", i, err)
		}
	}

	entries, err := s.List()
	if err != nil {
		t.Fatalf("List() error = %v", err)
	}
	if len(entries) != MaxEntries {
		t.Fatalf("len(entries) = %d, want %d", len(entries), MaxEntries)
	}
	if entries[0].Command != "echo cmd-25 && true > /dev/null" || entries[0].CommandID != "id-25" {
		t.Fatalf("entries[0] = %+v, want cmd-25", entries[0])
	}
	if entries[MaxEntries-1].Command != "echo cmd-06 && true > /dev/null" {
		t.Fatalf("oldest entry = %+v, want cmd-06", entries[MaxEntries-1])
	}

	// Verify HTML characters (&&, >) are not escaped in JSON on disk.
	raw, err := os.ReadFile(path)
	if err != nil {
		t.Fatalf("ReadFile() error = %v", err)
	}
	if !strings.Contains(string(raw), "&& true > /dev/null") {
		t.Fatalf("expected unescaped && and > in JSON, got:\n%s", string(raw))
	}

	// Re-record an older command ("cmd-10") and confirm it deduplicates and moves to index 0
	// without evicting the oldest entry ("cmd-06").
	oldTime := entries[15].RanAt
	promoted, err := s.Record("echo cmd-10 && true > /dev/null", "id-10")
	if err != nil {
		t.Fatalf("Record(duplicate) error = %v", err)
	}
	if !promoted.RanAt.After(oldTime) {
		t.Fatalf("promoted RanAt = %v, want after %v", promoted.RanAt, oldTime)
	}

	entries, err = s.List()
	if err != nil {
		t.Fatalf("List() after dedup error = %v", err)
	}
	if len(entries) != MaxEntries {
		t.Fatalf("len(entries) after dedup = %d, want %d", len(entries), MaxEntries)
	}
	if entries[0].Command != "echo cmd-10 && true > /dev/null" {
		t.Fatalf("entries[0] = %q, want promoted cmd-10", entries[0].Command)
	}
	if entries[MaxEntries-1].Command != "echo cmd-06 && true > /dev/null" {
		t.Fatalf("oldest entry = %q, want cmd-06 preserved on dedup", entries[MaxEntries-1].Command)
	}

	count := 0
	for _, e := range entries {
		if e.Command == "echo cmd-10 && true > /dev/null" {
			count++
		}
	}
	if count != 1 {
		t.Fatalf("found %d copies of cmd-10, want 1", count)
	}

	// Check Latest() and Recent(N).
	latest, err := s.Latest()
	if err != nil {
		t.Fatalf("Latest() error = %v", err)
	}
	if latest.Command != entries[0].Command {
		t.Fatalf("Latest() = %q, want %q", latest.Command, entries[0].Command)
	}

	top3, err := s.Recent(3)
	if err != nil {
		t.Fatalf("Recent(3) error = %v", err)
	}
	if len(top3) != 3 || top3[0].Command != "echo cmd-10 && true > /dev/null" || top3[1].Command != "echo cmd-25 && true > /dev/null" {
		t.Fatalf("Recent(3) = %+v, unexpected ordering", top3)
	}

	allViaRecent, err := s.Recent(100)
	if err != nil {
		t.Fatalf("Recent(100) error = %v", err)
	}
	if len(allViaRecent) != MaxEntries {
		t.Fatalf("Recent(100) len = %d, want %d", len(allViaRecent), MaxEntries)
	}

	zeroRecent, err := s.Recent(0)
	if err != nil || len(zeroRecent) != 0 {
		t.Fatalf("Recent(0) = (%+v, %v), want empty nil", zeroRecent, err)
	}
}

func TestStoreRecordRejectsBlankCommand(t *testing.T) {
	s := New(filepath.Join(t.TempDir(), "history.json"))
	if _, err := s.Record("   \t\n ", ""); !errors.Is(err, ErrEmptyCommand) {
		t.Fatalf("Record(blank) error = %v, want ErrEmptyCommand", err)
	}
}

func TestStoreStrictValidationErrors(t *testing.T) {
	cases := []struct {
		name    string
		payload string
	}{
		{name: "invalid json", payload: `{broken`},
		{name: "unknown field", payload: `{"version":1,"entries":[],"extra":true}`},
		{name: "trailing json", payload: `{"version":1,"entries":[]} {}`},
		{name: "bad version", payload: `{"version":99,"entries":[]}`},
		{name: "empty command entry", payload: `{"version":1,"entries":[{"command":"  ","ran_at":"2026-12-17T12:00:00Z"}]}`},
		{name: "zero timestamp entry", payload: `{"version":1,"entries":[{"command":"echo hi"}]}`},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			path := filepath.Join(t.TempDir(), "history.json")
			if err := os.WriteFile(path, []byte(tc.payload), 0o600); err != nil {
				t.Fatalf("WriteFile() error = %v", err)
			}
			s := New(path)
			if _, err := s.Load(); err == nil {
				t.Fatalf("Load() succeeded for %s, want error", tc.name)
			}
		})
	}
}

func TestStoreInvalidPathAndSymlinkPreservation(t *testing.T) {
	var nilStore *Store
	if _, err := nilStore.Load(); !errors.Is(err, ErrInvalidPath) {
		t.Fatalf("nilStore.Load() error = %v, want ErrInvalidPath", err)
	}
	if _, err := New("  ").Record("echo hi", ""); !errors.Is(err, ErrInvalidPath) {
		t.Fatalf("empty path Record() error = %v, want ErrInvalidPath", err)
	}

	if runtime.GOOS == "windows" {
		return
	}

	dir := t.TempDir()
	realPath := filepath.Join(dir, "real-history.json")
	linkPath := filepath.Join(dir, "history.json")
	if err := os.Symlink(realPath, linkPath); err != nil {
		t.Fatalf("Symlink() error = %v", err)
	}

	s := New(linkPath)
	if _, err := s.Record("docker ps", "docker-ps"); err != nil {
		t.Fatalf("Record() via symlink error = %v", err)
	}

	info, err := os.Lstat(linkPath)
	if err != nil {
		t.Fatalf("Lstat(linkPath) error = %v", err)
	}
	if info.Mode()&os.ModeSymlink == 0 {
		t.Fatalf("expected %q to remain a symlink after atomic write", linkPath)
	}
	if _, err := os.Stat(realPath); err != nil {
		t.Fatalf("expected symlink target %q to exist: %v", realPath, err)
	}
}

func TestNewDefaultRespectsConfigDir(t *testing.T) {
	dir := t.TempDir()
	t.Setenv(config.EnvConfigDir, dir)

	s, err := NewDefault()
	if err != nil {
		t.Fatalf("NewDefault() error = %v", err)
	}
	want := filepath.Join(dir, config.HistoryFileName)
	if s.Path() != want {
		t.Fatalf("Path() = %q, want %q", s.Path(), want)
	}
}
