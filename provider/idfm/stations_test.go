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

	"github.com/MstchCmBck/quai/cache"
	"github.com/MstchCmBck/quai/departures"
)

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

func TestFindStation(t *testing.T) {
	database := []arretJSON{
		{StopPointRef: "stop-1", Name: "Central", Type: "stop_area", Town: "Paris", StopAreaRef: "area-1"},
		{StopPointRef: "stop-2", Name: "Central", Type: "stop_area", Town: "Duplicate", StopAreaRef: "area-duplicate"},
		{StopPointRef: "stop-3", Name: "North", Type: "stop_point", Town: "Lyon", StopAreaRef: "area-2"},
	}
	tests := []struct {
		name      string
		database  []arretJSON
		query     string
		want      departures.Station
		wantFound bool
	}{
		{
			name:      "exact name returns stop area and town",
			database:  database,
			query:     "Central",
			want:      departures.Station{ID: "area-1", Name: "Central", Town: "Paris"},
			wantFound: true,
		},
		{
			name:      "another exact name",
			database:  database,
			query:     "North",
			want:      departures.Station{ID: "area-2", Name: "North", Town: "Lyon"},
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
			name:  "nil database",
			query: "Central",
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			p := &provider{arrets: tt.database}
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
	{"arrid":"stop-1","arrname":"Central","arrtype":"stop_area","arrtown":"Paris","zdaid":"area-1"},
	{"arrid":"stop-2","arrname":"North","arrtype":"stop_point","arrtown":"Lyon","zdaid":"area-2"}
]`)
	p.arrets = []arretJSON{{StopPointRef: "stale"}}
	requestCount := 0
	failHTTPRequestsForTest(p, &requestCount)

	pending, err := p.warmupStations(context.Background())
	if err != nil {
		t.Fatalf("warmupStations() error = %v", err)
	}
	if pending != nil {
		t.Errorf("warmupStations() pending = %#v, want nil for usable cache", pending)
	}
	want := []arretJSON{
		{StopPointRef: "stop-1", Name: "Central", Type: "stop_area", Town: "Paris", StopAreaRef: "area-1"},
		{StopPointRef: "stop-2", Name: "North", Type: "stop_point", Town: "Lyon", StopAreaRef: "area-2"},
	}
	if !reflect.DeepEqual(p.arrets, want) {
		t.Errorf("arrets = %#v, want %#v", p.arrets, want)
	}
	if requestCount != 0 {
		t.Errorf("request count = %d, want 0", requestCount)
	}
}

func TestWarmupStationsRejectsMalformedCache(t *testing.T) {
	p := newTestProvider(t)
	writeStationCacheForTest(t, p.dir, `[{"arrid":`)
	p.arrets = []arretJSON{{StopPointRef: "stale"}}
	wantDatabase := []arretJSON{{StopPointRef: "stale"}}
	requestCount := 0
	failHTTPRequestsForTest(p, &requestCount)

	pending, err := p.warmupStations(context.Background())
	if err == nil {
		t.Fatal("warmupStations() error = nil, want malformed cache error")
	}
	if pending != nil {
		t.Errorf("warmupStations() pending = %#v, want nil on error", pending)
	}
	wantErr := `unexpected EOF within "/0/arrid"`
	if !strings.Contains(err.Error(), wantErr) {
		t.Errorf("warmupStations() error = %q, want error containing %q", err.Error(), wantErr)
	}
	if !reflect.DeepEqual(p.arrets, wantDatabase) {
		t.Errorf("arrets = %#v, want unchanged %#v", p.arrets, wantDatabase)
	}
	if requestCount != 0 {
		t.Errorf("request count = %d, want 0", requestCount)
	}
}

func TestWarmupStationsRejectsLegacyDerivedCache(t *testing.T) {
	p := newTestProvider(t)
	writeStationCacheForTest(t, p.dir, `[{"id":"x","name":"Central","type":"bus","town":"T","stops":["s"],"lines":["l"]}]`)
	const fetched = `[
	{"arrid":"stop-1","arrname":"Central","arrtype":"stop_area","arrtown":"Paris","zdaid":"area-1"},
	{"arrid":"stop-2","arrname":"No area","arrtype":"stop_point","arrtown":"Lyon","zdaid":""}
]`
	requestCount := 0
	swapHTTPClientForTest(p, characterizationRoundTripFunc(func(r *http.Request) (*http.Response, error) {
		requestCount++
		var body string
		switch r.URL.Path {
		case characterizationArretsPath:
			body = fetched
		case characterizationLinesPath:
			body = characterizationLinesFixture
		default:
			return nil, fmt.Errorf("unexpected request path %q", r.URL.Path)
		}
		return characterizationHTTPResponse(http.StatusOK, body), nil
	}))

	if err := p.Warmup(context.Background()); err != nil {
		t.Fatalf("Warmup() error = %v", err)
	}
	if requestCount != 2 {
		t.Errorf("request count = %d, want 2", requestCount)
	}
	wantArrets := []arretJSON{
		{StopPointRef: "stop-1", Name: "Central", Type: "stop_area", Town: "Paris", StopAreaRef: "area-1"},
	}
	if !reflect.DeepEqual(p.arrets, wantArrets) {
		t.Errorf("arrets = %#v, want filtered fetched rows %#v", p.arrets, wantArrets)
	}

	wantCached := []arretJSON{
		wantArrets[0],
		{StopPointRef: "stop-2", Name: "No area", Type: "stop_point", Town: "Lyon"},
	}
	cached, err := cache.New[arretJSON](p.dir).Load("stations")
	if err != nil {
		t.Fatalf("load rewritten stations cache: %v", err)
	}
	if !reflect.DeepEqual(cached, wantCached) {
		t.Errorf("stations cache = %#v, want raw fetched rows %#v", cached, wantCached)
	}
	generation := readCacheGenerationForTest(t, p.dir)
	assertCacheDirectoryEntriesForTest(t, p.dir,
		"index.json",
		"lines."+generation+".json",
		"stations."+generation+".json",
	)
}

func TestWarmupStationsFiltersUnusableArrets(t *testing.T) {
	p := newTestProvider(t)
	writeStationCacheForTest(t, p.dir, `[
	{"arrid":"stop-1","arrname":"Central","arrtype":"stop_area","arrtown":"Paris","zdaid":"area-1"},
	{"arrid":"","arrname":"Missing stop","arrtype":"stop_point","arrtown":"Paris","zdaid":"area-2"},
	{"arrid":"stop-3","arrname":"Missing area","arrtype":"stop_point","arrtown":"Lyon","zdaid":""},
	{"arrid":"","arrname":"Missing both","arrtype":"stop_point","arrtown":"Lyon","zdaid":""}
]`)
	requestCount := 0
	failHTTPRequestsForTest(p, &requestCount)

	pending, err := p.warmupStations(context.Background())
	if err != nil {
		t.Fatalf("warmupStations() error = %v", err)
	}
	if pending != nil {
		t.Errorf("warmupStations() pending = %#v, want nil for usable cache", pending)
	}
	want := []arretJSON{
		{StopPointRef: "stop-1", Name: "Central", Type: "stop_area", Town: "Paris", StopAreaRef: "area-1"},
	}
	if !reflect.DeepEqual(p.arrets, want) {
		t.Errorf("arrets = %#v, want only usable rows %#v", p.arrets, want)
	}
	if requestCount != 0 {
		t.Errorf("request count = %d, want 0", requestCount)
	}
}

func failHTTPRequestsForTest(p *provider, requestCount *int) {
	swapHTTPClientForTest(p, characterizationRoundTripFunc(func(r *http.Request) (*http.Response, error) {
		*requestCount = *requestCount + 1
		return nil, fmt.Errorf("unexpected request path %q", r.URL.Path)
	}))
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
