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
	filepath := filepath.Join(c.dir, filename)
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
	client := http.Client{Timeout: 30 * time.Second}

	var records []T
	req, err := http.NewRequestWithContext(
		ctx,
		http.MethodGet,
		url,
		nil)
	if err != nil {
		return nil, err
	}

	response, err := client.Do(req)
	if err != nil {
		return nil, err
	}
	defer response.Body.Close()

	if response.StatusCode != http.StatusOK {
		err := fmt.Errorf("Unexpected HTTP status: ", response.StatusCode)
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

	dir := filepath.Dir(c.dir)
	err = os.MkdirAll(dir, 0o700)
	if err != nil {
		return err
	}

	fname := filepath.Join(c.dir, filename+".json")
	file, err := os.Create(fname)
	if err != nil {
		return err
	}
	defer file.Close()

	err = file.Chmod(0o600)
	if err != nil {
		return err
	}

	_, err = file.Write(b)
	return nil
}
