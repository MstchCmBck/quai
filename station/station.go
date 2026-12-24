// Package station downloads and caches the Île-de-France Mobilités stop
// referential used by quai's station-related commands.
package station

import (
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"os"
	"path/filepath"
	"sort"
	"strings"
	"time"
)

const (
	// DatasetURL is the official IDFM open-data export for the stop referential.
	DatasetURL = "https://data.iledefrance-mobilites.fr/api/explore/v2.1/catalog/datasets/arrets/exports/json"
	cacheFile  = "stations.json"
)

// Station is a stop in the IDFM referential.
type Station struct {
	ID     string `json:"id"`
	Name   string `json:"name"`
	Type   string `json:"type"`
	Town   string `json:"town"`
	ZoneID string `json:"zone_id"`
}

// datasetRecord mirrors the fields used from the IDFM JSON export.
type datasetRecord struct {
	ID     string `json:"arrid"`
	Name   string `json:"arrname"`
	Type   string `json:"arrtype"`
	Town   string `json:"arrtown"`
	ZoneID string `json:"zdaid"`
}

func (r datasetRecord) station() Station {
	return Station{ID: r.ID, Name: r.Name, Type: r.Type, Town: r.Town, ZoneID: r.ZoneID}
}

// Cache stores the station referential below the user's home directory.
type Cache struct {
	path string
}

// NewCache creates a cache at ~/.local/cache/quai/stations.json.
func NewCache() (*Cache, error) {
	homeDir, err := os.UserHomeDir()
	if err != nil {
		return nil, fmt.Errorf("find home directory: %w", err)
	}

	return &Cache{path: filepath.Join(homeDir, ".local", "cache", "quai", cacheFile)}, nil
}

// Path returns the cached referential file path.
func (c *Cache) Path() string {
	return c.path
}

// Load reads the cached station referential.
func (c *Cache) Load() ([]Station, error) {
	contents, err := os.ReadFile(c.path)
	if err != nil {
		return nil, fmt.Errorf("read station cache %q: %w", c.path, err)
	}

	var stations []Station
	if err := json.Unmarshal(contents, &stations); err != nil {
		return nil, fmt.Errorf("decode station cache %q: %w", c.path, err)
	}
	return stations, nil
}

// Save atomically replaces the cached station referential.
func (c *Cache) Save(stations []Station) error {
	contents, err := json.MarshalIndent(stations, "", "  ")
	if err != nil {
		return fmt.Errorf("encode station cache: %w", err)
	}
	contents = append(contents, '\n')

	dir := filepath.Dir(c.path)
	if err := os.MkdirAll(dir, 0o700); err != nil {
		return fmt.Errorf("create station cache directory: %w", err)
	}

	tmp, err := os.CreateTemp(dir, ".stations-*.tmp")
	if err != nil {
		return fmt.Errorf("create temporary station cache: %w", err)
	}
	tmpPath := tmp.Name()
	defer os.Remove(tmpPath)

	if err := tmp.Chmod(0o600); err != nil {
		_ = tmp.Close()
		return fmt.Errorf("set station cache permissions: %w", err)
	}
	if _, err := tmp.Write(contents); err != nil {
		_ = tmp.Close()
		return fmt.Errorf("write station cache: %w", err)
	}
	if err := tmp.Close(); err != nil {
		return fmt.Errorf("close station cache: %w", err)
	}
	if err := os.Rename(tmpPath, c.path); err != nil {
		return fmt.Errorf("replace station cache: %w", err)
	}
	return nil
}

// Fetcher downloads and caches a station referential.
type Fetcher struct {
	Client *http.Client
	URL    string
	Cache  *Cache
}

// FetchAndCache downloads the official referential into the default cache.
// A nil client uses an HTTP client with a 30-second timeout.
func FetchAndCache(ctx context.Context, client *http.Client) error {
	cache, err := NewCache()
	if err != nil {
		return err
	}
	if client == nil {
		client = &http.Client{Timeout: 30 * time.Second}
	}

	fetcher := Fetcher{Client: client, URL: DatasetURL, Cache: cache}
	return fetcher.FetchAndCache(ctx)
}

// FetchAndCache downloads the configured referential into the configured cache.
func (f Fetcher) FetchAndCache(ctx context.Context) error {
	if f.Cache == nil {
		return fmt.Errorf("station cache is not configured")
	}
	if f.URL == "" {
		return fmt.Errorf("station dataset URL is not configured")
	}
	client := f.Client
	if client == nil {
		client = &http.Client{Timeout: 30 * time.Second}
	}

	req, err := http.NewRequestWithContext(ctx, http.MethodGet, f.URL, nil)
	if err != nil {
		return fmt.Errorf("create station referential request: %w", err)
	}
	resp, err := client.Do(req)
	if err != nil {
		return fmt.Errorf("fetch station referential: %w", err)
	}
	defer resp.Body.Close()

	if resp.StatusCode != http.StatusOK {
		return fmt.Errorf("fetch station referential: unexpected HTTP status %s", resp.Status)
	}

	var records []datasetRecord
	if err := json.NewDecoder(resp.Body).Decode(&records); err != nil {
		return fmt.Errorf("decode station referential: %w", err)
	}

	stations := make([]Station, 0, len(records))
	for _, record := range records {
		if record.ID == "" || record.Name == "" {
			continue
		}
		stations = append(stations, record.station())
	}
	if len(stations) == 0 {
		return fmt.Errorf("station referential contains no usable stops")
	}

	return f.Cache.Save(stations)
}

// Completions returns sorted, unique station names matching toComplete.
// Matching is case-insensitive and uses a prefix, as expected by Cobra.
func Completions(stations []Station, toComplete string) []string {
	prefix := strings.ToLower(toComplete)
	seen := make(map[string]struct{})
	names := make([]string, 0)
	for _, station := range stations {
		if station.Name == "" || !strings.HasPrefix(strings.ToLower(station.Name), prefix) {
			continue
		}
		if _, ok := seen[station.Name]; ok {
			continue
		}
		seen[station.Name] = struct{}{}
		names = append(names, station.Name)
	}

	sort.Slice(names, func(i, j int) bool {
		left, right := strings.ToLower(names[i]), strings.ToLower(names[j])
		if left == right {
			return names[i] < names[j]
		}
		return left < right
	})
	return names
}
