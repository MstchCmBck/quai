// Package cache is a generic, provider-agnostic JSON file cache. It performs no HTTP and knows nothing about transit data.
//
// Commit publishes a group of files as one generation by renaming index.json
// last. Publication is all-or-nothing for the committed group: failed commits
// remove partial files and leave the previous generation intact. Save is the
// legacy single-file writer and does not provide that consistency; callers
// needing a consistent group must use Commit. Once an index exists, Load
// ignores legacy files written by Save.
//
// Commit supports only one writer at a time. Readers that straddle a swap are
// unsupported: Load reads the index and data separately, and cleanup after the
// swap can remove files resolved through an older index. Separate Load calls
// can observe different generations during a concurrent swap.
package cache

import (
	"crypto/rand"
	"encoding/hex"
	"encoding/json/jsontext"
	"encoding/json/v2"
	"errors"
	"os"
	"path/filepath"
	"strings"
)

// Entry is one file in a committed cache generation.
type Entry struct {
	Name    string // file stem, e.g. "stations"
	Content any    // JSON-marshalled as a multiline array/object
}

type Cache[T any] struct{ dir string }

type cacheIndex struct {
	Generation string `json:"generation"`
}

type indexReadError struct{ err error }

func (e *indexReadError) Error() string { return e.err.Error() }
func (e *indexReadError) Unwrap() error { return e.err }

// New returns a cache storing JSON files under dir.
func New[T any](dir string) *Cache[T] {
	return &Cache[T]{dir: dir}
}

// Load decodes the named file from the current committed generation. Without
// an index it decodes legacy dir/name.json. A missing, empty, or unreadable
// data file yields (nil, nil); malformed JSON is an error. If the index exists
// but the generation file is missing, Load returns (nil, nil) without falling
// back to the legacy file.
func (c *Cache[T]) Load(name string) ([]T, error) {
	generation, indexed, err := readIndex(c.dir)
	if err != nil {
		if _, ok := errors.AsType[*indexReadError](err); ok {
			return nil, nil
		}
		return nil, err
	}

	filename := name + ".json"
	if indexed {
		filename = generationFileName(name, generation)
	}
	contents, err := os.ReadFile(filepath.Join(c.dir, filename))
	if err != nil || len(contents) == 0 {
		var r []T
		return r, nil
	}

	var li []T
	err = json.Unmarshal(contents, &li)
	if err != nil {
		return nil, err
	}
	return li, nil
}

// Save writes dir/name.json atomically: MkdirAll(dir, 0o700), temp file
// ".tmp-*" chmod 0o600, then rename. On any error no temp file is left behind.
// It is the legacy single-file writer; callers needing consistency across files
// must use Commit. Once an index exists, Load ignores files written by Save.
func (c *Cache[T]) Save(content []T, name string) error {
	b, err := json.Marshal(content, jsontext.Multiline(true))
	if err != nil {
		return err
	}

	err = os.MkdirAll(c.dir, 0o700)
	if err != nil {
		return err
	}

	fname := filepath.Join(c.dir, name+".json")
	tmp, err := os.CreateTemp(c.dir, ".tmp-*")
	if err != nil {
		return err
	}
	tmpPath := tmp.Name()
	defer func() {
		_ = os.Remove(tmpPath)
	}()

	if err := tmp.Chmod(0o600); err != nil {
		if closeErr := tmp.Close(); closeErr != nil {
			return errors.Join(err, closeErr)
		}
		return err
	}
	if _, err := tmp.Write(b); err != nil {
		if closeErr := tmp.Close(); closeErr != nil {
			return errors.Join(err, closeErr)
		}
		return err
	}
	if err := tmp.Close(); err != nil {
		return err
	}
	if err := os.Rename(tmpPath, fname); err != nil {
		return err
	}

	return nil
}

// Commit writes entries (plus files carried forward from the current
// generation) as one generation and publishes the group all-or-nothing by
// atomically replacing dir/index.json. On any error before the swap, the
// partial files are removed and the previous generation remains fully intact.
// Stale generations and legacy <name>.json files are removed best-effort after
// the swap. Commit with no entries is a no-op.
//
// Commit supports only one writer at a time. A reader that straddles the swap
// is unsupported: Load reads the index and data separately, and cleanup after
// the swap can remove files resolved through an older index. Separate Load
// calls can observe different generations during a concurrent swap.
func Commit(dir string, entries ...Entry) (retErr error) {
	if len(entries) == 0 {
		return nil
	}

	if err := os.MkdirAll(dir, 0o700); err != nil {
		return err
	}
	currentGeneration, _, err := readIndex(dir)
	if err != nil {
		return err
	}
	generation, err := newGeneration()
	if err != nil {
		return err
	}
	for generation == currentGeneration {
		generation, err = newGeneration()
		if err != nil {
			return err
		}
	}

	var writtenFiles []string
	published := false
	defer func() {
		if published {
			return
		}
		for _, path := range writtenFiles {
			if err := os.Remove(path); err != nil && !errors.Is(err, os.ErrNotExist) {
				retErr = errors.Join(retErr, err)
			}
		}
	}()

	replacements := make(map[string]struct{}, len(entries))
	for _, entry := range entries {
		replacements[entry.Name] = struct{}{}
		contents, err := json.Marshal(entry.Content, jsontext.Multiline(true))
		if err != nil {
			return err
		}
		filename := generationFileName(entry.Name, generation)
		if err := writeFileAtomic(dir, filename, contents); err != nil {
			return err
		}
		writtenFiles = append(writtenFiles, filepath.Join(dir, filename))
	}

	carried, err := carryForward(dir, currentGeneration, generation, replacements)
	writtenFiles = append(writtenFiles, carried...)
	if err != nil {
		return err
	}
	if err := writeIndex(dir, generation); err != nil {
		return err
	}
	published = true
	cleanupGenerations(dir, generation)
	return nil
}

func newGeneration() (string, error) {
	var id [16]byte
	if _, err := rand.Read(id[:]); err != nil {
		return "", err
	}
	return hex.EncodeToString(id[:]), nil
}

func generationFileName(name, generation string) string {
	return name + "." + generation + ".json"
}

func readIndex(dir string) (string, bool, error) {
	contents, err := os.ReadFile(filepath.Join(dir, "index.json"))
	if err != nil {
		if errors.Is(err, os.ErrNotExist) {
			return "", false, nil
		}
		return "", true, &indexReadError{err: err}
	}

	var index cacheIndex
	if err := json.Unmarshal(contents, &index); err != nil {
		return "", true, err
	}
	if index.Generation == "" {
		return "", true, errors.New("cache index has an empty generation")
	}
	return index.Generation, true, nil
}

func writeIndex(dir, generation string) error {
	contents, err := json.Marshal(cacheIndex{Generation: generation})
	if err != nil {
		return err
	}
	return writeFileAtomic(dir, "index.json", contents)
}

func writeFileAtomic(dir, name string, contents []byte) error {
	tmp, err := os.CreateTemp(dir, ".tmp-*")
	if err != nil {
		return err
	}
	tmpPath := tmp.Name()
	defer func() {
		_ = os.Remove(tmpPath)
	}()

	if err := tmp.Chmod(0o600); err != nil {
		if closeErr := tmp.Close(); closeErr != nil {
			return errors.Join(err, closeErr)
		}
		return err
	}
	if _, err := tmp.Write(contents); err != nil {
		if closeErr := tmp.Close(); closeErr != nil {
			return errors.Join(err, closeErr)
		}
		return err
	}
	if err := tmp.Close(); err != nil {
		return err
	}
	if err := os.Rename(tmpPath, filepath.Join(dir, name)); err != nil {
		return err
	}
	return nil
}

func carryForward(dir, currentGeneration, newGeneration string, replacements map[string]struct{}) ([]string, error) {
	entries, err := os.ReadDir(dir)
	if err != nil {
		return nil, err
	}

	var written []string
	for _, entry := range entries {
		if entry.IsDir() {
			continue
		}

		name := entry.Name()
		var stem string
		if currentGeneration == "" {
			if name == "index.json" || !strings.HasSuffix(name, ".json") || isGenerationFile(name) {
				continue
			}
			stem = strings.TrimSuffix(name, ".json")
		} else {
			suffix := "." + currentGeneration + ".json"
			if !strings.HasSuffix(name, suffix) {
				continue
			}
			stem = strings.TrimSuffix(name, suffix)
		}
		if stem == "" {
			continue
		}
		if _, replaced := replacements[stem]; replaced {
			continue
		}

		contents, err := os.ReadFile(filepath.Join(dir, name))
		if err != nil {
			return written, err
		}
		filename := generationFileName(stem, newGeneration)
		if err := writeFileAtomic(dir, filename, contents); err != nil {
			return written, err
		}
		written = append(written, filepath.Join(dir, filename))
	}
	return written, nil
}

func isGenerationFile(name string) bool {
	if !strings.HasSuffix(name, ".json") {
		return false
	}
	stem := strings.TrimSuffix(name, ".json")
	dot := strings.LastIndexByte(stem, '.')
	if dot <= 0 || len(stem)-dot-1 != 32 {
		return false
	}
	_, err := hex.DecodeString(stem[dot+1:])
	return err == nil
}

func cleanupGenerations(dir, currentGeneration string) {
	entries, err := os.ReadDir(dir)
	if err != nil {
		return
	}
	currentSuffix := "." + currentGeneration + ".json"
	for _, entry := range entries {
		name := entry.Name()
		if entry.IsDir() || name == "index.json" || !strings.HasSuffix(name, ".json") || strings.HasSuffix(name, currentSuffix) {
			continue
		}
		_ = os.Remove(filepath.Join(dir, name))
	}
}
