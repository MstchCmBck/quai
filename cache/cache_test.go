package cache

import (
	"bytes"
	"encoding/json/v2"
	"os"
	"path/filepath"
	"reflect"
	"testing"
)

type testRecord struct {
	LineRef      string `json:"line"`
	StopPointRef string `json:"siri_stoppointref"`
}

func TestCacheSaveCreatesMissingDirectory(t *testing.T) {
	c := newLineStopCacheForTest(t)
	if _, err := os.Stat(c.dir); err == nil {
		t.Fatal("cache directory already exists before save")
	} else if !os.IsNotExist(err) {
		t.Fatalf("stat cache directory: %v", err)
	}

	content := []testRecord{{LineRef: "A", StopPointRef: "B"}}
	if err := c.Save(content, "records"); err != nil {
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
	first := []testRecord{
		{LineRef: "A", StopPointRef: "B"},
		{LineRef: "C", StopPointRef: "D"},
	}
	if err := c.Save(first, "records"); err != nil {
		t.Fatalf("first save() error = %v", err)
	}

	second := []testRecord{{LineRef: "E", StopPointRef: "F"}}
	if err := c.Save(second, "records"); err != nil {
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

	content := []testRecord{{LineRef: "A", StopPointRef: "B"}}
	if err := c.Save(content, "records"); err != nil {
		t.Fatalf("save() error = %v", err)
	}

	assertCacheFile(t, path, `[
	{
		"line": "A",
		"siri_stoppointref": "B"
	}
]`)
}

func TestCacheLoadEmptyAndMalformed(t *testing.T) {
	tests := []struct {
		name     string
		contents string
		wantNil  bool
		wantErr  bool
	}{
		{name: "zero-byte file", contents: "", wantNil: true},
		{name: "invalid JSON", contents: `[{"line":`, wantErr: true},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			c := New[testRecord](t.TempDir())
			if err := os.WriteFile(filepath.Join(c.dir, "records.json"), []byte(tt.contents), 0o600); err != nil {
				t.Fatalf("write cache file: %v", err)
			}

			got, err := c.Load("records")
			if tt.wantErr {
				if err == nil {
					t.Fatal("load() error = nil, want invalid JSON error")
				}
				return
			}
			if err != nil {
				t.Fatalf("load() error = %v", err)
			}
			if tt.wantNil && got != nil {
				t.Errorf("load() = %#v, want nil slice", got)
			}
		})
	}
}

func TestInvalidIndexLoadAndCommit(t *testing.T) {
	tests := []struct {
		name     string
		contents string
	}{
		{name: "malformed JSON", contents: `{"generation":`},
		{name: "missing generation", contents: `{}`},
		{name: "empty generation", contents: `{"generation":""}`},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			c := newLineStopCacheForTest(t)
			original := []testRecord{{LineRef: "old", StopPointRef: "generation"}}
			if err := Commit(c.dir, Entry{Name: "records", Content: original}); err != nil {
				t.Fatalf("initial commit() error = %v", err)
			}
			generation := readGenerationForTest(t, c.dir)
			dataPath := filepath.Join(c.dir, generationFileName("records", generation))
			dataBefore, err := os.ReadFile(dataPath)
			if err != nil {
				t.Fatalf("read generation file before invalid index: %v", err)
			}

			indexPath := filepath.Join(c.dir, "index.json")
			if err := os.WriteFile(indexPath, []byte(tt.contents), 0o600); err != nil {
				t.Fatalf("write invalid index: %v", err)
			}
			indexBefore, err := os.ReadFile(indexPath)
			if err != nil {
				t.Fatalf("read invalid index before failed commit: %v", err)
			}

			if _, err := c.Load("records"); err == nil {
				t.Fatal("load() error = nil, want invalid index error")
			}
			updated := []testRecord{{LineRef: "new", StopPointRef: "generation"}}
			if err := Commit(c.dir, Entry{Name: "records", Content: updated}); err == nil {
				t.Fatal("commit() error = nil, want invalid index error")
			}

			indexAfter, err := os.ReadFile(indexPath)
			if err != nil {
				t.Fatalf("read index after failed commit: %v", err)
			}
			if !bytes.Equal(indexAfter, indexBefore) {
				t.Fatalf("index after failed commit = %q, want %q", indexAfter, indexBefore)
			}
			dataAfter, err := os.ReadFile(dataPath)
			if err != nil {
				t.Fatalf("read generation file after failed commit: %v", err)
			}
			if !bytes.Equal(dataAfter, dataBefore) {
				t.Fatalf("generation file after failed commit = %q, want %q", dataAfter, dataBefore)
			}
			assertCacheDirectoryEntries(t, c.dir, "index.json", generationFileName("records", generation))
		})
	}
}

func TestLoadUnreadableIndexReturnsNil(t *testing.T) {
	c := newLineStopCacheForTest(t)
	if err := os.MkdirAll(c.dir, 0o700); err != nil {
		t.Fatalf("create cache directory: %v", err)
	}
	if err := os.Mkdir(filepath.Join(c.dir, "index.json"), 0o700); err != nil {
		t.Fatalf("create unreadable index: %v", err)
	}

	got, err := c.Load("records")
	if err != nil {
		t.Fatalf("load() error = %v, want nil for unreadable index", err)
	}
	if got != nil {
		t.Fatalf("load() = %#v, want nil for unreadable index", got)
	}
}

func TestCommitWritesGenerationAndIndex(t *testing.T) {
	c := newLineStopCacheForTest(t)
	if err := Commit(c.dir); err != nil {
		t.Fatalf("commit without entries error = %v", err)
	}
	if _, err := os.Stat(c.dir); !os.IsNotExist(err) {
		t.Fatalf("stat cache directory after empty commit = %v, want not exist", err)
	}

	content := []testRecord{{LineRef: "A", StopPointRef: "B"}}
	if err := Commit(c.dir, Entry{Name: "records", Content: content}); err != nil {
		t.Fatalf("commit() error = %v", err)
	}
	generation := readGenerationForTest(t, c.dir)

	assertCacheFile(t, filepath.Join(c.dir, "index.json"), `{"generation":"`+generation+`"}`)
	dataName := generationFileName("records", generation)
	assertCacheFile(t, filepath.Join(c.dir, dataName), `[
	{
		"line": "A",
		"siri_stoppointref": "B"
	}
]`)
	assertCacheDirectoryEntries(t, c.dir, "index.json", dataName)

	info, err := os.Stat(c.dir)
	if err != nil {
		t.Fatalf("stat cache directory: %v", err)
	}
	if got := info.Mode().Perm(); got != 0o700 {
		t.Fatalf("cache directory permissions = %o, want 700", got)
	}
}

func TestLoadPrefersCommittedGenerationOverLegacyFile(t *testing.T) {
	c := newLineStopCacheForTest(t)
	committed := []testRecord{{LineRef: "committed", StopPointRef: "generation"}}
	if err := Commit(c.dir, Entry{Name: "records", Content: committed}); err != nil {
		t.Fatalf("commit() error = %v", err)
	}
	generation := readGenerationForTest(t, c.dir)
	legacy := []testRecord{{LineRef: "legacy", StopPointRef: "file"}}
	if err := c.Save(legacy, "records"); err != nil {
		t.Fatalf("save() error = %v", err)
	}

	got, err := c.Load("records")
	if err != nil {
		t.Fatalf("load() error = %v", err)
	}
	if !reflect.DeepEqual(got, committed) {
		t.Fatalf("load() = %#v, want committed generation %#v", got, committed)
	}

	if err := os.Remove(filepath.Join(c.dir, generationFileName("records", generation))); err != nil {
		t.Fatalf("remove generation file: %v", err)
	}
	got, err = c.Load("records")
	if err != nil {
		t.Fatalf("load() with missing generation file error = %v", err)
	}
	if got != nil {
		t.Fatalf("load() with missing generation file = %#v, want nil despite legacy file", got)
	}
}

func TestLoadFallsBackToLegacyFileWithoutIndex(t *testing.T) {
	c := newLineStopCacheForTest(t)
	want := []testRecord{{LineRef: "A", StopPointRef: "B"}}
	if err := c.Save(want, "records"); err != nil {
		t.Fatalf("save() error = %v", err)
	}

	got, err := c.Load("records")
	if err != nil {
		t.Fatalf("load() error = %v", err)
	}
	if !reflect.DeepEqual(got, want) {
		t.Fatalf("load() = %#v, want legacy contents %#v", got, want)
	}
}

func TestCommitIsAtomicOnWriteError(t *testing.T) {
	c := newLineStopCacheForTest(t)
	original := []testRecord{{LineRef: "old", StopPointRef: "generation"}}
	if err := Commit(c.dir, Entry{Name: "records", Content: original}); err != nil {
		t.Fatalf("initial commit() error = %v", err)
	}
	generation := readGenerationForTest(t, c.dir)
	indexPath := filepath.Join(c.dir, "index.json")
	indexBefore, err := os.ReadFile(indexPath)
	if err != nil {
		t.Fatalf("read index before failed commit: %v", err)
	}
	dataPath := filepath.Join(c.dir, generationFileName("records", generation))
	dataBefore, err := os.ReadFile(dataPath)
	if err != nil {
		t.Fatalf("read generation file before failed commit: %v", err)
	}

	err = Commit(c.dir,
		Entry{Name: "records", Content: []testRecord{{LineRef: "new", StopPointRef: "generation"}}},
		Entry{Name: "broken", Content: make(chan int)},
	)
	if err == nil {
		t.Fatal("commit() error = nil, want JSON marshal error")
	}

	indexAfter, err := os.ReadFile(indexPath)
	if err != nil {
		t.Fatalf("read index after failed commit: %v", err)
	}
	if !bytes.Equal(indexAfter, indexBefore) {
		t.Fatalf("index after failed commit = %q, want %q", indexAfter, indexBefore)
	}
	dataAfter, err := os.ReadFile(dataPath)
	if err != nil {
		t.Fatalf("read generation file after failed commit: %v", err)
	}
	if !bytes.Equal(dataAfter, dataBefore) {
		t.Fatalf("generation file after failed commit = %q, want %q", dataAfter, dataBefore)
	}
	assertCacheDirectoryEntries(t, c.dir, "index.json", generationFileName("records", generation))

	got, err := c.Load("records")
	if err != nil {
		t.Fatalf("load() after failed commit error = %v", err)
	}
	if !reflect.DeepEqual(got, original) {
		t.Fatalf("load() after failed commit = %#v, want original %#v", got, original)
	}
}

func TestCommitCarriesForwardUnchangedFiles(t *testing.T) {
	c := newLineStopCacheForTest(t)
	records := []testRecord{{LineRef: "A", StopPointRef: "B"}}
	if err := Commit(c.dir, Entry{Name: "records", Content: records}); err != nil {
		t.Fatalf("first commit() error = %v", err)
	}
	firstGeneration := readGenerationForTest(t, c.dir)
	other := []testRecord{{LineRef: "C", StopPointRef: "D"}}
	if err := Commit(c.dir, Entry{Name: "other", Content: other}); err != nil {
		t.Fatalf("second commit() error = %v", err)
	}
	secondGeneration := readGenerationForTest(t, c.dir)
	if secondGeneration == firstGeneration {
		t.Fatal("second commit reused the first generation")
	}

	gotRecords, err := c.Load("records")
	if err != nil {
		t.Fatalf("load(records) error = %v", err)
	}
	if !reflect.DeepEqual(gotRecords, records) {
		t.Fatalf("load(records) = %#v, want %#v", gotRecords, records)
	}
	gotOther, err := c.Load("other")
	if err != nil {
		t.Fatalf("load(other) error = %v", err)
	}
	if !reflect.DeepEqual(gotOther, other) {
		t.Fatalf("load(other) = %#v, want %#v", gotOther, other)
	}
	assertCacheDirectoryEntries(t, c.dir,
		"index.json",
		generationFileName("other", secondGeneration),
		generationFileName("records", secondGeneration),
	)
}

func TestCommitMigratesLegacyFiles(t *testing.T) {
	c := newLineStopCacheForTest(t)
	legacyRecords := []testRecord{{LineRef: "old", StopPointRef: "records"}}
	legacyOther := []testRecord{{LineRef: "old", StopPointRef: "other"}}
	if err := c.Save(legacyRecords, "records"); err != nil {
		t.Fatalf("save(records) error = %v", err)
	}
	if err := c.Save(legacyOther, "other"); err != nil {
		t.Fatalf("save(other) error = %v", err)
	}
	updatedRecords := []testRecord{{LineRef: "new", StopPointRef: "records"}}
	if err := Commit(c.dir, Entry{Name: "records", Content: updatedRecords}); err != nil {
		t.Fatalf("commit() error = %v", err)
	}
	generation := readGenerationForTest(t, c.dir)

	gotRecords, err := c.Load("records")
	if err != nil {
		t.Fatalf("load(records) error = %v", err)
	}
	if !reflect.DeepEqual(gotRecords, updatedRecords) {
		t.Fatalf("load(records) = %#v, want replacement %#v", gotRecords, updatedRecords)
	}
	gotOther, err := c.Load("other")
	if err != nil {
		t.Fatalf("load(other) error = %v", err)
	}
	if !reflect.DeepEqual(gotOther, legacyOther) {
		t.Fatalf("load(other) = %#v, want migrated legacy contents %#v", gotOther, legacyOther)
	}
	assertCacheDirectoryEntries(t, c.dir,
		"index.json",
		generationFileName("other", generation),
		generationFileName("records", generation),
	)
	for _, name := range []string{"records.json", "other.json"} {
		if _, err := os.Stat(filepath.Join(c.dir, name)); !os.IsNotExist(err) {
			t.Errorf("stat legacy file %q = %v, want not exist", name, err)
		}
	}
}

func TestCommitRemovesStaleGenerations(t *testing.T) {
	c := newLineStopCacheForTest(t)
	first := []testRecord{{LineRef: "first", StopPointRef: "generation"}}
	if err := Commit(c.dir, Entry{Name: "records", Content: first}); err != nil {
		t.Fatalf("first commit() error = %v", err)
	}
	firstGeneration := readGenerationForTest(t, c.dir)
	second := []testRecord{{LineRef: "second", StopPointRef: "generation"}}
	if err := Commit(c.dir, Entry{Name: "records", Content: second}); err != nil {
		t.Fatalf("second commit() error = %v", err)
	}
	secondGeneration := readGenerationForTest(t, c.dir)

	currentName := generationFileName("records", secondGeneration)
	assertCacheDirectoryEntries(t, c.dir, "index.json", currentName)
	if _, err := os.Stat(filepath.Join(c.dir, generationFileName("records", firstGeneration))); !os.IsNotExist(err) {
		t.Fatalf("stat stale generation file = %v, want not exist", err)
	}
	got, err := c.Load("records")
	if err != nil {
		t.Fatalf("load() error = %v", err)
	}
	if !reflect.DeepEqual(got, second) {
		t.Fatalf("load() = %#v, want current generation %#v", got, second)
	}
}

func readGenerationForTest(t *testing.T, dir string) string {
	t.Helper()
	contents, err := os.ReadFile(filepath.Join(dir, "index.json"))
	if err != nil {
		t.Fatalf("read cache index: %v", err)
	}
	var index struct {
		Generation string `json:"generation"`
	}
	if err := json.Unmarshal(contents, &index); err != nil {
		t.Fatalf("decode cache index: %v", err)
	}
	if index.Generation == "" {
		t.Fatal("cache index generation is empty")
	}
	return index.Generation
}

func assertCacheDirectoryEntries(t *testing.T, dir string, want ...string) {
	t.Helper()
	entries, err := os.ReadDir(dir)
	if err != nil {
		t.Fatalf("read cache directory: %v", err)
	}
	got := make([]string, 0, len(entries))
	for _, entry := range entries {
		got = append(got, entry.Name())
	}
	if len(got) != len(want) {
		t.Fatalf("cache directory entries = %v, want %v", got, want)
	}
	for _, name := range want {
		found := false
		for _, candidate := range got {
			if candidate == name {
				found = true
				break
			}
		}
		if !found {
			t.Fatalf("cache directory entries = %v, want %v", got, want)
		}
	}
}

func newLineStopCacheForTest(t *testing.T) *Cache[testRecord] {
	t.Helper()
	return New[testRecord](filepath.Join(t.TempDir(), "cache"))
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
