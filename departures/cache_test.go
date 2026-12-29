package departures

import (
	"os"
	"path/filepath"
	"testing"
)

func TestCacheSaveCreatesMissingDirectory(t *testing.T) {
	c := newLineStopCacheForTest(t)
	if _, err := os.Stat(c.dir); err == nil {
		t.Fatal("cache directory already exists before save")
	} else if !os.IsNotExist(err) {
		t.Fatalf("stat cache directory: %v", err)
	}

	content := []lineStopRecord{{LineRef: "A", StopPointRef: "B"}}
	if err := c.save(content, "records"); err != nil {
		t.Fatalf("save() error = %v", err)
	}

	path := filepath.Join(c.dir, "records.json")
	assertCacheFile(t, path, `[
	{
		"line": "A",
		"siri_stoppointref": "B"
	}
]`)

	info, err := os.Stat(c.dir)
	if err != nil {
		t.Fatalf("stat cache directory: %v", err)
	}
	if got := info.Mode().Perm(); got != 0o700 {
		t.Fatalf("cache directory permissions = %o, want 700", got)
	}
}

func TestCacheSaveOverwritesWithoutTempFiles(t *testing.T) {
	c := newLineStopCacheForTest(t)
	first := []lineStopRecord{
		{LineRef: "A", StopPointRef: "B"},
		{LineRef: "C", StopPointRef: "D"},
	}
	if err := c.save(first, "records"); err != nil {
		t.Fatalf("first save() error = %v", err)
	}

	second := []lineStopRecord{{LineRef: "E", StopPointRef: "F"}}
	if err := c.save(second, "records"); err != nil {
		t.Fatalf("second save() error = %v", err)
	}

	assertCacheFile(t, filepath.Join(c.dir, "records.json"), `[
	{
		"line": "E",
		"siri_stoppointref": "F"
	}
]`)

	entries, err := os.ReadDir(c.dir)
	if err != nil {
		t.Fatalf("read cache directory: %v", err)
	}
	if len(entries) != 1 {
		t.Fatalf("cache directory contains %d entries, want 1", len(entries))
	}
	if got := entries[0].Name(); got != "records.json" {
		t.Fatalf("cache directory entry = %q, want records.json", got)
	}
}

func TestCacheSaveReplacesCorruptFile(t *testing.T) {
	c := newLineStopCacheForTest(t)
	if err := os.MkdirAll(c.dir, 0o700); err != nil {
		t.Fatalf("create cache directory: %v", err)
	}
	path := filepath.Join(c.dir, "records.json")
	if err := os.WriteFile(path, []byte(`[{"line":`), 0o600); err != nil {
		t.Fatalf("write corrupt cache file: %v", err)
	}

	content := []lineStopRecord{{LineRef: "A", StopPointRef: "B"}}
	if err := c.save(content, "records"); err != nil {
		t.Fatalf("save() error = %v", err)
	}

	assertCacheFile(t, path, `[
	{
		"line": "A",
		"siri_stoppointref": "B"
	}
]`)
}

func newLineStopCacheForTest(t *testing.T) cache[lineStopRecord] {
	t.Helper()
	t.Setenv("XDG_CACHE_HOME", t.TempDir())
	c, err := newCache[lineStopRecord]()
	if err != nil {
		t.Fatalf("newCache() error = %v", err)
	}
	return c
}

func assertCacheFile(t *testing.T, path, want string) {
	t.Helper()
	contents, err := os.ReadFile(path)
	if err != nil {
		t.Fatalf("read cache file: %v", err)
	}
	if got := string(contents); got != want {
		t.Fatalf("cache file contents = %q, want %q", got, want)
	}

	info, err := os.Stat(path)
	if err != nil {
		t.Fatalf("stat cache file: %v", err)
	}
	if got := info.Mode().Perm(); got != 0o600 {
		t.Fatalf("cache file permissions = %o, want 600", got)
	}
}
