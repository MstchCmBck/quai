package config

import (
	"os"
	"path/filepath"
	"reflect"
	"testing"
)

func TestPath(t *testing.T) {
	homeDir := t.TempDir()
	t.Setenv("HOME", homeDir)

	got, err := NewFileStore(TOMLMarshaler{}).Path()
	if err != nil {
		t.Fatalf("Path() error = %v", err)
	}
	want := filepath.Join(homeDir, ".config", "quai", configFileName)
	if got != want {
		t.Fatalf("Path() = %q, want %q", got, want)
	}
}

func TestFileStoreSaveAndLoad(t *testing.T) {
	t.Setenv("HOME", t.TempDir())
	store := NewFileStore(TOMLMarshaler{})
	want := &Config{
		Providers: map[string]ProviderConfig{
			"idfm": {APIKey: "test-api-key"},
		},
		Trips: []Trip{
			{Alias: "morning work", StartStation: "Gare de Lyon", Direction: "Melun"},
			{Alias: "Sunday visit", StartStation: "Châtelet - Les Halles", Direction: "Aéroport CDG 2"},
		},
	}

	if err := store.Save(want); err != nil {
		t.Fatalf("Save() error = %v", err)
	}
	got, err := store.Load()
	if err != nil {
		t.Fatalf("Load() error = %v", err)
	}
	if !reflect.DeepEqual(got, want) {
		t.Fatalf("Load() = %#v, want %#v", got, want)
	}

	path, err := store.Path()
	if err != nil {
		t.Fatalf("Path() error = %v", err)
	}
	assertPermissions(t, path, 0o600)
	assertPermissions(t, filepath.Dir(path), 0o700)
}

func TestFileStoreSaveReplacesSymlinkWithoutWritingTarget(t *testing.T) {
	t.Setenv("HOME", t.TempDir())
	store := NewFileStore(TOMLMarshaler{})
	path, err := store.Path()
	if err != nil {
		t.Fatalf("Path() error = %v", err)
	}
	if err := os.MkdirAll(filepath.Dir(path), 0o700); err != nil {
		t.Fatalf("create config directory: %v", err)
	}
	outside := filepath.Join(t.TempDir(), "outside.toml")
	const original = "api_key = \"old\"\n"
	if err := os.WriteFile(outside, []byte(original), 0o600); err != nil {
		t.Fatalf("write symlink target: %v", err)
	}
	if err := os.Symlink(outside, path); err != nil {
		t.Fatalf("create config symlink: %v", err)
	}

	if err := store.Save(&Config{Providers: map[string]ProviderConfig{"idfm": {APIKey: "new"}}}); err != nil {
		t.Fatalf("Save() error = %v", err)
	}
	contents, err := os.ReadFile(outside)
	if err != nil {
		t.Fatalf("read symlink target: %v", err)
	}
	if string(contents) != original {
		t.Fatalf("symlink target was modified: %q", contents)
	}
	info, err := os.Lstat(path)
	if err != nil {
		t.Fatalf("Lstat() error = %v", err)
	}
	if info.Mode()&os.ModeSymlink != 0 {
		t.Fatal("config path is still a symlink after Save()")
	}
}

func TestFileStoreLoadMissingFileReturnsEmptyConfig(t *testing.T) {
	t.Setenv("HOME", t.TempDir())

	got, err := NewFileStore(TOMLMarshaler{}).Load()
	if err != nil {
		t.Fatalf("Load() error = %v", err)
	}
	if got == nil {
		t.Fatal("Load() returned a nil config")
	}
	if got.APIKey("idfm") != "" || len(got.Trips) != 0 {
		t.Fatalf("Load() = %#v, want an empty config", got)
	}
}

func TestFileStoreLoadInvalidTOML(t *testing.T) {
	t.Setenv("HOME", t.TempDir())
	store := NewFileStore(TOMLMarshaler{})
	path, err := store.Path()
	if err != nil {
		t.Fatalf("Path() error = %v", err)
	}
	if err := os.MkdirAll(filepath.Dir(path), 0o700); err != nil {
		t.Fatalf("create config directory: %v", err)
	}
	if err := os.WriteFile(path, []byte("api_key = ["), 0o600); err != nil {
		t.Fatalf("write invalid config: %v", err)
	}

	if _, err := store.Load(); err == nil {
		t.Fatal("Load() error = nil, want a TOML parsing error")
	}
}

func TestFileStoreSaveRejectsNilConfig(t *testing.T) {
	t.Setenv("HOME", t.TempDir())

	if err := NewFileStore(TOMLMarshaler{}).Save(nil); err == nil {
		t.Fatal("Save(nil) error = nil, want an error")
	}
}

func TestFileStoreSaveRestrictsExistingFilePermissions(t *testing.T) {
	t.Setenv("HOME", t.TempDir())
	store := NewFileStore(TOMLMarshaler{})
	path, err := store.Path()
	if err != nil {
		t.Fatalf("Path() error = %v", err)
	}
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		t.Fatalf("create config directory: %v", err)
	}
	if err := os.WriteFile(path, []byte("api_key = \"old\"\n"), 0o644); err != nil {
		t.Fatalf("write existing config: %v", err)
	}
	if err := os.Chmod(path, 0o644); err != nil {
		t.Fatalf("set existing file permissions: %v", err)
	}

	if err := store.Save(&Config{Providers: map[string]ProviderConfig{"idfm": {APIKey: "test-api-key"}}}); err != nil {
		t.Fatalf("Save() error = %v", err)
	}
	assertPermissions(t, path, 0o600)
	assertPermissions(t, filepath.Dir(path), 0o700)
}

func assertPermissions(t *testing.T, path string, want os.FileMode) {
	t.Helper()
	info, err := os.Stat(path)
	if err != nil {
		t.Fatalf("stat %q: %v", path, err)
	}
	if got := info.Mode().Perm(); got != want {
		t.Fatalf("permissions for %q = %o, want %o", path, got, want)
	}
}
