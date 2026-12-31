package idfm

import (
	"context"
	"errors"
	"fmt"
	"net/http"
	"path/filepath"
	"reflect"
	"runtime"
	"testing"
	"time"

	"github.com/MstchCmBck/quai/cache"
	"github.com/MstchCmBck/quai/departures"
)

func TestNewWithExplicitSettings(t *testing.T) {
	dir := t.TempDir()
	p := newTestProviderAt(t, dir)
	if p.dir != dir {
		t.Errorf("dir = %q, want %q", p.dir, dir)
	}
	if p.apiKey != "k" {
		t.Errorf("apiKey = %q, want k", p.apiKey)
	}
	if p.client == nil || p.client.Timeout != 30*time.Second {
		t.Errorf("client = %#v, want a client with a 30s timeout", p.client)
	}
	if got := p.Name(); got != "idfm" {
		t.Errorf("Name() = %q, want idfm", got)
	}
}

func TestNewRequiresAPIKey(t *testing.T) {
	constructed, err := New(departures.Settings{CacheDir: t.TempDir()})
	if !errors.Is(err, departures.ErrMissingAPIKey) {
		t.Fatalf("New() error = %v, want ErrMissingAPIKey", err)
	}
	if constructed != nil {
		t.Errorf("New() provider = %#v, want nil", constructed)
	}
}

func TestNewUsesProviderNamespacedUserCacheDir(t *testing.T) {
	requireXDGCacheDir(t)
	cacheHome := t.TempDir()
	t.Setenv("XDG_CACHE_HOME", cacheHome)

	constructed, err := New(departures.Settings{APIKey: "k"})
	if err != nil {
		t.Fatalf("New() error = %v", err)
	}
	p := constructed.(*provider)
	want := filepath.Join(cacheHome, "quai", providerName)
	if p.dir != want {
		t.Errorf("dir = %q, want %q", p.dir, want)
	}
}

func TestNewRejectsInvalidUserCacheDir(t *testing.T) {
	requireXDGCacheDir(t)
	t.Setenv("HOME", t.TempDir())
	t.Setenv("XDG_CACHE_HOME", "relative-cache")

	constructed, err := New(departures.Settings{APIKey: "k"})
	if err == nil {
		t.Fatal("New() error = nil, want cache directory error")
	}
	if constructed != nil {
		t.Errorf("New() provider = %#v, want nil", constructed)
	}
	wantErr := "path in $XDG_CACHE_HOME is relative"
	if err.Error() != wantErr {
		t.Errorf("New() error = %q, want unwrapped error %q", err, wantErr)
	}
}

func TestFindStationLoadsReferentialsLazily(t *testing.T) {
	p := newTestProvider(t)
	writeStationCacheForTest(t, p.dir, characterizationStationsCacheFixture)
	writeLineCacheForTest(t, p.dir, characterizationBoardLinesCacheFixture)
	requestCount := 0
	failHTTPRequestsForTest(p, &requestCount)

	got, err := p.FindStation(context.Background(), "Central")
	if err != nil {
		t.Fatalf("FindStation() error = %v", err)
	}
	want := departures.Station{ID: "42587", Name: "Central", Town: "Paris"}
	if !reflect.DeepEqual(got, want) {
		t.Errorf("FindStation() = %#v, want %#v", got, want)
	}
	if !p.warm {
		t.Error("warm = false after FindStation(), want true")
	}
	if requestCount != 0 {
		t.Errorf("request count = %d, want 0", requestCount)
	}
	assertCacheDirectoryEntriesForTest(t, p.dir, "lines.json", "stations.json")
}

func TestFindStationNotFound(t *testing.T) {
	p := &provider{warm: true}
	got, err := p.FindStation(context.Background(), "Central")
	if !errors.Is(err, departures.ErrStationNotFound) {
		t.Errorf("FindStation() error = %v, want ErrStationNotFound", err)
	}
	wantErr := "No stations exist with the name Central"
	if err == nil || err.Error() != wantErr {
		t.Errorf("FindStation() error = %q, want %q", err, wantErr)
	}
	if !reflect.DeepEqual(got, departures.Station{}) {
		t.Errorf("FindStation() station = %#v, want zero value", got)
	}
}

func TestWarmupRetriesAfterErrorAndMemoisesSuccess(t *testing.T) {
	const (
		arretsPath = characterizationArretsPath
		linesPath  = characterizationLinesPath
	)
	p := newTestProvider(t)
	var requestPaths []string
	failLines := true
	swapHTTPClientForTest(p, characterizationRoundTripFunc(func(r *http.Request) (*http.Response, error) {
		requestPaths = append(requestPaths, r.URL.Path)
		var body string
		switch r.URL.Path {
		case arretsPath:
			body = characterizationArretsFixture
		case linesPath:
			if failLines {
				return characterizationHTTPResponse(http.StatusInternalServerError, characterizationLinesFixture), nil
			}
			body = characterizationLinesFixture
		default:
			return nil, fmt.Errorf("unexpected request path %q", r.URL.Path)
		}
		return characterizationHTTPResponse(http.StatusOK, body), nil
	}))

	err := p.Warmup(context.Background())
	if err == nil || err.Error() != "unexpected HTTP status: 500" {
		t.Fatalf("Warmup() error = %v, want Unexpected HTTP status: 500", err)
	}
	if p.warm {
		t.Fatal("warm = true after failed Warmup(), want false")
	}

	failLines = false
	if err := p.Warmup(context.Background()); err != nil {
		t.Fatalf("second Warmup() error = %v", err)
	}
	if !p.warm {
		t.Fatal("warm = false after successful Warmup(), want true")
	}
	if err := p.Warmup(context.Background()); err != nil {
		t.Fatalf("third Warmup() error = %v", err)
	}
	wantRequestPaths := []string{arretsPath, linesPath, linesPath}
	if !reflect.DeepEqual(requestPaths, wantRequestPaths) {
		t.Errorf("request paths = %#v, want %#v", requestPaths, wantRequestPaths)
	}
}

func TestWarmupLineFailureKeepsStationsInOneGeneration(t *testing.T) {
	p := newTestProvider(t)
	failLines := true
	var requestPaths []string
	swapHTTPClientForTest(p, characterizationRoundTripFunc(func(r *http.Request) (*http.Response, error) {
		requestPaths = append(requestPaths, r.URL.Path)
		var body string
		switch r.URL.Path {
		case characterizationArretsPath:
			body = characterizationArretsFixture
		case characterizationLinesPath:
			if failLines {
				return characterizationHTTPResponse(http.StatusInternalServerError, characterizationLinesFixture), nil
			}
			body = characterizationLinesFixture
		default:
			return nil, fmt.Errorf("unexpected request path %q", r.URL.Path)
		}
		return characterizationHTTPResponse(http.StatusOK, body), nil
	}))

	err := p.Warmup(context.Background())
	if err == nil || err.Error() != "unexpected HTTP status: 500" {
		t.Fatalf("Warmup() error = %v, want unexpected HTTP status: 500", err)
	}
	if p.warm {
		t.Fatal("warm = true after failed Warmup(), want false")
	}
	failedGeneration := readCacheGenerationForTest(t, p.dir)
	assertCacheDirectoryEntriesForTest(t, p.dir,
		"index.json",
		"stations."+failedGeneration+".json",
	)
	cachedStations, err := cache.New[arretJSON](p.dir).Load("stations")
	if err != nil {
		t.Fatalf("load stations after line failure: %v", err)
	}
	if !reflect.DeepEqual(cachedStations, p.arrets) {
		t.Errorf("stations after line failure = %#v, want %#v", cachedStations, p.arrets)
	}
	cachedLines, err := cache.New[lineJSON](p.dir).Load("lines")
	if err != nil {
		t.Fatalf("load lines after line failure: %v", err)
	}
	if cachedLines != nil {
		t.Errorf("lines after line failure = %#v, want no lines entry", cachedLines)
	}

	failLines = false
	if err := p.Warmup(context.Background()); err != nil {
		t.Fatalf("retry Warmup() error = %v", err)
	}
	if !p.warm {
		t.Fatal("warm = false after successful retry, want true")
	}
	retryGeneration := readCacheGenerationForTest(t, p.dir)
	assertCacheDirectoryEntriesForTest(t, p.dir,
		"index.json",
		"lines."+retryGeneration+".json",
		"stations."+retryGeneration+".json",
	)
	cachedStations, err = cache.New[arretJSON](p.dir).Load("stations")
	if err != nil {
		t.Fatalf("load stations after retry: %v", err)
	}
	if !reflect.DeepEqual(cachedStations, p.arrets) {
		t.Errorf("stations after retry = %#v, want %#v", cachedStations, p.arrets)
	}
	cachedLines, err = cache.New[lineJSON](p.dir).Load("lines")
	if err != nil {
		t.Fatalf("load lines after retry: %v", err)
	}
	if !reflect.DeepEqual(cachedLines, p.lines) {
		t.Errorf("lines after retry = %#v, want %#v", cachedLines, p.lines)
	}
	wantRequestPaths := []string{characterizationArretsPath, characterizationLinesPath, characterizationLinesPath}
	if !reflect.DeepEqual(requestPaths, wantRequestPaths) {
		t.Errorf("request paths = %#v, want %#v", requestPaths, wantRequestPaths)
	}
}

func TestWarmupCommitsBothReferentialsInOneGeneration(t *testing.T) {
	p := newTestProvider(t)
	swapHTTPClientForTest(p, characterizationRoundTripFunc(func(r *http.Request) (*http.Response, error) {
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
	generation := readCacheGenerationForTest(t, p.dir)
	assertCacheDirectoryEntriesForTest(t, p.dir,
		"index.json",
		"lines."+generation+".json",
		"stations."+generation+".json",
	)
	cachedStations, err := cache.New[arretJSON](p.dir).Load("stations")
	if err != nil {
		t.Fatalf("load stations: %v", err)
	}
	if !reflect.DeepEqual(cachedStations, p.arrets) {
		t.Errorf("stations cache = %#v, want %#v", cachedStations, p.arrets)
	}
	cachedLines, err := cache.New[lineJSON](p.dir).Load("lines")
	if err != nil {
		t.Fatalf("load lines: %v", err)
	}
	if !reflect.DeepEqual(cachedLines, p.lines) {
		t.Errorf("lines cache = %#v, want %#v", cachedLines, p.lines)
	}
}

func TestDeparturesRejectsMissingAPIKeyBeforeRequests(t *testing.T) {
	p := newTestProvider(t)
	p.apiKey = ""
	requestCount := 0
	swapHTTPClientForTest(p, characterizationRoundTripFunc(func(r *http.Request) (*http.Response, error) {
		requestCount++
		return characterizationHTTPResponse(http.StatusOK, characterizationNoDeparturesBody), nil
	}))

	got, err := p.Departures(context.Background(), departures.Station{
		ID: "42587",
	})
	if !errors.Is(err, departures.ErrMissingAPIKey) {
		t.Errorf("Departures() error = %v, want ErrMissingAPIKey", err)
	}
	if got != nil {
		t.Errorf("Departures() = %#v, want nil", got)
	}
	if requestCount != 0 {
		t.Errorf("request count = %d, want 0", requestCount)
	}
	if p.warm {
		t.Error("warm = true after missing-key Departures(), want false")
	}
}

func requireXDGCacheDir(t *testing.T) {
	t.Helper()
	if runtime.GOOS != "linux" {
		t.Skip("os.UserCacheDir ignores XDG_CACHE_HOME on " + runtime.GOOS)
	}
}
