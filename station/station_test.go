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

func TestFetcherJoinsRealtimeLineStopRelations(t *testing.T) {
	t.Setenv("HOME", t.TempDir())
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		switch r.URL.Path {
		case "/arrets":
			_, _ = w.Write([]byte(`[
				{"arrid":"473921","arrname":"Châtelet - Les Halles","zdaid":"zone-a"},
				{"arrid":"473990","arrname":"Châtelet - Les Halles","zdaid":"zone-b"}
			]`))
		case "/arrets-lignes":
			_, _ = w.Write([]byte(`[
				{"line":"STIF:Line::C01742:","siri_stoppointref":"STIF:StopPoint:Q:473921:"},
				{"line":"STIF:Line::C01743:","siri_stoppointref":"STIF:StopPoint:Q:473990:"}
			]`))
		default:
			http.NotFound(w, r)
		}
	}))
	defer server.Close()

	cache, err := NewCache()
	if err != nil {
		t.Fatalf("NewCache() error = %v", err)
	}
	fetcher := Fetcher{Client: server.Client(), URL: server.URL + "/arrets", LineURL: server.URL + "/arrets-lignes", Cache: cache}
	if err := fetcher.FetchAndCache(context.Background()); err != nil {
		t.Fatalf("FetchAndCache() error = %v", err)
	}
	stations, err := cache.Load()
	if err != nil {
		t.Fatalf("Load() error = %v", err)
	}
	if len(stations) != 2 {
		t.Fatalf("cached stations = %#v, want 2", stations)
	}
	if !reflect.DeepEqual(stations[0].LineRefs, []string{"STIF:Line::C01742:"}) {
		t.Fatalf("first station line refs = %#v", stations[0].LineRefs)
	}
	if !reflect.DeepEqual(stations[1].LineRefs, []string{"STIF:Line::C01743:"}) {
		t.Fatalf("second station line refs = %#v", stations[1].LineRefs)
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

func TestResolveStationName(t *testing.T) {
	stations := []Station{
		{ID: "473921", Name: "Châtelet - Les Halles"},
		{ID: "12345", Name: "Gare de Lyon"},
		{ID: "67890", Name: "Châtelet"},
	}

	tests := []struct {
		name      string
		input     string
		want      string
		wantError string
	}{
		{name: "accents and punctuation", input: "Chatelet les Halles", want: "STIF:StopPoint:Q:473921:"},
		{name: "case insensitive", input: "GARE DE LYON", want: "STIF:StopPoint:Q:12345:"},
		{name: "exact name", input: "Châtelet", want: "STIF:StopPoint:Q:67890:"},
		{name: "unknown", input: "Unknown", wantError: "not found"},
		{name: "empty", input: " - ", wantError: "empty"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			got, err := ResolveStationName(stations, tt.input)
			if tt.wantError != "" {
				if err == nil || !strings.Contains(err.Error(), tt.wantError) {
					t.Fatalf("ResolveStationName() error = %v, want error containing %q", err, tt.wantError)
				}
				return
			}
			if err != nil {
				t.Fatalf("ResolveStationName() error = %v", err)
			}
			if got != tt.want {
				t.Fatalf("ResolveStationName() = %q, want %q", got, tt.want)
			}
		})
	}
}

func TestResolveStationNameRejectsAmbiguousName(t *testing.T) {
	stations := []Station{
		{ID: "473921", Name: "Châtelet - Les Halles"},
		{ID: "473990", Name: "Chatelet les Halles"},
	}
	_, err := ResolveStationName(stations, "chatelet-les-halles")
	if err == nil || !strings.Contains(err.Error(), "ambiguous") {
		t.Fatalf("ResolveStationName() error = %v, want ambiguity error", err)
	}
}

func TestResolveStationNameForLine(t *testing.T) {
	stations := []Station{
		{ID: "473921", Name: "Châtelet - Les Halles", LineRefs: []string{"STIF:Line::C01742:"}},
		{ID: "473990", Name: "Châtelet - Les Halles", LineRefs: []string{"STIF:Line::C01743:"}},
	}
	got, err := ResolveStationNameForLine(stations, "Chatelet les Halles", "IDFM:C01742")
	if err != nil {
		t.Fatalf("ResolveStationNameForLine() error = %v", err)
	}
	if got != "STIF:StopPoint:Q:473921:" {
		t.Fatalf("ResolveStationNameForLine() = %q, want %q", got, "STIF:StopPoint:Q:473921:")
	}
	if _, err := ResolveStationNameForLine(stations, "Chatelet les Halles", "STIF:Line::C99999:"); err == nil || !strings.Contains(err.Error(), "not served") {
		t.Fatalf("ResolveStationNameForLine() error = %v, want not-served error", err)
	}
}

func TestResolveStationNameForLineRejectsAmbiguousZone(t *testing.T) {
	stations := []Station{
		{ID: "473921", Name: "Châtelet - Les Halles", ZoneID: "45102", LineRefs: []string{"STIF:Line::C01742:"}},
		{ID: "473990", Name: "Châtelet - Les Halles", ZoneID: "45102", LineRefs: []string{"STIF:Line::C01742:"}},
	}
	_, err := ResolveStationNameForLine(stations, "Chatelet les Halles", "STIF:Line::C01742:")
	if err == nil || !strings.Contains(err.Error(), "ambiguous") {
		t.Fatalf("ResolveStationNameForLine() error = %v, want ambiguity error", err)
	}
}

func TestParseLineRef(t *testing.T) {
	for input, want := range map[string]string{
		"STIF:Line::C01742:": "STIF:Line::C01742:",
		"IDFM:C01742":        "STIF:Line::C01742:",
		"idfm:c01742":        "STIF:Line::C01742:",
		"stif:line::c01742:": "STIF:Line::C01742:",
		"c01742":             "STIF:Line::C01742:",
	} {
		got, ok := ParseLineRef(input)
		if !ok || got != want {
			t.Fatalf("ParseLineRef(%q) = %q, %v; want %q, true", input, got, ok, want)
		}
	}
	if _, ok := ParseLineRef("Nord"); ok {
		t.Fatal("ParseLineRef() accepted an ordinary direction label")
	}
}

func TestStationStopPointIDAcceptsPRIMIdentifier(t *testing.T) {
	const id = "STIF:StopPoint:Q:473921:"
	if got := (Station{ID: id}).StopPointID(); got != id {
		t.Fatalf("StopPointID() = %q, want %q", got, id)
	}
}
