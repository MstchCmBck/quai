package departures

import (
	"context"
	"encoding/json/jsontext"
	"encoding/json/v2"
	"errors"
	"fmt"
	"net/http"
	"os"
	"path/filepath"
	"time"
)

// httpClient is the client used for every outbound request so tests can
// substitute a fake transport. Do not mutate outside tests.
var httpClient = &http.Client{Timeout: 30 * time.Second}

type cache[T any] struct {
	dir string
}

func newCache[T any]() (cache[T], error) {
	cachepath, err := os.UserCacheDir()
	if err != nil {
		return cache[T]{}, err
	}
	path := filepath.Join(cachepath, "quai")
	return cache[T]{dir: path}, nil
}

func (c cache[T]) load(filename string) ([]T, error) {
	filepath := filepath.Join(c.dir, filename+".json")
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

func (c cache[T]) fetch(url string, ctx context.Context) ([]T, error) {
	var records []T
	req, err := http.NewRequestWithContext(
		ctx,
		http.MethodGet,
		url,
		nil)
	if err != nil {
		return nil, err
	}

	response, err := httpClient.Do(req)
	if err != nil {
		return nil, err
	}
	defer response.Body.Close()

	if response.StatusCode != http.StatusOK {
		err := fmt.Errorf("Unexpected HTTP status: %d", response.StatusCode)
		return nil, err
	}

	err = json.UnmarshalRead(response.Body, &records)
	if err != nil {
		return nil, err
	}

	return records, nil
}

func (c cache[T]) save(content []T, filename string) error {
	b, err := json.Marshal(content, jsontext.Multiline(true))
	if err != nil {
		return err
	}

	err = os.MkdirAll(c.dir, 0o700)
	if err != nil {
		return err
	}

	fname := filepath.Join(c.dir, filename+".json")
	tmp, err := os.CreateTemp(c.dir, ".tmp-*")
	if err != nil {
		return err
	}
	tmpPath := tmp.Name()
	defer os.Remove(tmpPath)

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
