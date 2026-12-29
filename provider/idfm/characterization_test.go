package idfm

import (
	"context"
	"fmt"
	"io"
	"net/http"
	"os"
	"path/filepath"
	"reflect"
	"strings"
	"testing"
	"time"

	"github.com/MstchCmBck/quai/cache"
	"github.com/MstchCmBck/quai/departures"
)

const characterizationPrimMonitoredCall = `"MonitoredCall": {
	"ArrivalPlatformName": {"value": "4"},
	"AimedArrivalTime": "2026-03-04T09:00:00Z",
	"AimedDepartureTime": "2026-03-04T09:01:00Z",
	"ExpectedArrivalTime": "2026-03-04T09:02:00Z",
	"ExpectedDepartureTime": "2026-03-04T09:03:00Z",
	"ArrivalStatus": "OnTime"
}`

const characterizationPrimStopMonitoringBody = `{
	"Siri": {
		"ServiceDelivery": {
			"StopMonitoringDelivery": {
				"MonitoredStopVisit": {
					"MonitoredVehicleJourney": {
						"DestinationName": {"value": "Melun"},
						"VehicleFeatureRef": "MI09",
						` + characterizationPrimMonitoredCall + `
					}
				}
			}
		}
	}
}`

const characterizationEmptyVisit = `{"MonitoredVehicleJourney": {}}`

const characterizationSingleObjectDeliveryBody = `{
	"Siri": {
		"ServiceDelivery": {
			"StopMonitoringDelivery": {
				"MonitoredStopVisit": [` + characterizationEmptyVisit + `, ` + characterizationEmptyVisit + `]
			}
		}
	}
}`

const characterizationArrayDeliveryBody = `{
	"Siri": {
		"ServiceDelivery": {
			"StopMonitoringDelivery": [
				{"MonitoredStopVisit": ` + characterizationEmptyVisit + `},
				{"MonitoredStopVisit": ` + characterizationEmptyVisit + `}
			]
		}
	}
}`

const characterizationNullDeliveryBody = `{
	"Siri": {
		"ServiceDelivery": {
			"StopMonitoringDelivery": null
		}
	}
}`

const characterizationNoDeparturesBody = `{
	"Siri": {
		"ServiceDelivery": {
			"StopMonitoringDelivery": []
		}
	}
}`

const characterizationArretsFixture = `[
	{"arrid": "stop-1", "arrname": "Central", "arrtype": "stop_area", "arrtown": "Paris", "zdaid": "area-1"},
	{"arrid": "stop-2", "arrname": "Central", "arrtype": "stop_area", "arrtown": "Paris", "zdaid": "area-1"},
	{"arrid": "stop-3", "arrname": "North", "arrtype": "stop_point", "arrtown": "Lyon", "zdaid": "area-2"}
]`

const characterizationLineStopsFixture = `[
	{"line": "STIF:Line::line-1:", "siri_stoppointref": "STIF:StopPoint:Q:stop-1:"},
	{"line": "STIF:Line::line-2:", "siri_stoppointref": "STIF:StopPoint:Q:stop-1:"},
	{"line": "STIF:Line::line-2:", "siri_stoppointref": "STIF:StopPoint:Q:stop-2:"},
	{"line": "STIF:Line::line-3:", "siri_stoppointref": "STIF:StopPoint:Q:stop-3:"}
]`

const characterizationLinesFixture = `[
	{"id_line": "line-1", "name_line": "Line 1", "networkname": "IDF", "transportmode": "metro"},
	{"id_line": "line-2", "name_line": "Line 2", "networkname": "IDF", "transportmode": "bus"},
	{"id_line": "line-3", "name_line": "Line 3", "networkname": "IDF", "transportmode": "tram"}
]`

const characterizationStationsCacheFixture = `[
	{"id": "42587", "name": "Central", "type": "stop_area", "town": "Paris", "stops": ["stop-1"], "lines": ["line-1", "line-2"]}
]`

const characterizationBoardLinesCacheFixture = `[
	{"id_line": "line-1", "name_line": "Line 1", "networkname": "IDF", "transportmode": "metro"},
	{"id_line": "line-2", "name_line": "Line 2", "networkname": "IDF", "transportmode": "bus"}
]`

const characterizationGoldenStopMonitoringBodyFormat = `{
	"Siri": {
		"ServiceDelivery": {
			"StopMonitoringDelivery": {
				"MonitoredStopVisit": {
					"MonitoredVehicleJourney": {
						"DestinationName": {"value": "Melun"},
						"VehicleFeatureRef": ["MI09"],
						"MonitoredCall": {
							"ArrivalPlatformName": {"value": "4"},
							"AimedArrivalTime": %q,
							"AimedDepartureTime": %q,
							"ExpectedArrivalTime": %q,
							"ExpectedDepartureTime": %q,
							"ArrivalStatus": "On Time"
						}
					}
				}
			}
		}
	}
}`

type characterizationRoundTripFunc func(*http.Request) (*http.Response, error)

func (f characterizationRoundTripFunc) RoundTrip(r *http.Request) (*http.Response, error) {
	return f(r)
}

func swapHTTPClientForTest(p *provider, rt http.RoundTripper) {
	p.client = &http.Client{Transport: rt, Timeout: 30 * time.Second}
}

func newCharacterizationProvider(t *testing.T) *provider {
	t.Helper()
	p := newTestProvider(t)
	p.apiKey = "test-api-key"
	return p
}

func characterizationHTTPResponse(status int, body string) *http.Response {
	return &http.Response{
		StatusCode: status,
		Header:     make(http.Header),
		Body:       io.NopCloser(strings.NewReader(body)),
	}
}

func seedCharacterizationBoardCaches(t *testing.T, p *provider) {
	t.Helper()
	writeStationCacheForTest(t, p.dir, characterizationStationsCacheFixture)
	writeLineCacheForTest(t, p.dir, characterizationBoardLinesCacheFixture)
}

func TestStopMonitoringCharacterizationWireFormat(t *testing.T) {
	p := newCharacterizationProvider(t)
	var requests []*http.Request
	swapHTTPClientForTest(p, characterizationRoundTripFunc(func(r *http.Request) (*http.Response, error) {
		requests = append(requests, r)
		return characterizationHTTPResponse(http.StatusOK, characterizationPrimStopMonitoringBody), nil
	}))

	got, err := p.stopMonitoring(context.Background(), "STIF:StopArea:SP:42587:", "STIF:Line::line-1:")
	if err != nil {
		t.Fatalf("stopMonitoring() error = %v", err)
	}
	if len(requests) != 1 {
		t.Fatalf("recorded requests = %d, want 1", len(requests))
	}
	r := requests[0]
	if r.Method != http.MethodGet {
		t.Errorf("request method = %q, want GET", r.Method)
	}
	if r.URL.Path != "/marketplace/stop-monitoring" {
		t.Errorf("request path = %q, want /marketplace/stop-monitoring", r.URL.Path)
	}
	if got := r.URL.Query().Get("MonitoringRef"); got != "STIF:StopArea:SP:42587:" {
		t.Errorf("MonitoringRef = %q, want STIF:StopArea:SP:42587:", got)
	}
	if got := r.URL.Query().Get("LineRef"); got != "STIF:Line::line-1:" {
		t.Errorf("LineRef = %q, want STIF:Line::line-1:", got)
	}
	if got := r.Header.Get("apikey"); got != "test-api-key" {
		t.Errorf("apikey header = %q, want test-api-key", got)
	}
	if got := r.Header.Get("Accept"); got != "application/json" {
		t.Errorf("Accept header = %q, want application/json", got)
	}

	want := []departures.Departure{{
		Destination:           "Melun",
		Platform:              "4",
		Status:                "OnTime",
		VehicleFeature:        "MI09",
		AimedArrivalTime:      time.Date(2026, time.March, 4, 9, 0, 0, 0, time.UTC),
		AimedDepartureTime:    time.Date(2026, time.March, 4, 9, 1, 0, 0, time.UTC),
		ExpectedArrivalTime:   time.Date(2026, time.March, 4, 9, 2, 0, 0, time.UTC),
		ExpectedDepartureTime: time.Date(2026, time.March, 4, 9, 3, 0, 0, time.UTC),
		Line:                  departures.Line{},
	}}
	if !reflect.DeepEqual(got, want) {
		t.Errorf("stopMonitoring() departures = %#v, want %#v", got, want)
	}
}

func TestStopMonitoringCharacterizationErrorsAndDefaults(t *testing.T) {
	tests := []struct {
		name            string
		status          int
		body            string
		wantErr         string
		exactErr        bool
		wantCount       int
		wantDestination string
		wantFeature     string
	}{
		{
			name:     "non-200 response",
			status:   http.StatusInternalServerError,
			body:     characterizationPrimStopMonitoringBody,
			wantErr:  "Get request on endpoint StopMonitoring fails",
			exactErr: true,
		},
		{
			name:    "malformed timestamp",
			body:    strings.Replace(characterizationPrimStopMonitoringBody, "2026-03-04T09:00:00Z", "not-a-time", 1),
			wantErr: "parse departure times:",
		},
		{
			name:            "missing destination name",
			body:            strings.Replace(characterizationPrimStopMonitoringBody, `"DestinationName": {"value": "Melun"},`, "", 1),
			wantCount:       1,
			wantDestination: "unknown",
			wantFeature:     "MI09",
		},
		{
			name:            "missing vehicle feature",
			body:            strings.Replace(characterizationPrimStopMonitoringBody, `"VehicleFeatureRef": "MI09",`, "", 1),
			wantCount:       1,
			wantDestination: "Melun",
			wantFeature:     "none",
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			p := newCharacterizationProvider(t)
			status := tt.status
			if status == 0 {
				status = http.StatusOK
			}
			swapHTTPClientForTest(p, characterizationRoundTripFunc(func(r *http.Request) (*http.Response, error) {
				return characterizationHTTPResponse(status, tt.body), nil
			}))

			got, err := p.stopMonitoring(context.Background(), "STIF:StopArea:SP:42587:", "STIF:Line::line-1:")
			if tt.wantErr != "" {
				if err == nil {
					t.Fatal("stopMonitoring() error = nil, want error")
				}
				if tt.exactErr && err.Error() != tt.wantErr {
					t.Errorf("stopMonitoring() error = %q, want exactly %q", err, tt.wantErr)
				} else if !tt.exactErr && !strings.Contains(err.Error(), tt.wantErr) {
					t.Errorf("stopMonitoring() error = %q, want text %q", err, tt.wantErr)
				}
				if got != nil {
					t.Errorf("stopMonitoring() departures = %#v, want nil on error", got)
				}
				return
			}
			if err != nil {
				t.Fatalf("stopMonitoring() error = %v", err)
			}
			if len(got) != tt.wantCount {
				t.Fatalf("len(stopMonitoring()) = %d, want %d", len(got), tt.wantCount)
			}
			if got[0].Destination != tt.wantDestination {
				t.Errorf("destination = %q, want %q", got[0].Destination, tt.wantDestination)
			}
			if got[0].VehicleFeature != tt.wantFeature {
				t.Errorf("vehiculeFeature = %q, want %q", got[0].VehicleFeature, tt.wantFeature)
			}
		})
	}
}

func TestWarmupCharacterizationColdCacheDatasets(t *testing.T) {
	cacheHome := t.TempDir()
	cacheDir := filepath.Join(cacheHome, "quai", providerName)
	p := newTestProviderAt(t, cacheDir)

	const (
		arretsPath    = "/api/explore/v2.1/catalog/datasets/arrets/exports/json"
		lineStopsPath = "/api/explore/v2.1/catalog/datasets/perimetre-des-donnees-temps-reel-disponibles-sur-la-plateforme-dechanges-stif/exports/json"
		linesPath     = "/api/explore/v2.1/catalog/datasets/referentiel-des-lignes/exports/json"
	)
	var requestPaths []string
	swapHTTPClientForTest(p, characterizationRoundTripFunc(func(r *http.Request) (*http.Response, error) {
		requestPaths = append(requestPaths, r.URL.Path)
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
	}))

	if err := p.Warmup(context.Background()); err != nil {
		t.Fatalf("Warmup() error = %v", err)
	}
	if !p.warm {
		t.Fatal("warm = false after successful Warmup(), want true")
	}
	if err := p.Warmup(context.Background()); err != nil {
		t.Fatalf("second Warmup() error = %v", err)
	}

	wantRequestPaths := []string{arretsPath, lineStopsPath, linesPath}
	if !reflect.DeepEqual(requestPaths, wantRequestPaths) {
		t.Errorf("request paths = %#v, want %#v", requestPaths, wantRequestPaths)
	}
	wantStations := []stationJSON{
		{
			ID: "area-1", Name: "Central", Type: "stop_area", Town: "Paris",
			Stops: []string{"stop-1", "stop-2"}, Lines: []string{"line-1", "line-2"},
		},
		{
			ID: "area-2", Name: "North", Type: "stop_point", Town: "Lyon",
			Stops: []string{"stop-3"}, Lines: []string{"line-3"},
		},
	}
	if !reflect.DeepEqual(p.stations, wantStations) {
		t.Errorf("p.stations = %#v, want %#v", p.stations, wantStations)
	}
	wantLines := []lineJSON{
		{ID: "line-1", Name: "Line 1", Network: "IDF", TransportMode: "metro"},
		{ID: "line-2", Name: "Line 2", Network: "IDF", TransportMode: "bus"},
		{ID: "line-3", Name: "Line 3", Network: "IDF", TransportMode: "tram"},
	}
	if !reflect.DeepEqual(p.lines, wantLines) {
		t.Errorf("p.lines = %#v, want %#v", p.lines, wantLines)
	}

	entries, err := os.ReadDir(cacheDir)
	if err != nil {
		t.Fatalf("read cache directory: %v", err)
	}
	var cacheFiles []string
	for _, entry := range entries {
		cacheFiles = append(cacheFiles, entry.Name())
		info, err := entry.Info()
		if err != nil {
			t.Fatalf("stat cache entry %q: %v", entry.Name(), err)
		}
		if !info.Mode().IsRegular() {
			t.Errorf("cache entry %q is not a regular file", entry.Name())
		}
	}
	wantCacheFiles := []string{"arrets.json", "linerefs.json", "lines.json", "stations.json", "unformatedlinerefs.json"}
	if !reflect.DeepEqual(cacheFiles, wantCacheFiles) {
		t.Errorf("cache files = %#v, want %#v", cacheFiles, wantCacheFiles)
	}

	cachedStations, err := cache.New[stationJSON](cacheDir).Load("stations")
	if err != nil {
		t.Fatalf("load stations cache: %v", err)
	}
	if !reflect.DeepEqual(cachedStations, wantStations) {
		t.Errorf("stations cache = %#v, want %#v", cachedStations, wantStations)
	}
	cachedLines, err := cache.New[lineJSON](cacheDir).Load("lines")
	if err != nil {
		t.Fatalf("load lines cache: %v", err)
	}
	if !reflect.DeepEqual(cachedLines, wantLines) {
		t.Errorf("lines cache = %#v, want %#v", cachedLines, wantLines)
	}
	formattedLineStops, err := cache.New[lineStopRecord](cacheDir).Load("linerefs")
	if err != nil {
		t.Fatalf("load formatted line-stop cache: %v", err)
	}
	wantFormattedLineStops := []lineStopRecord{
		{LineRef: "line-1", StopPointRef: "stop-1"},
		{LineRef: "line-2", StopPointRef: "stop-1"},
		{LineRef: "line-2", StopPointRef: "stop-2"},
		{LineRef: "line-3", StopPointRef: "stop-3"},
	}
	if !reflect.DeepEqual(formattedLineStops, wantFormattedLineStops) {
		t.Errorf("formatted line-stop cache = %#v, want %#v", formattedLineStops, wantFormattedLineStops)
	}
}

func TestFindStationColdCacheLoadsAndMemoisesReferentials(t *testing.T) {
	const (
		arretsPath    = "/api/explore/v2.1/catalog/datasets/arrets/exports/json"
		lineStopsPath = "/api/explore/v2.1/catalog/datasets/perimetre-des-donnees-temps-reel-disponibles-sur-la-plateforme-dechanges-stif/exports/json"
		linesPath     = "/api/explore/v2.1/catalog/datasets/referentiel-des-lignes/exports/json"
	)
	p := newTestProvider(t)
	var requestPaths []string
	swapHTTPClientForTest(p, characterizationRoundTripFunc(func(r *http.Request) (*http.Response, error) {
		requestPaths = append(requestPaths, r.URL.Path)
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
	}))

	got, err := p.FindStation(context.Background(), "Central")
	if err != nil {
		t.Fatalf("FindStation() error = %v", err)
	}
	want := departures.Station{
		ID:   "area-1",
		Name: "Central",
		Town: "Paris",
		Lines: []departures.Line{
			{ID: "line-1", Name: "IDF Line 1", Mode: "metro"},
			{ID: "line-2", Name: "IDF Line 2", Mode: "bus"},
		},
	}
	if !reflect.DeepEqual(got, want) {
		t.Errorf("FindStation() = %#v, want %#v", got, want)
	}
	wantRequestPaths := []string{arretsPath, lineStopsPath, linesPath}
	if !reflect.DeepEqual(requestPaths, wantRequestPaths) {
		t.Fatalf("request paths = %#v, want %#v", requestPaths, wantRequestPaths)
	}

	second, err := p.FindStation(context.Background(), "Central")
	if err != nil {
		t.Fatalf("second FindStation() error = %v", err)
	}
	if !reflect.DeepEqual(second, want) {
		t.Errorf("second FindStation() = %#v, want %#v", second, want)
	}
	if !reflect.DeepEqual(requestPaths, wantRequestPaths) {
		t.Errorf("request paths after second FindStation() = %#v, want no new requests", requestPaths)
	}
}

func TestDeparturesColdCacheLoadsReferentialsBeforePRIMRequests(t *testing.T) {
	const (
		arretsPath    = "/api/explore/v2.1/catalog/datasets/arrets/exports/json"
		lineStopsPath = "/api/explore/v2.1/catalog/datasets/perimetre-des-donnees-temps-reel-disponibles-sur-la-plateforme-dechanges-stif/exports/json"
		linesPath     = "/api/explore/v2.1/catalog/datasets/referentiel-des-lignes/exports/json"
		primPath      = "/marketplace/stop-monitoring"
	)
	p := newCharacterizationProvider(t)
	var requestPaths []string
	var requestedLines []string
	swapHTTPClientForTest(p, characterizationRoundTripFunc(func(r *http.Request) (*http.Response, error) {
		requestPaths = append(requestPaths, r.URL.Path)
		var body string
		switch r.URL.Path {
		case arretsPath:
			body = characterizationArretsFixture
		case lineStopsPath:
			body = characterizationLineStopsFixture
		case linesPath:
			body = characterizationLinesFixture
		case primPath:
			requestedLines = append(requestedLines, r.URL.Query().Get("LineRef"))
			body = characterizationNoDeparturesBody
		default:
			return nil, fmt.Errorf("unexpected request path %q", r.URL.Path)
		}
		return characterizationHTTPResponse(http.StatusOK, body), nil
	}))

	got, err := p.Departures(context.Background(), departures.Station{
		ID: "area-1",
		Lines: []departures.Line{
			{ID: "line-1", Name: "IDF Line 1", Mode: "metro"},
			{ID: "line-2", Name: "IDF Line 2", Mode: "bus"},
		},
	})
	if err != nil {
		t.Fatalf("Departures() error = %v", err)
	}
	if len(got) != 0 {
		t.Errorf("Departures() = %#v, want no departures", got)
	}
	wantRequestPaths := []string{arretsPath, lineStopsPath, linesPath, primPath, primPath}
	if !reflect.DeepEqual(requestPaths, wantRequestPaths) {
		t.Errorf("request paths = %#v, want %#v", requestPaths, wantRequestPaths)
	}
	wantRequestedLines := []string{"STIF:Line::line-1:", "STIF:Line::line-2:"}
	if !reflect.DeepEqual(requestedLines, wantRequestedLines) {
		t.Errorf("PRIM line refs = %#v, want one request per line %#v", requestedLines, wantRequestedLines)
	}
}

func TestStopMonitoringCharacterizationDeliveryShapes(t *testing.T) {
	tests := []struct {
		name      string
		body      string
		wantCount int
	}{
		{name: "single object", body: characterizationSingleObjectDeliveryBody, wantCount: 2},
		{name: "array", body: characterizationArrayDeliveryBody, wantCount: 2},
		{name: "null", body: characterizationNullDeliveryBody, wantCount: 0},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			p := newCharacterizationProvider(t)
			swapHTTPClientForTest(p, characterizationRoundTripFunc(func(r *http.Request) (*http.Response, error) {
				return characterizationHTTPResponse(http.StatusOK, tt.body), nil
			}))

			got, err := p.stopMonitoring(context.Background(), "STIF:StopArea:SP:42587:", "STIF:Line::line-1:")
			if err != nil {
				t.Fatalf("stopMonitoring() error = %v", err)
			}
			if len(got) != tt.wantCount {
				t.Errorf("len(stopMonitoring()) = %d, want %d", len(got), tt.wantCount)
			}
		})
	}
}

func TestCacheLoadCharacterization(t *testing.T) {
	tests := []struct {
		name     string
		contents string
		wantNil  bool
		wantErr  bool
	}{
		{name: "zero-byte file", contents: "", wantNil: true},
		{name: "invalid JSON", contents: `[{"line":`, wantErr: true},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			dir := t.TempDir()
			c := cache.New[lineStopRecord](dir)
			if err := os.WriteFile(filepath.Join(dir, "records.json"), []byte(tt.contents), 0o600); err != nil {
				t.Fatalf("write cache file: %v", err)
			}

			got, err := c.Load("records")
			if tt.wantErr {
				if err == nil {
					t.Fatal("load() error = nil, want invalid JSON error")
				}
				return
			}
			if err != nil {
				t.Fatalf("load() error = %v", err)
			}
			if tt.wantNil && got != nil {
				t.Errorf("load() = %#v, want nil slice", got)
			}
		})
	}
}

func TestCacheSaveCharacterizationRejectsRegularFileDirectory(t *testing.T) {
	parent := t.TempDir()
	cachePath := filepath.Join(parent, "quai")
	if err := os.WriteFile(cachePath, []byte("not a directory"), 0o600); err != nil {
		t.Fatalf("write regular file at cache path: %v", err)
	}
	c := cache.New[lineStopRecord](cachePath)

	err := c.Save([]lineStopRecord{{LineRef: "line-1", StopPointRef: "stop-1"}}, "records")
	if err == nil {
		t.Fatal("save() error = nil, want MkdirAll failure")
	}

	var temporaryFiles []string
	if err := filepath.WalkDir(parent, func(path string, entry os.DirEntry, err error) error {
		if err != nil {
			return err
		}
		if strings.HasPrefix(entry.Name(), ".tmp-") {
			temporaryFiles = append(temporaryFiles, path)
		}
		return nil
	}); err != nil {
		t.Fatalf("walk cache parent: %v", err)
	}
	if len(temporaryFiles) != 0 {
		t.Errorf("temporary files left behind = %#v, want none", temporaryFiles)
	}
}

func TestDeparturesCharacterizationGoldenBoardRequestOrder(t *testing.T) {
	p := newCharacterizationProvider(t)
	seedCharacterizationBoardCaches(t, p)

	aimedArrival := time.Date(2026, time.March, 4, 9, 15, 0, 0, time.Local)
	aimedDeparture := time.Date(2026, time.March, 4, 9, 16, 0, 0, time.Local)
	expectedArrival := time.Date(2026, time.March, 4, 9, 17, 0, 0, time.Local)
	expectedDeparture := time.Date(2026, time.March, 4, 9, 18, 0, 0, time.Local)
	lineOneBody := fmt.Sprintf(
		characterizationGoldenStopMonitoringBodyFormat,
		aimedArrival.Format(time.RFC3339),
		aimedDeparture.Format(time.RFC3339),
		expectedArrival.Format(time.RFC3339),
		expectedDeparture.Format(time.RFC3339),
	)

	var requestedLines []string
	swapHTTPClientForTest(p, characterizationRoundTripFunc(func(r *http.Request) (*http.Response, error) {
		lineRef := r.URL.Query().Get("LineRef")
		requestedLines = append(requestedLines, lineRef)
		switch lineRef {
		case "STIF:Line::line-1:":
			return characterizationHTTPResponse(http.StatusOK, lineOneBody), nil
		case "STIF:Line::line-2:":
			return characterizationHTTPResponse(http.StatusOK, characterizationNoDeparturesBody), nil
		default:
			return nil, fmt.Errorf("unexpected LineRef %q", lineRef)
		}
	}))

	got, err := departures.Fetch(context.Background(), p, "Central")
	if err != nil {
		t.Fatalf("Fetch() error = %v", err)
	}
	wantStation := departures.Station{
		ID:   "42587",
		Name: "Central",
		Town: "Paris",
		Lines: []departures.Line{
			{ID: "line-1", Name: "IDF Line 1", Mode: "metro"},
			{ID: "line-2", Name: "IDF Line 2", Mode: "bus"},
		},
	}
	if !reflect.DeepEqual(got.Station, wantStation) {
		t.Errorf("Fetch() station = %#v, want %#v", got.Station, wantStation)
	}
	if len(got.Departures) != 1 {
		t.Fatalf("len(Fetch() departures) = %d, want 1", len(got.Departures))
	}
	if got.Departures[0].Line != wantStation.Lines[0] {
		t.Errorf("departure line = %#v, want unwrapped line %#v", got.Departures[0].Line, wantStation.Lines[0])
	}
	wantRequestedLines := []string{"STIF:Line::line-1:", "STIF:Line::line-2:"}
	if !reflect.DeepEqual(requestedLines, wantRequestedLines) {
		t.Errorf("requested lines = %#v, want %#v", requestedLines, wantRequestedLines)
	}
}

func TestDeparturesCharacterizationFailFast(t *testing.T) {
	p := newCharacterizationProvider(t)
	writeStationCacheForTest(t, p.dir, `[
	{"id":"42587","name":"Central","type":"stop_area","town":"Paris","stops":["stop-1"],"lines":["line-1","line-2","line-3"]}
]`)
	writeLineCacheForTest(t, p.dir, `[
	{"id_line":"line-1","name_line":"Line 1","networkname":"IDF","transportmode":"metro"},
	{"id_line":"line-2","name_line":"Line 2","networkname":"IDF","transportmode":"bus"},
	{"id_line":"line-3","name_line":"Line 3","networkname":"IDF","transportmode":"tram"}
]`)

	var requests [][2]string
	swapHTTPClientForTest(p, characterizationRoundTripFunc(func(r *http.Request) (*http.Response, error) {
		lineRef := r.URL.Query().Get("LineRef")
		requests = append(requests, [2]string{r.URL.Query().Get("MonitoringRef"), lineRef})
		switch lineRef {
		case "STIF:Line::line-1:":
			return characterizationHTTPResponse(http.StatusOK, characterizationPrimStopMonitoringBody), nil
		case "STIF:Line::line-2:":
			return characterizationHTTPResponse(http.StatusInternalServerError, characterizationPrimStopMonitoringBody), nil
		default:
			return nil, fmt.Errorf("unexpected LineRef %q", lineRef)
		}
	}))

	got, err := departures.Fetch(context.Background(), p, "Central")
	if err == nil {
		t.Fatal("Fetch() error = nil, want second line request failure")
	}
	if want := "Get request on endpoint StopMonitoring fails"; err.Error() != want {
		t.Errorf("Fetch() error = %q, want %q", err, want)
	}
	if !reflect.DeepEqual(got, departures.Board{}) {
		t.Errorf("Fetch() board = %#v, want zero value on error", got)
	}
	wantRequests := [][2]string{
		{"STIF:StopArea:SP:42587:", "STIF:Line::line-1:"},
		{"STIF:StopArea:SP:42587:", "STIF:Line::line-2:"},
	}
	if len(requests) == 3 && requests[2][1] == "STIF:Line::line-3:" {
		t.Error("third line was requested after the second line failed")
	}
	if !reflect.DeepEqual(requests, wantRequests) {
		t.Errorf("requests = %#v, want station-line order %#v", requests, wantRequests)
	}
}
