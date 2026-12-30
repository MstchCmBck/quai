// Package cache is a generic, provider-agnostic JSON file cache. It performs no HTTP and knows nothing about transit data.
package cache

import (
	"encoding/json/jsontext"
	"encoding/json/v2"
	"errors"
	"os"
	"path/filepath"
)

type Cache[T any] struct{ dir string }

// New returns a cache storing JSON files under dir.
func New[T any](dir string) *Cache[T] {
	return &Cache[T]{dir: dir}
}

// Load decodes dir/name.json. A missing, empty, or unreadable-as-empty file
// yields (nil, nil); malformed JSON is an error.
func (c *Cache[T]) Load(name string) ([]T, error) {
	filepath := filepath.Join(c.dir, name+".json")
	contents, err := os.ReadFile(filepath)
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
