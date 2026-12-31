package cmd

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"io"
	"net/http"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"sync/atomic"
	"testing"

	"github.com/MstchCmBck/quai/departures"
	"github.com/spf13/cobra"
)

func TestDepartCommandDefinition(t *testing.T) {
	if got, want := departCmd.Use, "depart <station>"; got != want {
		t.Errorf("departCmd.Use = %q, want %q", got, want)
	}
	for _, name := range []string{"provider", "station", "line", "direction"} {
		if departCmd.Flags().Lookup(name) != nil {
			t.Errorf("departCmd registers a --%s flag, want it removed", name)
		}
	}
	if err := departCmd.Args(departCmd, nil); err == nil {
		t.Error("Args(nil) error = nil, want an argument count error")
	}
	if err := departCmd.Args(departCmd, []string{"Central"}); err != nil {
		t.Errorf("Args([Central]) error = %v, want nil", err)
	}
	if err := departCmd.Args(departCmd, []string{"Central", "extra"}); err == nil {
		t.Error("Args([Central extra]) error = nil, want an argument count error")
	}
}

func TestDeparturesRunERejectsInvalidStationArgs(t *testing.T) {
	tests := []struct {
		name string
		args []string
		want string
	}{
		{name: "missing", want: "accepts 1 arg(s), received 0"},
		{name: "extra", args: []string{"Central", "extra"}, want: "accepts 1 arg(s), received 2"},
		{name: "empty", args: []string{""}, want: "station cannot be empty"},
		{name: "blank", args: []string{"  "}, want: "station cannot be empty"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Setenv("HOME", t.TempDir())
			t.Setenv("XDG_CACHE_HOME", t.TempDir())

			stdout, _, err := executeDeparturesRunEForTest(t, tt.args...)
			if err == nil {
				t.Fatal("RunE() error = nil, want an invalid station argument error")
			}
			if err.Error() != tt.want {
				t.Errorf("RunE() error = %q, want %q", err, tt.want)
			}
			if stdout != "" {
				t.Errorf("RunE() stdout = %q, want empty", stdout)
			}
		})
	}
}

func TestDeparturesRunERequiresAPIKey(t *testing.T) {
	t.Setenv("HOME", t.TempDir())
	t.Setenv("XDG_CACHE_HOME", t.TempDir())

	stdout, _, err := executeDeparturesRunEForTest(t, "Central")
	if err == nil {
		t.Fatal("RunE() error = nil, want missing API key error")
	}
	want := "API key is not configured. Run 'quai init idfm --api-key YOUR_API_KEY' first"
	if err.Error() != want {
		t.Errorf("RunE() error = %q, want %q", err, want)
	}
	if stdout != "" {
		t.Errorf("RunE() stdout = %q, want empty", stdout)
	}
}

func TestDeparturesRunERejectsMalformedConfig(t *testing.T) {
	home := t.TempDir()
	t.Setenv("HOME", home)
	t.Setenv("XDG_CACHE_HOME", t.TempDir())
	writeDeparturesConfigForTest(t, home, "[providers.idfm]\napi_key = [")

	stdout, _, err := executeDeparturesRunEForTest(t, "Central")
	if err == nil {
		t.Fatal("RunE() error = nil, want malformed config error")
	}
	if !strings.Contains(err.Error(), "failed to load API key") {
		t.Errorf("RunE() error = %q, want failed to load API key", err)
	}
	if stdout != "" {
		t.Errorf("RunE() stdout = %q, want empty", stdout)
	}
}

func TestDeparturesRunEPropagatesReferentialError(t *testing.T) {
	requireXDGCacheDir(t)
	home := t.TempDir()
	cacheHome := t.TempDir()
	t.Setenv("HOME", home)
	t.Setenv("XDG_CACHE_HOME", cacheHome)
	writeDeparturesConfigForTest(t, home, "[providers.idfm]\napi_key = \"test-api-key\"\n")
	writeDeparturesCacheForTest(t, cacheHome, "stations.json", `[{"arrid":`)

	stdout, _, err := executeDeparturesRunEForTest(t, "Central")
	if err == nil {
		t.Fatal("RunE() error = nil, want referential initialization error")
	}
	wantErr := `unexpected EOF within "/0/arrid"`
	if !strings.Contains(err.Error(), wantErr) {
		t.Errorf("RunE() error = %q, want error containing %q", err.Error(), wantErr)
	}
	if stdout != "" {
		t.Errorf("RunE() stdout = %q, want empty", stdout)
	}
}

func TestDeparturesRunEWithCachedReferentials(t *testing.T) {
	requireXDGCacheDir(t)
	home := t.TempDir()
	cacheHome := t.TempDir()
	t.Setenv("HOME", home)
	t.Setenv("XDG_CACHE_HOME", cacheHome)
	writeDeparturesConfigForTest(t, home, "[providers.idfm]\napi_key = \"test-api-key\"\n")
	writeDeparturesCacheForTest(t, cacheHome, "stations.json", `[
	{"arrid":"stop-1","arrname":"Central","arrtype":"stop_area","arrtown":"Paris","zdaid":"area-1"}
]`)
	// A non-empty line cache prevents Warmup from fetching referentials.
	writeDeparturesCacheForTest(t, cacheHome, "lines.json", `[
	{"id_line":"line-1","name_line":"Line 1","networkname":"IDF","transportmode":"metro"}
]`)
	requests := fakeStopMonitoringTransportForTest(t)

	stdout, stderr, err := executeDeparturesRunEForTest(t, "Central")
	if err != nil {
		t.Fatalf("RunE() error = %v", err)
	}
	want := "Next departures from station Central:\n\nNo departures\n"
	if stdout != want {
		t.Errorf("RunE() stdout = %q, want %q", stdout, want)
	}
	if stderr != "" {
		t.Errorf("RunE() stderr = %q, want empty", stderr)
	}
	assertSingleStopMonitoringRequestForTest(t, *requests)
}

func TestDeparturesRunERejectsUnknownProviderFromConfig(t *testing.T) {
	home := t.TempDir()
	t.Setenv("HOME", home)
	t.Setenv("XDG_CACHE_HOME", t.TempDir())
	writeDeparturesConfigForTest(t, home, "provider = \"nope\"\n\n[providers.nope]\napi_key = \"test-api-key\"\n")

	stdout, stderr, err := executeDeparturesRunEForTest(t, "Central")
	if !errors.Is(err, departures.ErrUnknownProvider) {
		t.Fatalf("RunE() error = %v, want ErrUnknownProvider", err)
	}
	if !strings.Contains(err.Error(), "available: idfm") {
		t.Errorf("RunE() error = %q, want available provider list", err)
	}
	if stdout != "" {
		t.Errorf("RunE() stdout = %q, want empty", stdout)
	}
	if stderr != "" {
		t.Errorf("RunE() stderr = %q, want empty", stderr)
	}
}

func TestDeparturesRunEWithKeylessProvider(t *testing.T) {
	home := t.TempDir()
	t.Setenv("HOME", home)
	t.Setenv("XDG_CACHE_HOME", t.TempDir())

	name := newCommandTestProviderName("testcmd-keyless")
	fixedStation := departures.Station{
		ID:   "central",
		Name: "Central",
	}
	fixedDepartures := []departures.Departure{{
		Destination: "Test Destination",
	}}
	departures.Register(name, func(s departures.Settings) (departures.Provider, error) {
		if s.APIKey != "" {
			t.Errorf("factory API key = %q, want empty", s.APIKey)
		}
		return &keylessDeparturesTestProvider{
			name:       name,
			station:    fixedStation,
			departures: fixedDepartures,
		}, nil
	})

	writeDeparturesConfigForTest(t, home, fmt.Sprintf("provider = %q\n", name))
	stdout, stderr, err := executeDeparturesRunEForTest(t, "Central")
	if err != nil {
		t.Fatalf("RunE() error = %v", err)
	}
	want := "Next departures from station Central:\n\nLine :\n  🏫 Test Destination ➡️\n    --:--:-- ✅\n"
	if stdout != want {
		t.Errorf("RunE() stdout = %q, want %q", stdout, want)
	}
	if stderr != "" {
		t.Errorf("RunE() stderr = %q, want empty", stderr)
	}
}

func TestDeparturesRunEUsesActiveProviderKey(t *testing.T) {
	home := t.TempDir()
	t.Setenv("HOME", home)
	t.Setenv("XDG_CACHE_HOME", t.TempDir())

	name := newCommandTestProviderName("testcmd-keyed")
	departures.Register(name, func(s departures.Settings) (departures.Provider, error) {
		if s.APIKey != "active-key" {
			t.Errorf("factory API key = %q, want %q", s.APIKey, "active-key")
		}
		return &keylessDeparturesTestProvider{
			name:    name,
			station: departures.Station{ID: "central", Name: "Central"},
		}, nil
	})

	writeDeparturesConfigForTest(t, home, fmt.Sprintf("provider = %q\n\n[providers.idfm]\napi_key = \"idfm-key\"\n\n[providers.%s]\napi_key = \"active-key\"\n", name, name))

	stdout, stderr, err := executeDeparturesRunEForTest(t, "Central")
	if err != nil {
		t.Fatalf("RunE() error = %v", err)
	}
	want := "Next departures from station Central:\n\nNo departures\n"
	if stdout != want {
		t.Errorf("RunE() stdout = %q, want %q", stdout, want)
	}
	if stderr != "" {
		t.Errorf("RunE() stderr = %q, want empty", stderr)
	}
}

func TestDeparturesRunEForwardsStationArgument(t *testing.T) {
	home := t.TempDir()
	t.Setenv("HOME", home)
	t.Setenv("XDG_CACHE_HOME", t.TempDir())

	name := newCommandTestProviderName("testcmd-forward")
	provider := &stationRecordingProvider{
		name:    name,
		station: departures.Station{ID: "chatelet", Name: "Châtelet"},
	}
	departures.Register(name, func(departures.Settings) (departures.Provider, error) {
		return provider, nil
	})

	writeDeparturesConfigForTest(t, home, fmt.Sprintf("provider = %q\n\n[providers.%s]\napi_key = \"test-api-key\"\n", name, name))

	stdout, stderr, err := executeDeparturesRunEForTest(t, "Châtelet")
	if err != nil {
		t.Fatalf("RunE() error = %v", err)
	}
	if got, want := provider.receivedName, "Châtelet"; got != want {
		t.Errorf("FindStation() name = %q, want %q", got, want)
	}
	want := "Next departures from station Châtelet:\n\nNo departures\n"
	if stdout != want {
		t.Errorf("RunE() stdout = %q, want %q", stdout, want)
	}
	if stderr != "" {
		t.Errorf("RunE() stderr = %q, want empty", stderr)
	}
}

type stationRecordingProvider struct {
	name         string
	station      departures.Station
	receivedName string
}

func (p *stationRecordingProvider) Name() string { return p.name }

func (p *stationRecordingProvider) FindStation(_ context.Context, name string) (departures.Station, error) {
	p.receivedName = name
	return p.station, nil
}

func (p *stationRecordingProvider) Departures(context.Context, departures.Station) ([]departures.Departure, error) {
	return nil, nil
}

type keylessDeparturesTestProvider struct {
	name       string
	station    departures.Station
	departures []departures.Departure
}

func (p *keylessDeparturesTestProvider) Name() string { return p.name }

func (p *keylessDeparturesTestProvider) FindStation(_ context.Context, name string) (departures.Station, error) {
	if name != p.station.Name {
		return departures.Station{}, departures.ErrStationNotFound
	}
	return p.station, nil
}

func (p *keylessDeparturesTestProvider) Departures(context.Context, departures.Station) ([]departures.Departure, error) {
	return p.departures, nil
}

func TestDeparturesRunESelectsProvider(t *testing.T) {
	tests := []struct {
		name   string
		config string
	}{
		{
			name:   "configured provider",
			config: "provider = \"idfm\"\n\n[providers.idfm]\napi_key = \"test-api-key\"\n",
		},
		{
			name:   "default provider fallback",
			config: "[providers.idfm]\napi_key = \"test-api-key\"\n",
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			requireXDGCacheDir(t)
			home := t.TempDir()
			cacheHome := t.TempDir()
			t.Setenv("HOME", home)
			t.Setenv("XDG_CACHE_HOME", cacheHome)
			writeDeparturesConfigForTest(t, home, tt.config)
			writeDeparturesReferentialsForTest(t, cacheHome)
			requests := fakeStopMonitoringTransportForTest(t)

			stdout, stderr, err := executeDeparturesRunEForTest(t, "Central")
			if err != nil {
				t.Fatalf("RunE() error = %v", err)
			}
			want := "Next departures from station Central:\n\nNo departures\n"
			if stdout != want {
				t.Errorf("RunE() stdout = %q, want %q", stdout, want)
			}
			if stderr != "" {
				t.Errorf("RunE() stderr = %q, want empty", stderr)
			}
			assertSingleStopMonitoringRequestForTest(t, *requests)
		})
	}
}

func requireXDGCacheDir(t *testing.T) {
	t.Helper()
	if runtime.GOOS != "linux" {
		t.Skip("os.UserCacheDir ignores XDG_CACHE_HOME on " + runtime.GOOS)
	}
}

var commandTestProviderNameID atomic.Uint64

func newCommandTestProviderName(prefix string) string {
	return fmt.Sprintf("%s-%d", prefix, commandTestProviderNameID.Add(1))
}

func executeDeparturesRunEForTest(t *testing.T, args ...string) (string, string, error) {
	t.Helper()
	var stdout, stderr bytes.Buffer
	command := &cobra.Command{
		Use:           departCmd.Use,
		Args:          departCmd.Args,
		RunE:          departCmd.RunE,
		SilenceErrors: true,
		SilenceUsage:  true,
	}
	command.SetArgs(args)
	command.SetContext(context.Background())
	command.SetOut(&stdout)
	command.SetErr(&stderr)
	err := command.Execute()
	return stdout.String(), stderr.String(), err
}

func writeDeparturesConfigForTest(t *testing.T, home, contents string) {
	t.Helper()
	path := filepath.Join(home, ".config", "quai", "config.toml")
	if err := os.MkdirAll(filepath.Dir(path), 0o700); err != nil {
		t.Fatalf("create config directory: %v", err)
	}
	if err := os.WriteFile(path, []byte(contents), 0o600); err != nil {
		t.Fatalf("write config: %v", err)
	}
}

type departuresRoundTripFunc func(*http.Request) (*http.Response, error)

func (f departuresRoundTripFunc) RoundTrip(r *http.Request) (*http.Response, error) {
	return f(r)
}

func fakeStopMonitoringTransportForTest(t *testing.T) *[]*http.Request {
	t.Helper()
	var requests []*http.Request
	oldTransport := http.DefaultTransport
	http.DefaultTransport = departuresRoundTripFunc(func(r *http.Request) (*http.Response, error) {
		requests = append(requests, r)
		if r.URL.Host != "prim.iledefrance-mobilites.fr" || r.URL.Path != "/marketplace/stop-monitoring" {
			return nil, fmt.Errorf("unexpected request URL %q", r.URL)
		}
		return &http.Response{
			StatusCode: http.StatusOK,
			Header:     make(http.Header),
			Body: io.NopCloser(strings.NewReader(`{
				"Siri": {"ServiceDelivery": {"StopMonitoringDelivery": []}}
			}`)),
			Request: r,
		}, nil
	})
	t.Cleanup(func() {
		http.DefaultTransport = oldTransport
	})
	return &requests
}

func assertSingleStopMonitoringRequestForTest(t *testing.T, requests []*http.Request) {
	t.Helper()
	if len(requests) != 1 {
		t.Fatalf("stop-monitoring requests = %d, want 1", len(requests))
	}
	r := requests[0]
	query := r.URL.Query()
	if got, want := query.Get("MonitoringRef"), "STIF:StopArea:SP:area-1:"; got != want {
		t.Errorf("MonitoringRef = %q, want %q", got, want)
	}
	if query.Has("LineRef") {
		t.Errorf("LineRef = %q, want absent", query.Get("LineRef"))
	}
	if len(query) != 1 {
		t.Errorf("request query = %v, want only MonitoringRef", query)
	}
	if got := r.Header.Get("apikey"); got != "test-api-key" {
		t.Errorf("apikey header = %q, want test-api-key", got)
	}
}

func writeDeparturesReferentialsForTest(t *testing.T, cacheHome string) {
	t.Helper()
	writeDeparturesCacheForTest(t, cacheHome, "stations.json", `[
	{"arrid":"stop-1","arrname":"Central","arrtype":"stop_area","arrtown":"Paris","zdaid":"area-1"}
]`)
	writeDeparturesCacheForTest(t, cacheHome, "lines.json", `[
	{"id_line":"line-1","name_line":"Line 1","networkname":"IDF","transportmode":"metro"}
]`)
}

func writeDeparturesCacheForTest(t *testing.T, cacheHome, name, contents string) {
	t.Helper()
	dir := filepath.Join(cacheHome, "quai", "idfm")
	if err := os.MkdirAll(dir, 0o700); err != nil {
		t.Fatalf("create cache directory: %v", err)
	}
	if err := os.WriteFile(filepath.Join(dir, name), []byte(contents), 0o600); err != nil {
		t.Fatalf("write %s cache: %v", name, err)
	}
}
