package idfm

import (
	"context"
	"fmt"
	"net/http"
	"os"
	"path/filepath"
	"reflect"
	"strings"
	"testing"
	"time"

	"github.com/MstchCmBck/quai/departures"
)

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
		arrets []arretJSON
		lines  []lineStopRecord
		want   []stationJSON
	}{
		{
			name: "nil input",
			want: []stationJSON{},
		},
		{
			name:   "empty input",
			arrets: []arretJSON{},
			lines:  []lineStopRecord{},
			want:   []stationJSON{},
		},
		{
			name: "groups deduplicates and preserves order",
			arrets: []arretJSON{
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
			want: []stationJSON{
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
	lines := []lineJSON{
		{ID: "line-1", Network: "IDF", Name: "Line 1", TransportMode: "metro"},
		{ID: "line-2", Network: "IDF", Name: "Line 2", TransportMode: "bus"},
	}
	database := []stationJSON{
		{ID: "area-1", Name: "Central", Town: "Paris", Lines: []string{"line-1", "missing", "line-2"}},
		{ID: "area-duplicate", Name: "Central", Lines: []string{"line-2"}},
	}
	tests := []struct {
		name      string
		database  []stationJSON
		query     string
		want      departures.Station
		wantFound bool
	}{
		// Characterization: dropping unknown refs is current behavior. For
		// "display all destinations", this can silently omit a line's departures
		// and must be revisited when findStation/station.go:236-246 changes.
		{
			name:     "characterization: currently drops line refs absent from the line database",
			database: database,
			query:    "Central",
			want: departures.Station{
				ID:   "area-1",
				Name: "Central",
				Town: "Paris",
				Lines: []departures.Line{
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
			database: []stationJSON{
				{ID: "area-empty", Name: "Empty"},
			},
			query: "Empty",
			want: departures.Station{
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
			p := &provider{stations: tt.database, lines: lines, warm: true}
			got, found := p.findStation(tt.query)
			if found != tt.wantFound {
				t.Errorf("findStation() found = %v, want %v", found, tt.wantFound)
			}
			if !reflect.DeepEqual(got, tt.want) {
				t.Errorf("findStation() = %#v, want %#v", got, tt.want)
			}
		})
	}
}

func TestWarmupStationsFromCache(t *testing.T) {
	p := newTestProvider(t)
	writeStationCacheForTest(t, p.dir, `[
	{"id":"area-1","name":"Central","type":"stop_area","town":"Paris","stops":["stop-1"],"lines":["line-1"]}
]`)
	p.stations = []stationJSON{{ID: "stale"}}

	if err := p.warmupStations(context.Background()); err != nil {
		t.Fatalf("warmupStations() error = %v", err)
	}
	want := []stationJSON{{
		ID: "area-1", Name: "Central", Type: "stop_area", Town: "Paris",
		Stops: []string{"stop-1"}, Lines: []string{"line-1"},
	}}
	if !reflect.DeepEqual(p.stations, want) {
		t.Errorf("stations = %#v, want %#v", p.stations, want)
	}
}

func TestWarmupStationsRejectsMalformedCache(t *testing.T) {
	p := newTestProvider(t)
	writeStationCacheForTest(t, p.dir, `[{"id":`)
	p.stations = []stationJSON{{ID: "stale"}}
	wantDatabase := []stationJSON{{ID: "stale"}}

	err := p.warmupStations(context.Background())
	if err == nil {
		t.Fatal("warmupStations() error = nil, want malformed cache error")
	}
	wantErr := `unexpected EOF within "/0/id"`
	if !strings.Contains(err.Error(), wantErr) {
		t.Errorf("warmupStations() error = %q, want error containing %q", err.Error(), wantErr)
	}
	if !reflect.DeepEqual(p.stations, wantDatabase) {
		t.Errorf("stations = %#v, want unchanged %#v", p.stations, wantDatabase)
	}
}

func TestWarmupIgnoresLegacyCache(t *testing.T) {
	const (
		arretsPath    = "/api/explore/v2.1/catalog/datasets/arrets/exports/json"
		lineStopsPath = "/api/explore/v2.1/catalog/datasets/perimetre-des-donnees-temps-reel-disponibles-sur-la-plateforme-dechanges-stif/exports/json"
		linesPath     = "/api/explore/v2.1/catalog/datasets/referentiel-des-lignes/exports/json"
	)
	cacheHome := t.TempDir()
	legacyDir := filepath.Join(cacheHome, "quai")
	legacyFiles := map[string]string{
		"stations.json":           `[{"id":"legacy-area","name":"Legacy Central","type":"stop_area","town":"Paris","stops":[],"lines":["legacy-line"]}]`,
		"lines.json":              `[{"id_line":"legacy-line","name_line":"Legacy Line","networkname":"Legacy","transportmode":"bus"}]`,
		"arrets.json":             `[{"arrid":"legacy-stop","arrname":"Legacy Central","arrtype":"stop_area","arrtown":"Paris","zdaid":"legacy-area"}]`,
		"linerefs.json":           `[{"line":"legacy-line","siri_stoppointref":"legacy-stop"}]`,
		"unformatedlinerefs.json": `[{"line":"STIF:Line::legacy-line:","siri_stoppointref":"STIF:StopPoint:Q:legacy-stop:"}]`,
	}
	if err := os.MkdirAll(legacyDir, 0o700); err != nil {
		t.Fatalf("create legacy cache directory: %v", err)
	}
	for name, contents := range legacyFiles {
		if err := os.WriteFile(filepath.Join(legacyDir, name), []byte(contents), 0o600); err != nil {
			t.Fatalf("write legacy %s cache: %v", name, err)
		}
	}

	p := newTestProviderAt(t, filepath.Join(legacyDir, providerName))
	p.client = &http.Client{Transport: characterizationRoundTripFunc(func(r *http.Request) (*http.Response, error) {
		var body string
		switch r.URL.Path {
		case arretsPath:
			body = characterizationArretsFixture
		case lineStopsPath:
			body = characterizationLineStopsFixture
		case linesPath:
			body = characterizationLinesFixture
		default:
			return nil, fmt.Errorf("unexpected request path %q", r.URL.Path)
		}
		return characterizationHTTPResponse(http.StatusOK, body), nil
	}), Timeout: 30 * time.Second}

	if err := p.Warmup(context.Background()); err != nil {
		t.Fatalf("Warmup() error = %v", err)
	}
	if _, found := p.findStation("Legacy Central"); found {
		t.Error("findStation() found a station from the legacy cache, want miss")
	}
	if _, found := p.findLine("legacy-line"); found {
		t.Error("findLine() found a line from the legacy cache, want miss")
	}
	if _, found := p.findStation("Central"); !found {
		t.Error("findStation() did not find a station from the downloaded datasets")
	}

	for name, legacyContents := range legacyFiles {
		legacyPath := filepath.Join(legacyDir, name)
		gotLegacy, err := os.ReadFile(legacyPath)
		if err != nil {
			t.Fatalf("read legacy %s cache: %v", name, err)
		}
		if string(gotLegacy) != legacyContents {
			t.Errorf("legacy %s cache was modified", name)
		}

		namespacedPath := filepath.Join(p.dir, name)
		gotNamespaced, err := os.ReadFile(namespacedPath)
		if err != nil {
			t.Errorf("read namespaced %s cache: %v", name, err)
			continue
		}
		if string(gotNamespaced) == legacyContents {
			t.Errorf("namespaced %s cache adopted the legacy contents", name)
		}
	}
}

func newTestProvider(t *testing.T) *provider {
	t.Helper()
	return newTestProviderAt(t, t.TempDir())
}

func newTestProviderAt(t *testing.T, dir string) *provider {
	t.Helper()
	constructed, err := New(departures.Settings{CacheDir: dir, APIKey: "k"})
	if err != nil {
		t.Fatalf("New() error = %v", err)
	}
	p, ok := constructed.(*provider)
	if !ok {
		t.Fatalf("New() returned %T, want *provider", constructed)
	}
	return p
}

func writeStationCacheForTest(t *testing.T, dir, contents string) {
	t.Helper()
	if err := os.MkdirAll(dir, 0o700); err != nil {
		t.Fatalf("create cache directory: %v", err)
	}
	if err := os.WriteFile(filepath.Join(dir, "stations.json"), []byte(contents), 0o600); err != nil {
		t.Fatalf("write stations cache: %v", err)
	}
}
