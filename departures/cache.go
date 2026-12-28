package departures

import (
	"context"
	"encoding/json/jsontext"
	"encoding/json/v2"
	"errors"
	"net/http"
	"net/url"
	"os"
	"path/filepath"
	"time"
)

type cache[T any] struct {
	filepath    string
	datasetname string
}

func newCache[T any](filename, datasetname string) (cache[T], error) {
	cachepath, err := os.UserCacheDir()
	if err != nil {
		return cache[T]{}, err
	}
	path := filepath.Join(cachepath, "quai", filename+".json")
	return cache[T]{filepath: path, datasetname: datasetname}, nil
}

func (c cache[T]) load() ([]T, error) {
	contents, err := os.ReadFile(c.filepath)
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

func (c cache[T]) fetch(ctx context.Context) error {
	client := http.Client{Timeout: 30 * time.Second}

	requesturl, err := url.JoinPath(
		"https://data.iledefrance-mobilites.fr/api/explore/v2.1/",
		"catalog/datasets",
		c.datasetname,
		"exports",
		"json")
	if err != nil {
		return err
	}

	var records []T
	req, err := http.NewRequestWithContext(
		ctx,
		http.MethodGet,
		requesturl,
		nil)
	if err != nil {
		return err
	}

	response, err := client.Do(req)
	if err != nil {
		return err
	}
	defer response.Body.Close()

	if response.StatusCode != http.StatusOK {
		err := errors.New("Unexpected HTTP status: ")
		return err
	}

	err = json.UnmarshalRead(response.Body, &records)
	if err != nil {
		return err
	}

	c.save(records)

	return err
}

func (c cache[T]) save(content []T) error {
	b, err := json.Marshal(content, jsontext.Multiline(true))
	if err != nil {
		return err
	}

	dir := filepath.Dir(c.filepath)
	err = os.MkdirAll(dir, 0o700)
	if err != nil {
		return err
	}

	file, err := os.Create(c.filepath)
	if err != nil {
		return err
	}

	err = file.Chmod(0o600)
	if err != nil {
		return err
	}

	_, err = file.Write(b)
	return nil
}
