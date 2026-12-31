package idfm

import (
	"context"
	"encoding/json/v2"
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
						"LineRef": {"value": "STIF:Line::line-1:"},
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

const characterizationLinesFixture = `[
	{"id_line": "line-1", "name_line": "Line 1", "networkname": "IDF", "transportmode": "metro"},
	{"id_line": "line-2", "name_line": "Line 2", "networkname": "IDF", "transportmode": "bus"},
	{"id_line": "line-3", "name_line": "Line 3", "networkname": "IDF", "transportmode": "tram"}
]`

const characterizationStationsCacheFixture = `[
	{"arrid": "stop-1", "arrname": "Central", "arrtype": "stop_area", "arrtown": "Paris", "zdaid": "42587"}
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
						"LineRef": {"value": "STIF:Line::line-1:"},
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

const (
	characterizationArretsPath = "/api/explore/v2.1/catalog/datasets/arrets/exports/json"
	characterizationLinesPath  = "/api/explore/v2.1/catalog/datasets/referentiel-des-lignes/exports/json"
	characterizationPrimPath   = "/marketplace/stop-monitoring"
)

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

func characterizationLineRecords() []lineJSON {
	return []lineJSON{
		{ID: "line-1", Name: "Line 1", Network: "IDF", TransportMode: "metro"},
		{ID: "line-2", Name: "Line 2", Network: "IDF", TransportMode: "bus"},
		{ID: "line-3", Name: "Line 3", Network: "IDF", TransportMode: "tram"},
	}
}

func seedCharacterizationBoardCaches(t *testing.T, p *provider) {
	t.Helper()
	writeStationCacheForTest(t, p.dir, characterizationStationsCacheFixture)
	writeLineCacheForTest(t, p.dir, characterizationBoardLinesCacheFixture)
}

func readCacheGenerationForTest(t *testing.T, dir string) string {
	t.Helper()
	contents, err := os.ReadFile(filepath.Join(dir, "index.json"))
	if err != nil {
		t.Fatalf("read cache index: %v", err)
	}
	var index struct {
		Generation string `json:"generation"`
	}
	if err := json.Unmarshal(contents, &index); err != nil {
		t.Fatalf("decode cache index: %v", err)
	}
	if index.Generation == "" {
		t.Fatal("cache index generation is empty")
	}
	return index.Generation
}

func assertCacheDirectoryEntriesForTest(t *testing.T, dir string, want ...string) {
	t.Helper()
	entries, err := os.ReadDir(dir)
	if err != nil {
		t.Fatalf("read cache directory: %v", err)
	}
	got := make([]string, 0, len(entries))
	for _, entry := range entries {
		got = append(got, entry.Name())
	}
	if !reflect.DeepEqual(got, want) {
		t.Fatalf("cache directory entries = %#v, want %#v", got, want)
	}
}

func TestStopMonitoringCharacterizationWireFormat(t *testing.T) {
	p := newCharacterizationProvider(t)
	p.lines = characterizationLineRecords()
	var requests []*http.Request
	swapHTTPClientForTest(p, characterizationRoundTripFunc(func(r *http.Request) (*http.Response, error) {
		requests = append(requests, r)
		return characterizationHTTPResponse(http.StatusOK, characterizationPrimStopMonitoringBody), nil
	}))

	got, err := p.stopMonitoring(context.Background(), "STIF:StopArea:SP:42587:")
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
	if r.URL.Path != characterizationPrimPath {
		t.Errorf("request path = %q, want %q", r.URL.Path, characterizationPrimPath)
	}
	if got := r.URL.Query().Get("MonitoringRef"); got != "STIF:StopArea:SP:42587:" {
		t.Errorf("MonitoringRef = %q, want STIF:StopArea:SP:42587:", got)
	}
	if _, present := r.URL.Query()["LineRef"]; present {
		t.Errorf("LineRef query parameter is present, want absent: %q", r.URL.RawQuery)
	}
	if got := len(r.URL.Query()); got != 1 {
		t.Errorf("query parameter count = %d, want 1: %q", got, r.URL.RawQuery)
	}
	if got := r.Header.Get("apikey"); got != "test-api-key" {
		t.Errorf("apikey header = %q, want test-api-key", got)
	}
	if got := r.Header.Get("Accept"); got != "application/json" {
		t.Errorf("Accept header = %q, want application/json", got)
	}

	// Characterization: metro names are prettified without Network, the
	// status switch accepts the fixture's mixed-case "OnTime", and MI09 is
	// ignored because only longTrain/shortTrain alter VehicleType.
	want := []departures.Departure{{
		Line:                  departures.Line{ID: "line-1", Name: "🚇Metro Line 1", VehicleType: departures.Metro},
		Destination:           "Melun",
		Platform:              "4",
		Status:                departures.OnTime,
		AimedArrivalTime:      time.Date(2026, time.March, 4, 9, 0, 0, 0, time.UTC),
		AimedDepartureTime:    time.Date(2026, time.March, 4, 9, 1, 0, 0, time.UTC),
		ExpectedArrivalTime:   time.Date(2026, time.March, 4, 9, 2, 0, 0, time.UTC),
		ExpectedDepartureTime: time.Date(2026, time.March, 4, 9, 3, 0, 0, time.UTC),
	}}
	if !reflect.DeepEqual(got, want) {
		t.Errorf("stopMonitoring() departures = %#v, want %#v", got, want)
	}
}

func TestStopMonitoringCharacterizationErrorsAndDefaults(t *testing.T) {
	// VehicleFeatureRef is no longer returned. MI09 and an absent feature both
	// leave this metro line as Metro; only longTrain/shortTrain change its type.
	tests := []struct {
		name            string
		status          int
		body            string
		wantErr         string
		exactErr        bool
		wantCount       int
		wantDestination string
		wantVehicleType departures.VehicleType
	}{
		{
			name:     "non-200 response",
			status:   http.StatusInternalServerError,
			body:     characterizationPrimStopMonitoringBody,
			wantErr:  "get request on endpoint StopMonitoring fails",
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
			wantVehicleType: departures.Metro,
		},
		{
			name:            "missing vehicle feature",
			body:            strings.Replace(characterizationPrimStopMonitoringBody, `"VehicleFeatureRef": "MI09",`, "", 1),
			wantCount:       1,
			wantDestination: "Melun",
			wantVehicleType: departures.Metro,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			p := newCharacterizationProvider(t)
			p.lines = characterizationLineRecords()
			status := tt.status
			if status == 0 {
				status = http.StatusOK
			}
			swapHTTPClientForTest(p, characterizationRoundTripFunc(func(r *http.Request) (*http.Response, error) {
				return characterizationHTTPResponse(status, tt.body), nil
			}))

			got, err := p.stopMonitoring(context.Background(), "STIF:StopArea:SP:42587:")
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
			if got[0].Line.VehicleType != tt.wantVehicleType {
				t.Errorf("vehicle type = %v, want %v", got[0].Line.VehicleType, tt.wantVehicleType)
			}
		})
	}
}

func TestWarmupCharacterizationColdCacheDatasets(t *testing.T) {
	cacheDir := filepath.Join(t.TempDir(), "quai", providerName)
	p := newTestProviderAt(t, cacheDir)
	var requestPaths []string
	swapHTTPClientForTest(p, characterizationRoundTripFunc(func(r *http.Request) (*http.Response, error) {
		requestPaths = append(requestPaths, r.URL.Path)
		var body string
		switch r.URL.Path {
		case characterizationArretsPath:
			body = characterizationArretsFixture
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
	if !p.warm {
		t.Fatal("warm = false after successful Warmup(), want true")
	}
	if err := p.Warmup(context.Background()); err != nil {
		t.Fatalf("second Warmup() error = %v", err)
	}

	wantRequestPaths := []string{characterizationArretsPath, characterizationLinesPath}
	if !reflect.DeepEqual(requestPaths, wantRequestPaths) {
		t.Errorf("request paths = %#v, want %#v", requestPaths, wantRequestPaths)
	}
	wantArrets := []arretJSON{
		{StopPointRef: "stop-1", Name: "Central", Type: "stop_area", Town: "Paris", StopAreaRef: "area-1"},
		{StopPointRef: "stop-2", Name: "Central", Type: "stop_area", Town: "Paris", StopAreaRef: "area-1"},
		{StopPointRef: "stop-3", Name: "North", Type: "stop_point", Town: "Lyon", StopAreaRef: "area-2"},
	}
	if !reflect.DeepEqual(p.arrets, wantArrets) {
		t.Errorf("p.arrets = %#v, want %#v", p.arrets, wantArrets)
	}
	wantLines := characterizationLineRecords()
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
	generation := readCacheGenerationForTest(t, cacheDir)
	wantCacheFiles := []string{
		"index.json",
		"lines." + generation + ".json",
		"stations." + generation + ".json",
	}
	if !reflect.DeepEqual(cacheFiles, wantCacheFiles) {
		t.Errorf("cache files = %#v, want %#v", cacheFiles, wantCacheFiles)
	}

	cachedArrets, err := cache.New[arretJSON](cacheDir).Load("stations")
	if err != nil {
		t.Fatalf("load stations cache: %v", err)
	}
	if !reflect.DeepEqual(cachedArrets, wantArrets) {
		t.Errorf("stations cache = %#v, want raw arrets %#v", cachedArrets, wantArrets)
	}
	cachedLines, err := cache.New[lineJSON](cacheDir).Load("lines")
	if err != nil {
		t.Fatalf("load lines cache: %v", err)
	}
	if !reflect.DeepEqual(cachedLines, wantLines) {
		t.Errorf("lines cache = %#v, want %#v", cachedLines, wantLines)
	}
}

func TestFindStationColdCacheLoadsAndMemoisesReferentials(t *testing.T) {
	p := newTestProvider(t)
	var requestPaths []string
	swapHTTPClientForTest(p, characterizationRoundTripFunc(func(r *http.Request) (*http.Response, error) {
		requestPaths = append(requestPaths, r.URL.Path)
		var body string
		switch r.URL.Path {
		case characterizationArretsPath:
			body = characterizationArretsFixture
		case characterizationLinesPath:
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
	want := departures.Station{ID: "area-1", Name: "Central", Town: "Paris"}
	if !reflect.DeepEqual(got, want) {
		t.Errorf("FindStation() = %#v, want %#v", got, want)
	}
	wantRequestPaths := []string{characterizationArretsPath, characterizationLinesPath}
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

func TestDeparturesUsesOneStopMonitoringRequestAfterColdCacheWarmup(t *testing.T) {
	p := newCharacterizationProvider(t)
	var requestPaths []string
	var primRequests []*http.Request
	swapHTTPClientForTest(p, characterizationRoundTripFunc(func(r *http.Request) (*http.Response, error) {
		requestPaths = append(requestPaths, r.URL.Path)
		var body string
		switch r.URL.Path {
		case characterizationArretsPath:
			body = characterizationArretsFixture
		case characterizationLinesPath:
			body = characterizationLinesFixture
		case characterizationPrimPath:
			primRequests = append(primRequests, r)
			body = characterizationNoDeparturesBody
		default:
			return nil, fmt.Errorf("unexpected request path %q", r.URL.Path)
		}
		return characterizationHTTPResponse(http.StatusOK, body), nil
	}))

	got, err := p.Departures(context.Background(), departures.Station{ID: "area-1"})
	if err != nil {
		t.Fatalf("Departures() error = %v", err)
	}
	if len(got) != 0 {
		t.Errorf("Departures() = %#v, want no departures", got)
	}
	wantRequestPaths := []string{characterizationArretsPath, characterizationLinesPath, characterizationPrimPath}
	if !reflect.DeepEqual(requestPaths, wantRequestPaths) {
		t.Errorf("request paths = %#v, want %#v", requestPaths, wantRequestPaths)
	}
	if len(primRequests) != 1 {
		t.Fatalf("stop-monitoring requests = %d, want 1", len(primRequests))
	}
	query := primRequests[0].URL.Query()
	if got := query.Get("MonitoringRef"); got != "STIF:StopArea:SP:area-1:" {
		t.Errorf("MonitoringRef = %q, want STIF:StopArea:SP:area-1:", got)
	}
	if _, present := query["LineRef"]; present {
		t.Errorf("LineRef query parameter is present, want absent: %q", primRequests[0].URL.RawQuery)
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

			got, err := p.stopMonitoring(context.Background(), "STIF:StopArea:SP:42587:")
			if err != nil {
				t.Fatalf("stopMonitoring() error = %v", err)
			}
			if len(got) != tt.wantCount {
				t.Errorf("len(stopMonitoring()) = %d, want %d", len(got), tt.wantCount)
			}
			for i, departure := range got {
				wantLine := departures.Line{Name: "unknown", VehicleType: departures.UnknownVehicleType}
				if departure.Line != wantLine {
					t.Errorf("departure %d line = %#v, want missing-LineRef fallback %#v", i, departure.Line, wantLine)
				}
			}
		})
	}
}

func TestDeparturesCharacterizationGoldenBoard(t *testing.T) {
	p := newCharacterizationProvider(t)
	seedCharacterizationBoardCaches(t, p)

	aimedArrival := time.Date(2026, time.March, 4, 9, 15, 0, 0, time.UTC)
	aimedDeparture := time.Date(2026, time.March, 4, 9, 16, 0, 0, time.UTC)
	expectedArrival := time.Date(2026, time.March, 4, 9, 17, 0, 0, time.UTC)
	expectedDeparture := time.Date(2026, time.March, 4, 9, 18, 0, 0, time.UTC)
	body := fmt.Sprintf(
		characterizationGoldenStopMonitoringBodyFormat,
		aimedArrival.Format(time.RFC3339),
		aimedDeparture.Format(time.RFC3339),
		expectedArrival.Format(time.RFC3339),
		expectedDeparture.Format(time.RFC3339),
	)

	var requests []*http.Request
	swapHTTPClientForTest(p, characterizationRoundTripFunc(func(r *http.Request) (*http.Response, error) {
		requests = append(requests, r)
		if r.URL.Path != characterizationPrimPath {
			return nil, fmt.Errorf("unexpected request path %q", r.URL.Path)
		}
		return characterizationHTTPResponse(http.StatusOK, body), nil
	}))

	got, err := departures.Fetch(context.Background(), p, "Central")
	if err != nil {
		t.Fatalf("Fetch() error = %v", err)
	}
	// The spaced spelling "On Time" also maps to OnTime, while MI09 leaves
	// the prettified metro line's VehicleType unchanged.
	want := departures.Board{
		Station: departures.Station{ID: "42587", Name: "Central", Town: "Paris"},
		Departures: []departures.Departure{{
			Line:                  departures.Line{ID: "line-1", Name: "🚇Metro Line 1", VehicleType: departures.Metro},
			Destination:           "Melun",
			Platform:              "4",
			Status:                departures.OnTime,
			AimedArrivalTime:      aimedArrival,
			AimedDepartureTime:    aimedDeparture,
			ExpectedArrivalTime:   expectedArrival,
			ExpectedDepartureTime: expectedDeparture,
		}},
	}
	if !reflect.DeepEqual(got, want) {
		t.Errorf("Fetch() board = %#v, want %#v", got, want)
	}
	if len(requests) != 1 {
		t.Fatalf("request count = %d, want 1", len(requests))
	}
	query := requests[0].URL.Query()
	if got := query.Get("MonitoringRef"); got != "STIF:StopArea:SP:42587:" {
		t.Errorf("MonitoringRef = %q, want STIF:StopArea:SP:42587:", got)
	}
	if _, present := query["LineRef"]; present {
		t.Errorf("LineRef query parameter is present, want absent: %q", requests[0].URL.RawQuery)
	}
}

func TestDeparturesCharacterizationPropagatesStopMonitoringError(t *testing.T) {
	p := newCharacterizationProvider(t)
	seedCharacterizationBoardCaches(t, p)

	requestCount := 0
	swapHTTPClientForTest(p, characterizationRoundTripFunc(func(r *http.Request) (*http.Response, error) {
		requestCount++
		return characterizationHTTPResponse(http.StatusInternalServerError, characterizationPrimStopMonitoringBody), nil
	}))

	got, err := departures.Fetch(context.Background(), p, "Central")
	if err == nil {
		t.Fatal("Fetch() error = nil, want stop-monitoring failure")
	}
	if want := "get request on endpoint StopMonitoring fails"; err.Error() != want {
		t.Errorf("Fetch() error = %q, want %q", err, want)
	}
	if !reflect.DeepEqual(got, departures.Board{}) {
		t.Errorf("Fetch() board = %#v, want zero value on error", got)
	}
	if requestCount != 1 {
		t.Errorf("request count = %d, want 1", requestCount)
	}
}
