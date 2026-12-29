package departures

import (
	"context"
	"net/http"
	"os"
	"path/filepath"
	"reflect"
	"strings"
	"testing"
)

// The cache-miss path and initArrets/initLineStop fetch hard-coded remote URLs
// without injectable HTTP clients or base URLs, so only local cache and error
// paths are exercised here.
func TestUnwrapStopPointRef(t *testing.T) {
	tests := []struct {
		name string
		ref  string
		want string
	}{
		{name: "wrapped", ref: "STIF:StopPoint:Q:stop-1:", want: "stop-1"},
		{name: "bare", ref: "stop-1", want: "stop-1"},
		{name: "prefix only", ref: "STIF:StopPoint:Q:stop-1", want: "stop-1"},
		{name: "suffix only", ref: "stop-1:", want: "stop-1"},
		{name: "empty", ref: "", want: ""},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			if got := unwrapStopPointRef(tt.ref); got != tt.want {
				t.Errorf("unwrapStopPointRef(%q) = %q, want %q", tt.ref, got, tt.want)
			}
		})
	}
}

func TestStationString(t *testing.T) {
	tests := []struct {
		name    string
		station Station
		want    string
	}{
		{name: "named", station: Station{Name: "Central"}, want: "Central"},
		{name: "empty", station: Station{}, want: ""},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			if got := tt.station.String(); got != tt.want {
				t.Errorf("station.String() = %q, want %q", got, tt.want)
			}
		})
	}
}

func TestWrapStopArea(t *testing.T) {
	tests := []struct {
		name string
		id   string
		want string
	}{
		{name: "identifier", id: "area-1", want: "STIF:StopArea:SP:area-1:"},
		{name: "empty identifier", id: "", want: "STIF:StopArea:SP::"},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			if got := wrapStopArea(tt.id); got != tt.want {
				t.Errorf("wrapStopArea() = %q, want %q", got, tt.want)
			}
		})
	}
}

func TestGenerateStations(t *testing.T) {
	tests := []struct {
		name   string
		arrets []arretJson
		lines  []lineStopRecord
		want   []stationJson
	}{
		{
			name: "nil input",
			want: []stationJson{},
		},
		{
			name:   "empty input",
			arrets: []arretJson{},
			lines:  []lineStopRecord{},
			want:   []stationJson{},
		},
		{
			name: "groups deduplicates and preserves order",
			arrets: []arretJson{
				{StopPointRef: "stop-1", StopAreaRef: "area-1", Name: "Central", Type: "stop_area", Town: "Paris"},
				{StopPointRef: "stop-1", StopAreaRef: "area-1", Name: "Duplicate", Type: "ignored", Town: "Ignored"},
				{StopPointRef: "stop-2", StopAreaRef: "area-1", Name: "Central second", Type: "ignored", Town: "Ignored"},
				{StopPointRef: "stop-3", Name: "Fallback", Type: "stop_point", Town: "Lyon"},
				{StopAreaRef: "area-no-stop", Name: "No stop", Type: "stop_area", Town: "Paris"},
				{Name: "Skipped"},
			},
			lines: []lineStopRecord{
				{LineRef: "line-1", StopPointRef: "stop-1"},
				{LineRef: "line-1", StopPointRef: "stop-1"},
				{LineRef: "line-2", StopPointRef: "stop-1"},
				{LineRef: "line-2", StopPointRef: "stop-2"},
				{LineRef: "line-3", StopPointRef: "stop-2"},
				{LineRef: "line-4", StopPointRef: "stop-3"},
				{LineRef: "", StopPointRef: "stop-1"},
				{LineRef: "line-5", StopPointRef: ""},
				{LineRef: "line-6", StopPointRef: "unknown"},
			},
			want: []stationJson{
				{
					ID: "area-1", Name: "Central", Type: "stop_area", Town: "Paris",
					Stops: []string{"stop-1", "stop-2"},
					Lines: []string{"line-1", "line-2", "line-3"},
				},
				{
					ID: "stop-3", Name: "Fallback", Type: "stop_point", Town: "Lyon",
					Stops: []string{"stop-3"}, Lines: []string{"line-4"},
				},
				{
					ID: "area-no-stop", Name: "No stop", Type: "stop_area", Town: "Paris",
					Stops: []string{},
				},
			},
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			if got := generateStations(tt.arrets, tt.lines); !reflect.DeepEqual(got, tt.want) {
				t.Errorf("generateStations() = %#v, want %#v", got, tt.want)
			}
		})
	}
}

func TestFindStation(t *testing.T) {
	preserveStationDatabasesForTest(t)
	lineDatabase = []lineJson{
		{ID: "line-1", Network: "IDF", Name: "Line 1", TransportMode: "metro"},
		{ID: "line-2", Network: "IDF", Name: "Line 2", TransportMode: "bus"},
	}
	database := []stationJson{
		{ID: "area-1", Name: "Central", Town: "Paris", Lines: []string{"line-1", "missing", "line-2"}},
		{ID: "area-duplicate", Name: "Central", Lines: []string{"line-2"}},
	}
	tests := []struct {
		name      string
		database  []stationJson
		query     string
		want      Station
		wantFound bool
	}{
		// Characterization: dropping unknown refs is current behavior. For
		// "display all destinations", this can silently omit a line's departures
		// and must be revisited when findStation/station.go:236-246 changes.
		{
			name:     "characterization: currently drops line refs absent from the line database",
			database: database,
			query:    "Central",
			want: Station{
				ID:   "area-1",
				Name: "Central",
				Town: "Paris",
				Lines: []Line{
					{ID: "line-1", Name: "IDF Line 1", Mode: "metro"},
					{ID: "line-2", Name: "IDF Line 2", Mode: "bus"},
				},
			},
			wantFound: true,
		},
		{
			name:     "match is case sensitive",
			database: database,
			query:    "central",
		},
		{
			name:     "unknown station",
			database: database,
			query:    "Missing",
		},
		{
			name: "station without lines",
			database: []stationJson{
				{ID: "area-empty", Name: "Empty"},
			},
			query: "Empty",
			want: Station{
				ID:   "area-empty",
				Name: "Empty",
			},
			wantFound: true,
		},
		{
			name:  "nil database",
			query: "Central",
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			stationDatabase = tt.database
			got, found := findStation(tt.query)
			if found != tt.wantFound {
				t.Errorf("findStation() found = %v, want %v", found, tt.wantFound)
			}
			if !reflect.DeepEqual(got, tt.want) {
				t.Errorf("findStation() = %#v, want %#v", got, tt.want)
			}
		})
	}
}

func TestInitStationsFromCache(t *testing.T) {
	requireXDGCacheDir(t)
	preserveStationDatabasesForTest(t)
	cacheHome := t.TempDir()
	t.Setenv("XDG_CACHE_HOME", cacheHome)
	writeStationCacheForTest(t, cacheHome, `[
	{"id":"area-1","name":"Central","type":"stop_area","town":"Paris","stops":["stop-1"],"lines":["line-1"]}
]`)
	stationDatabase = []stationJson{{ID: "stale"}}

	if err := InitStations(context.Background()); err != nil {
		t.Fatalf("InitStations() error = %v", err)
	}
	want := []stationJson{{
		ID: "area-1", Name: "Central", Type: "stop_area", Town: "Paris",
		Stops: []string{"stop-1"}, Lines: []string{"line-1"},
	}}
	if !reflect.DeepEqual(stationDatabase, want) {
		t.Errorf("stationDatabase = %#v, want %#v", stationDatabase, want)
	}
}

func TestInitStationsRejectsMalformedCache(t *testing.T) {
	requireXDGCacheDir(t)
	preserveStationDatabasesForTest(t)
	cacheHome := t.TempDir()
	t.Setenv("XDG_CACHE_HOME", cacheHome)
	writeStationCacheForTest(t, cacheHome, `[{"id":`)
	stationDatabase = []stationJson{{ID: "stale"}}
	wantDatabase := []stationJson{{ID: "stale"}}

	err := InitStations(context.Background())
	if err == nil {
		t.Fatal("InitStations() error = nil, want malformed cache error")
	}
	wantErr := `unexpected EOF within "/0/id"`
	if !strings.Contains(err.Error(), wantErr) {
		t.Errorf("InitStations() error = %q, want error containing %q", err.Error(), wantErr)
	}
	if !reflect.DeepEqual(stationDatabase, wantDatabase) {
		t.Errorf("stationDatabase = %#v, want unchanged %#v", stationDatabase, wantDatabase)
	}
}

func TestInitStationsIgnoresLegacyCache(t *testing.T) {
	requireXDGCacheDir(t)
	preserveStationDatabasesForTest(t)
	cacheHome := t.TempDir()
	t.Setenv("XDG_CACHE_HOME", cacheHome)
	legacyPath := filepath.Join(cacheHome, "quai", "stations.json")
	if err := os.MkdirAll(filepath.Dir(legacyPath), 0o700); err != nil {
		t.Fatalf("create legacy cache directory: %v", err)
	}
	legacyContents := `[{"id":"legacy-area","name":"Legacy Central","type":"stop_area","town":"Paris","stops":[],"lines":[]}]`
	if err := os.WriteFile(legacyPath, []byte(legacyContents), 0o600); err != nil {
		t.Fatalf("write legacy stations cache: %v", err)
	}
	stationDatabase = nil
	swapHTTPClientForTest(t, characterizationRoundTripFunc(func(r *http.Request) (*http.Response, error) {
		return characterizationHTTPResponse(http.StatusOK, `[]`), nil
	}))

	if err := InitStations(context.Background()); err != nil {
		t.Fatalf("InitStations() error = %v", err)
	}
	if _, found := findStation("Legacy Central"); found {
		t.Error("findStation() found a station from the legacy cache, want miss")
	}
}

func TestInitStationsRejectsInvalidCacheDirectory(t *testing.T) {
	requireXDGCacheDir(t)
	preserveStationDatabasesForTest(t)
	t.Setenv("HOME", t.TempDir())
	t.Setenv("XDG_CACHE_HOME", "relative-cache")
	stationDatabase = []stationJson{{ID: "stale"}}
	wantDatabase := []stationJson{{ID: "stale"}}

	err := InitStations(context.Background())
	if err == nil {
		t.Fatal("InitStations() error = nil, want cache directory error")
	}
	wantErr := "path in $XDG_CACHE_HOME is relative"
	if !strings.Contains(err.Error(), wantErr) {
		t.Errorf("InitStations() error = %q, want error containing %q", err.Error(), wantErr)
	}
	if !reflect.DeepEqual(stationDatabase, wantDatabase) {
		t.Errorf("stationDatabase = %#v, want unchanged %#v", stationDatabase, wantDatabase)
	}
}

func preserveStationDatabasesForTest(t *testing.T) {
	t.Helper()
	originalStations := stationDatabase
	originalLines := lineDatabase
	t.Cleanup(func() {
		stationDatabase = originalStations
		lineDatabase = originalLines
	})
}

func writeStationCacheForTest(t *testing.T, cacheHome, contents string) {
	t.Helper()
	dir := filepath.Join(cacheHome, "quai", idfmProviderName)
	if err := os.MkdirAll(dir, 0o700); err != nil {
		t.Fatalf("create cache directory: %v", err)
	}
	if err := os.WriteFile(filepath.Join(dir, "stations.json"), []byte(contents), 0o600); err != nil {
		t.Fatalf("write stations cache: %v", err)
	}
}
