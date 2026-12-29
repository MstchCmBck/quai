package departures

import (
	"context"
	"encoding/json/v2"
	"fmt"
	"net/http"
	"os"
	"path/filepath"
	"time"
)

const idfmProviderName = "idfm"

// httpClient is the client used for every outbound request so tests can
// substitute a fake transport. Do not mutate outside tests.
var httpClient = &http.Client{Timeout: 30 * time.Second}

// fetchDataset GETs url and decodes a JSON array of T.
func fetchDataset[T any](ctx context.Context, url string) ([]T, error) {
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

// cacheDir returns os.UserCacheDir()/quai/<provider>.
func cacheDir(provider string) (string, error) {
	cachepath, err := os.UserCacheDir()
	if err != nil {
		return "", err
	}
	return filepath.Join(cachepath, "quai", provider), nil
}
