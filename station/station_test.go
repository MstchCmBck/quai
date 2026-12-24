package station

import (
	"context"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"reflect"
	"strings"
	"testing"
)

func TestCachePathAndRoundTrip(t *testing.T) {
	home := t.TempDir()
	t.Setenv("HOME", home)
	cache, err := NewCache()
	if err != nil {
		t.Fatalf("NewCache() error = %v", err)
	}
	wantPath := filepath.Join(home, ".local", "cache", "quai", "stations.json")
	if cache.Path() != wantPath {
		t.Fatalf("Path() = %q, want %q", cache.Path(), wantPath)
	}

	want := []Station{{ID: "1", Name: "Châtelet", Type: "rail", Town: "Paris", ZoneID: "2"}}
	if err := cache.Save(want); err != nil {
		t.Fatalf("Save() error = %v", err)
	}
	got, err := cache.Load()
	if err != nil {
		t.Fatalf("Load() error = %v", err)
	}
	if !reflect.DeepEqual(got, want) {
		t.Fatalf("Load() = %#v, want %#v", got, want)
	}
	info, err := os.Stat(wantPath)
	if err != nil {
		t.Fatalf("stat cache: %v", err)
	}
	if got := info.Mode().Perm(); got != 0o600 {
		t.Fatalf("cache permissions = %o, want 600", got)
	}
}

func TestFetcherFetchesAndCachesIDFMRecords(t *testing.T) {
	t.Setenv("HOME", t.TempDir())
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Method != http.MethodGet {
			t.Errorf("method = %s, want GET", r.Method)
		}
		w.Header().Set("Content-Type", "application/json")
		_, _ = w.Write([]byte(`[
			{"arrid":"1","arrname":"Châtelet","arrtype":"rail","arrtown":"Paris","zdaid":"zone-1","ignored":"value"},
			{"arrid":"2","arrname":"Gare de Lyon","arrtype":"metro","arrtown":"Paris","zdaid":"zone-2"},
			{"arrid":"","arrname":"Incomplete"}
		]`))
	}))
	defer server.Close()

	cache, err := NewCache()
	if err != nil {
		t.Fatalf("NewCache() error = %v", err)
	}
	fetcher := Fetcher{Client: server.Client(), URL: server.URL, Cache: cache}
	if err := fetcher.FetchAndCache(context.Background()); err != nil {
		t.Fatalf("FetchAndCache() error = %v", err)
	}

	got, err := cache.Load()
	if err != nil {
		t.Fatalf("Load() error = %v", err)
	}
	want := []Station{
		{ID: "1", Name: "Châtelet", Type: "rail", Town: "Paris", ZoneID: "zone-1"},
		{ID: "2", Name: "Gare de Lyon", Type: "metro", Town: "Paris", ZoneID: "zone-2"},
	}
	if !reflect.DeepEqual(got, want) {
		t.Fatalf("cached stations = %#v, want %#v", got, want)
	}
}

func TestFetcherDoesNotReplaceCacheOnHTTPError(t *testing.T) {
	t.Setenv("HOME", t.TempDir())
	cache, err := NewCache()
	if err != nil {
		t.Fatalf("NewCache() error = %v", err)
	}
	original := []Station{{ID: "old", Name: "Old station"}}
	if err := cache.Save(original); err != nil {
		t.Fatalf("Save() error = %v", err)
	}
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		http.Error(w, "unavailable", http.StatusServiceUnavailable)
	}))
	defer server.Close()

	fetcher := Fetcher{Client: server.Client(), URL: server.URL, Cache: cache}
	err = fetcher.FetchAndCache(context.Background())
	if err == nil || !strings.Contains(err.Error(), "503") {
		t.Fatalf("FetchAndCache() error = %v, want HTTP 503 error", err)
	}
	got, loadErr := cache.Load()
	if loadErr != nil {
		t.Fatalf("Load() error = %v", loadErr)
	}
	if !reflect.DeepEqual(got, original) {
		t.Fatalf("cache changed after failed fetch: %#v", got)
	}
}

func TestCompletions(t *testing.T) {
	stations := []Station{
		{Name: "Gare de Lyon"},
		{Name: "Châtelet"},
		{Name: "Châtelet - Les Halles"},
		{Name: "Austerlitz"},
		{Name: ""},
	}
	got := Completions(stations, "CHÂ")
	want := []string{"Châtelet", "Châtelet - Les Halles"}
	if !reflect.DeepEqual(got, want) {
		t.Fatalf("Completions() = %#v, want %#v", got, want)
	}
}
