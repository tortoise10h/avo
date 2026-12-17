package store

import (
	"errors"
	"os"
	"path/filepath"
	"reflect"
	"strings"
	"testing"
	"time"

	"github.com/tortoise10h/avo/internal/config"
)

func TestStoreAutoInitOnLoad(t *testing.T) {
	path := filepath.Join(t.TempDir(), "nested", "avo", "commands.json")
	st := New(path)

	exists, err := st.Exists()
	if err != nil {
		t.Fatalf("Exists() error: %v", err)
	}
	if exists {
		t.Fatal("expected commands.json not to exist before Load")
	}

	cf, err := st.Load()
	if err != nil {
		t.Fatalf("Load() error: %v", err)
	}
	if cf.Version != SchemaVersion {
		t.Fatalf("Version = %d, want %d", cf.Version, SchemaVersion)
	}
	if len(cf.Commands) != 0 {
		t.Fatalf("len(Commands) = %d, want 0", len(cf.Commands))
	}

	exists, err = st.Exists()
	if err != nil {
		t.Fatalf("Exists() after Load error: %v", err)
	}
	if !exists {
		t.Fatal("expected commands.json to be auto-created by Load")
	}

	info, err := os.Stat(path)
	if err != nil {
		t.Fatalf("Stat() error: %v", err)
	}
	if perm := info.Mode().Perm(); perm != defaultFilePerm {
		t.Fatalf("file mode = %04o, want %04o", perm, defaultFilePerm)
	}

	raw, err := os.ReadFile(path)
	if err != nil {
		t.Fatalf("ReadFile() error: %v", err)
	}
	wantJSON := "{\n  \"version\": 1,\n  \"commands\": []\n}\n"
	if string(raw) != wantJSON {
		t.Fatalf("auto-initialized content:\ngot:\n%s\nwant:\n%s", string(raw), wantJSON)
	}
}

func TestStoreEnsureInitDoesNotOverwriteExisting(t *testing.T) {
	path := filepath.Join(t.TempDir(), "commands.json")
	st := New(path)

	cmd := Command{
		ID:       "git-fetch",
		Name:     "Git Fetch All",
		Template: "git fetch --all -p",
	}
	if err := st.Save(NewCommandFile(cmd)); err != nil {
		t.Fatalf("Save() error: %v", err)
	}

	if err := st.EnsureInit(); err != nil {
		t.Fatalf("EnsureInit() error: %v", err)
	}

	cf, err := st.Load()
	if err != nil {
		t.Fatalf("Load() error: %v", err)
	}
	if len(cf.Commands) != 1 || cf.Commands[0].ID != "git-fetch" {
		t.Fatalf("EnsureInit overwrote existing commands: %+v", cf.Commands)
	}
}

func TestStoreLoadInvalidDoesNotOverwriteFile(t *testing.T) {
	path := filepath.Join(t.TempDir(), "commands.json")
	badJSON := `{"version": 1, "commands": [{"id": "bad", "name": "Bad", "template": "echo {missing}"}]}`
	if err := os.WriteFile(path, []byte(badJSON), 0o600); err != nil {
		t.Fatalf("WriteFile() error: %v", err)
	}

	st := New(path)
	_, err := st.Load()
	if err == nil {
		t.Fatal("expected Load() to fail on invalid schema")
	}
	if !strings.Contains(err.Error(), "missing") {
		t.Fatalf("unexpected error: %v", err)
	}

	after, err := os.ReadFile(path)
	if err != nil {
		t.Fatalf("ReadFile() error: %v", err)
	}
	if string(after) != badJSON {
		t.Fatal("expected failed Load() not to alter existing file")
	}
}

func TestStoreSaveValidatesBeforeTouchingDisk(t *testing.T) {
	dir := t.TempDir()
	path := filepath.Join(dir, "commands.json")
	st := New(path)

	valid := NewCommandFile(Command{
		ID:       "plain-cmd",
		Name:     "Plain Command",
		Template: "git fetch --all -p",
	})
	if err := st.Save(valid); err != nil {
		t.Fatalf("initial Save() error: %v", err)
	}
	before, err := os.ReadFile(path)
	if err != nil {
		t.Fatalf("ReadFile() error: %v", err)
	}

	invalid := NewCommandFile(Command{
		ID:       "broken-cmd",
		Name:     "Broken",
		Template: "docker run {name}",
	})
	if err := st.Save(invalid); err == nil {
		t.Fatal("expected Save() to fail on invalid CommandFile")
	}

	after, err := os.ReadFile(path)
	if err != nil {
		t.Fatalf("ReadFile() after failed Save error: %v", err)
	}
	if string(after) != string(before) {
		t.Fatal("failed Save() modified existing commands.json")
	}

	entries, err := os.ReadDir(dir)
	if err != nil {
		t.Fatalf("ReadDir() error: %v", err)
	}
	if len(entries) != 1 || entries[0].Name() != "commands.json" {
		t.Fatalf("expected no leftover temp files, got %d entries", len(entries))
	}
}

func TestStoreCRUDLifecycle(t *testing.T) {
	path := filepath.Join(t.TempDir(), "commands.json")
	st := New(path)

	first := Command{
		ID:          "docker-mysql",
		Name:        "Start MySQL",
		Description: "Run local MySQL container",
		Tags:        []string{"docker", "db"},
		Template:    "docker run --name {name} {detached} {volume} mysql:latest",
		Confirm:     true,
		Params: []Param{
			{Key: "name", Label: "Container Name", Type: ParamTypeText, Default: StringDefault("mysql")},
			{Key: "detached", Type: ParamTypeBoolean, Flag: "-d", Default: BoolDefault(true)},
			{Key: "volume", Type: ParamTypeText, Optional: true, Flag: "-v", Default: StringDefault("mysql-vol:/var/lib/mysql")},
		},
	}
	second := Command{
		ID:       "git-fetch",
		Name:     "Git Fetch",
		Template: "git fetch --all -p",
	}

	created, err := st.Upsert(first)
	if err != nil {
		t.Fatalf("Upsert(first) error: %v", err)
	}
	if !created {
		t.Fatal("expected first Upsert to report created=true")
	}

	created, err = st.Upsert(second)
	if err != nil {
		t.Fatalf("Upsert(second) error: %v", err)
	}
	if !created {
		t.Fatal("expected second Upsert to report created=true")
	}

	got, err := st.Get("docker-mysql")
	if err != nil {
		t.Fatalf("Get() error: %v", err)
	}
	if !reflect.DeepEqual(got, first) {
		t.Fatalf("Get() mismatch:\ngot:  %+v\nwant: %+v", got, first)
	}

	// Update first in place and confirm ordering is preserved.
	updatedFirst := first
	updatedFirst.Name = "Start MySQL 8"
	created, err = st.Upsert(updatedFirst)
	if err != nil {
		t.Fatalf("Upsert(update) error: %v", err)
	}
	if created {
		t.Fatal("expected update Upsert to report created=false")
	}

	list, err := st.List()
	if err != nil {
		t.Fatalf("List() error: %v", err)
	}
	if len(list) != 2 {
		t.Fatalf("len(List) = %d, want 2", len(list))
	}
	if list[0].ID != "docker-mysql" || list[0].Name != "Start MySQL 8" || list[1].ID != "git-fetch" {
		t.Fatalf("unexpected command order/content after update: %+v", list)
	}

	// Delete first command.
	if err := st.Delete("docker-mysql"); err != nil {
		t.Fatalf("Delete() error: %v", err)
	}

	_, err = st.Get("docker-mysql")
	if !errors.Is(err, ErrCommandNotFound) {
		t.Fatalf("expected ErrCommandNotFound after Delete, got: %v", err)
	}

	err = st.Delete("does-not-exist")
	if !errors.Is(err, ErrCommandNotFound) {
		t.Fatalf("expected ErrCommandNotFound for missing ID, got: %v", err)
	}

	list, err = st.List()
	if err != nil {
		t.Fatalf("List() after Delete error: %v", err)
	}
	if len(list) != 1 || list[0].ID != "git-fetch" {
		t.Fatalf("unexpected commands after Delete: %+v", list)
	}
}

func TestStorePreservesSymlinkAndPermissions(t *testing.T) {
	dotfilesDir := filepath.Join(t.TempDir(), "dotfiles")
	configDir := filepath.Join(t.TempDir(), "config")
	if err := os.MkdirAll(dotfilesDir, 0o755); err != nil {
		t.Fatalf("MkdirAll dotfiles: %v", err)
	}
	if err := os.MkdirAll(configDir, 0o755); err != nil {
		t.Fatalf("MkdirAll config: %v", err)
	}

	realFile := filepath.Join(dotfilesDir, "commands.json")
	linkPath := filepath.Join(configDir, "commands.json")

	if err := os.WriteFile(realFile, []byte("{\n  \"version\": 1,\n  \"commands\": []\n}\n"), 0o640); err != nil {
		t.Fatalf("WriteFile realFile: %v", err)
	}
	if err := os.Symlink(realFile, linkPath); err != nil {
		t.Fatalf("Symlink: %v", err)
	}

	st := New(linkPath)
	_, err := st.Upsert(Command{
		ID:       "sync-test",
		Name:     "Sync Test",
		Template: "echo hello",
	})
	if err != nil {
		t.Fatalf("Upsert through symlink error: %v", err)
	}

	linkInfo, err := os.Lstat(linkPath)
	if err != nil {
		t.Fatalf("Lstat(linkPath) error: %v", err)
	}
	if linkInfo.Mode()&os.ModeSymlink == 0 {
		t.Fatal("expected symlink to be preserved after Save")
	}

	targetInfo, err := os.Stat(realFile)
	if err != nil {
		t.Fatalf("Stat(realFile) error: %v", err)
	}
	if perm := targetInfo.Mode().Perm(); perm != 0o640 {
		t.Fatalf("target permissions = %04o, want 0640", perm)
	}

	got, err := New(realFile).Get("sync-test")
	if err != nil {
		t.Fatalf("Get from realFile error: %v", err)
	}
	if got.Name != "Sync Test" {
		t.Fatalf("realFile command name = %q, want %q", got.Name, "Sync Test")
	}
}

func TestStoreDanglingSymlinkAutoInit(t *testing.T) {
	dotfilesDir := filepath.Join(t.TempDir(), "dotfiles")
	configDir := filepath.Join(t.TempDir(), "config")
	if err := os.MkdirAll(configDir, 0o755); err != nil {
		t.Fatalf("MkdirAll config: %v", err)
	}

	realFile := filepath.Join(dotfilesDir, "commands.json")
	linkPath := filepath.Join(configDir, "commands.json")
	if err := os.Symlink(realFile, linkPath); err != nil {
		t.Fatalf("Symlink: %v", err)
	}

	st := New(linkPath)
	if _, err := st.Load(); err != nil {
		t.Fatalf("Load() through dangling symlink error: %v", err)
	}

	linkInfo, err := os.Lstat(linkPath)
	if err != nil {
		t.Fatalf("Lstat(linkPath) error: %v", err)
	}
	if linkInfo.Mode()&os.ModeSymlink == 0 {
		t.Fatal("expected dangling symlink to remain a symlink after auto-init")
	}
	if _, err := os.Stat(realFile); err != nil {
		t.Fatalf("expected symlink target %q to be created: %v", realFile, err)
	}
}

func TestStoreUpsertInvalidDoesNotInitializeFile(t *testing.T) {
	path := filepath.Join(t.TempDir(), "avo", "commands.json")
	st := New(path)

	_, err := st.Upsert(Command{
		ID:       "bad",
		Name:     "Missing Param",
		Template: "echo {missing}",
	})
	if err == nil {
		t.Fatal("expected Upsert to fail on invalid command")
	}

	exists, err := st.Exists()
	if err != nil {
		t.Fatalf("Exists() error: %v", err)
	}
	if exists {
		t.Fatal("expected failed Upsert not to create commands.json")
	}
}

func TestStoreInvalidPaths(t *testing.T) {
	emptyStore := New("   ")
	if _, err := emptyStore.Load(); !errors.Is(err, ErrInvalidPath) {
		t.Fatalf("expected ErrInvalidPath for empty path Load, got: %v", err)
	}
	if err := emptyStore.Save(NewCommandFile()); !errors.Is(err, ErrInvalidPath) {
		t.Fatalf("expected ErrInvalidPath for empty path Save, got: %v", err)
	}

	dirStore := New(t.TempDir())
	if _, err := dirStore.Exists(); err == nil {
		t.Fatal("expected Exists() to fail when path is a directory")
	}
	if err := dirStore.Save(NewCommandFile()); err == nil {
		t.Fatal("expected Save() to fail when path is a directory")
	}
}

func TestNewDefaultUsesConfigPath(t *testing.T) {
	customDir := filepath.Join(t.TempDir(), "avo-dir")
	t.Setenv(config.EnvConfigDir, customDir)

	st, err := NewDefault()
	if err != nil {
		t.Fatalf("NewDefault() error: %v", err)
	}
	want := filepath.Join(customDir, config.CommandsFileName)
	if st.Path() != want {
		t.Fatalf("NewDefault().Path() = %q, want %q", st.Path(), want)
	}

	cf, err := st.Load()
	if err != nil {
		t.Fatalf("NewDefault().Load() error: %v", err)
	}
	if len(cf.Commands) != 0 {
		t.Fatalf("expected empty commands, got %d", len(cf.Commands))
	}
}

func TestStoreMarkRunUpdatesLastRunAtAndPreservesOrder(t *testing.T) {
	path := filepath.Join(t.TempDir(), "commands.json")
	st := New(path)

	initial := NewCommandFile(
		Command{ID: "alpha", Name: "alpha", Template: "echo alpha"},
		Command{ID: "beta", Name: "beta", Template: "echo beta"},
	)
	if err := st.Save(initial); err != nil {
		t.Fatalf("Save() error: %v", err)
	}

	// Zero LastRunAt should be omitted from JSON.
	rawBefore, err := os.ReadFile(path)
	if err != nil {
		t.Fatalf("ReadFile() error: %v", err)
	}
	if strings.Contains(string(rawBefore), "last_run_at") {
		t.Fatalf("expected zero last_run_at to be omitted from JSON:\n%s", string(rawBefore))
	}

	ranAt := time.Date(2026, 12, 17, 15, 30, 0, 0, time.FixedZone("UTC+7", 7*3600))
	if err := st.MarkRun("beta", ranAt); err != nil {
		t.Fatalf("MarkRun(beta) error: %v", err)
	}

	cmds, err := st.List()
	if err != nil {
		t.Fatalf("List() error: %v", err)
	}
	if len(cmds) != 2 || cmds[0].ID != "alpha" || cmds[1].ID != "beta" {
		t.Fatalf("MarkRun altered on-disk order: %+v", cmds)
	}
	if !cmds[0].LastRunAt.IsZero() {
		t.Fatalf("alpha LastRunAt = %v, want zero", cmds[0].LastRunAt)
	}
	if !cmds[1].LastRunAt.Equal(ranAt.UTC()) || cmds[1].LastRunAt.Location() != time.UTC {
		t.Fatalf("beta LastRunAt = %v, want %v UTC", cmds[1].LastRunAt, ranAt.UTC())
	}

	rawAfter, err := os.ReadFile(path)
	if err != nil {
		t.Fatalf("ReadFile() after MarkRun error: %v", err)
	}
	if !strings.Contains(string(rawAfter), `"last_run_at": "2026-12-17T08:30:00Z"`) {
		t.Fatalf("expected RFC3339 UTC last_run_at in JSON, got:\n%s", string(rawAfter))
	}

	if err := st.MarkRun("missing", ranAt); !errors.Is(err, ErrCommandNotFound) {
		t.Fatalf("MarkRun(missing) error = %v, want ErrCommandNotFound", err)
	}
}
