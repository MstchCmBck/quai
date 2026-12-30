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

func TestDeparturesCmdProperties(t *testing.T) {
	if departuresCmd.Use != "departures" {
		t.Errorf("departuresCmd.Use = %q, want %q", departuresCmd.Use, "departures")
	}
	if departuresCmd.Short == "" {
		t.Error("departuresCmd.Short is empty")
	}
	if departuresCmd.Long == "" {
		t.Error("departuresCmd.Long is empty")
	}
	if departuresCmd.RunE == nil {
		t.Fatal("departuresCmd.RunE is nil")
	}

	tests := []struct {
		name         string
		shorthand    string
		wantRequired bool
	}{
		{name: "station", shorthand: "s", wantRequired: true},
		{name: "line", shorthand: "l"},
		{name: "direction", shorthand: "d"},
		{name: "provider", shorthand: "p"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			flag := departuresCmd.Flags().Lookup(tt.name)
			if flag == nil {
				t.Fatalf("flag --%s is not registered", tt.name)
			}
			if flag.Shorthand != tt.shorthand {
				t.Errorf("--%s shorthand = %q, want %q", tt.name, flag.Shorthand, tt.shorthand)
			}
			if flag.DefValue != "" {
				t.Errorf("--%s default = %q, want empty", tt.name, flag.DefValue)
			}
			required := flag.Annotations[cobra.BashCompOneRequiredFlag]
			if tt.wantRequired {
				if len(required) != 1 || required[0] != "true" {
					t.Errorf("--%s required annotation = %#v, want true", tt.name, required)
				}
			} else if len(required) != 0 {
				t.Errorf("--%s required annotation = %#v, want none", tt.name, required)
			}
		})
	}
}

func TestDeparturesRunERequiresStation(t *testing.T) {
	isolateDeparturesCommandState(t)
	t.Setenv("HOME", t.TempDir())
	t.Setenv("XDG_CACHE_HOME", t.TempDir())

	stdout, _, err := executeDeparturesRunEForTest(t)
	if err == nil {
		t.Fatal("RunE() error = nil, want missing station error")
	}
	want := "station is required. Use --station flag"
	if err.Error() != want {
		t.Errorf("RunE() error = %q, want %q", err, want)
	}
	if stdout != "" {
		t.Errorf("RunE() stdout = %q, want empty", stdout)
	}
}

func TestDeparturesRunERequiresAPIKey(t *testing.T) {
	isolateDeparturesCommandState(t)
	t.Setenv("HOME", t.TempDir())
	t.Setenv("XDG_CACHE_HOME", t.TempDir())
	station = "Central"

	stdout, _, err := executeDeparturesRunEForTest(t)
	if err == nil {
		t.Fatal("RunE() error = nil, want missing API key error")
	}
	want := "API key is not configured. Run 'quai init --api-key YOUR_API_KEY' first"
	if err.Error() != want {
		t.Errorf("RunE() error = %q, want %q", err, want)
	}
	if stdout != "" {
		t.Errorf("RunE() stdout = %q, want empty", stdout)
	}
}

func TestDeparturesRunERejectsUnknownProviderWithoutConfig(t *testing.T) {
	isolateDeparturesCommandState(t)
	t.Setenv("HOME", t.TempDir())
	t.Setenv("XDG_CACHE_HOME", t.TempDir())

	stdout, stderr, err := executeDeparturesRunEForTest(t, "--provider", "nope", "-s", "Central")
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

func TestDeparturesRunERejectsMalformedConfig(t *testing.T) {
	isolateDeparturesCommandState(t)
	home := t.TempDir()
	t.Setenv("HOME", home)
	t.Setenv("XDG_CACHE_HOME", t.TempDir())
	station = "Central"
	writeDeparturesConfigForTest(t, home, "api_key = [")

	stdout, _, err := executeDeparturesRunEForTest(t)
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
	isolateDeparturesCommandState(t)
	home := t.TempDir()
	cacheHome := t.TempDir()
	t.Setenv("HOME", home)
	t.Setenv("XDG_CACHE_HOME", cacheHome)
	station = "Central"
	writeDeparturesConfigForTest(t, home, "api_key = \"test-api-key\"\n")
	writeDeparturesCacheForTest(t, cacheHome, "stations.json", `[{"arrid":`)

	stdout, _, err := executeDeparturesRunEForTest(t)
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
	isolateDeparturesCommandState(t)
	home := t.TempDir()
	cacheHome := t.TempDir()
	t.Setenv("HOME", home)
	t.Setenv("XDG_CACHE_HOME", cacheHome)
	station = "Central"
	writeDeparturesConfigForTest(t, home, "api_key = \"test-api-key\"\n")
	writeDeparturesCacheForTest(t, cacheHome, "stations.json", `[
	{"arrid":"stop-1","arrname":"Central","arrtype":"stop_area","arrtown":"Paris","zdaid":"area-1"}
]`)
	// A non-empty line cache prevents Warmup from fetching referentials.
	writeDeparturesCacheForTest(t, cacheHome, "lines.json", `[
	{"id_line":"line-1","name_line":"Line 1","networkname":"IDF","transportmode":"metro"}
]`)
	requests := fakeStopMonitoringTransportForTest(t)

	stdout, stderr, err := executeDeparturesRunEForTest(t)
	if err != nil {
		t.Fatalf("RunE() error = %v", err)
	}
	want := "Next departures from station Central:\n"
	if stdout != want {
		t.Errorf("RunE() stdout = %q, want %q", stdout, want)
	}
	if stderr != "" {
		t.Errorf("RunE() stderr = %q, want empty", stderr)
	}
	assertSingleStopMonitoringRequestForTest(t, *requests)
}

func TestDeparturesRunERejectsUnknownProvider(t *testing.T) {
	isolateDeparturesCommandState(t)
	home := t.TempDir()
	t.Setenv("HOME", home)
	t.Setenv("XDG_CACHE_HOME", t.TempDir())
	station = "Central"
	writeDeparturesConfigForTest(t, home, "api_key = \"test-api-key\"\n")

	stdout, stderr, err := executeDeparturesRunEForTest(t, "--provider", "nope")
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
	isolateDeparturesCommandState(t)
	t.Setenv("HOME", t.TempDir())
	t.Setenv("XDG_CACHE_HOME", t.TempDir())

	name := newCommandTestProviderName("testcmd-keyless")
	fixedStation := departures.Station{
		ID:   "central",
		Name: "Central",
		Lines: []departures.Line{
			{ID: "line-1", Name: "Test Line", Mode: "metro"},
		},
	}
	fixedDepartures := []departures.Departure{{
		Line:        fixedStation.Lines[0],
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

	stdout, stderr, err := executeDeparturesRunEForTest(t, "--provider", name, "-s", "Central")
	if err != nil {
		t.Fatalf("RunE() error = %v", err)
	}
	if !strings.Contains(stdout, "Next departures from station Central:\n") {
		t.Errorf("RunE() stdout = %q, want board header", stdout)
	}
	if !strings.Contains(stdout, "To: Test Destination") {
		t.Errorf("RunE() stdout = %q, want fixed departure", stdout)
	}
	if stderr != "" {
		t.Errorf("RunE() stderr = %q, want empty", stderr)
	}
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
		args   []string
	}{
		{
			name:   "configured provider",
			config: "provider = \"idfm\"\n",
		},
		{
			name: "explicit provider flag",
			args: []string{"--provider", "idfm"},
		},
		{
			name:   "blank provider flag uses configuration",
			config: "provider = \"idfm\"\n",
			args:   []string{"--provider", ""},
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			requireXDGCacheDir(t)
			isolateDeparturesCommandState(t)
			home := t.TempDir()
			cacheHome := t.TempDir()
			t.Setenv("HOME", home)
			t.Setenv("XDG_CACHE_HOME", cacheHome)
			station = "Central"
			writeDeparturesConfigForTest(t, home, "api_key = \"test-api-key\"\n"+tt.config)
			writeDeparturesReferentialsForTest(t, cacheHome)
			requests := fakeStopMonitoringTransportForTest(t)

			stdout, stderr, err := executeDeparturesRunEForTest(t, tt.args...)
			if err != nil {
				t.Fatalf("RunE() error = %v", err)
			}
			want := "Next departures from station Central:\n"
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

func isolateDeparturesCommandState(t *testing.T) {
	t.Helper()
	oldStation, oldLine, oldDirection, oldProviderName := station, line, direction, providerName
	flagNames := []string{"station", "line", "direction", "provider"}
	changed := make(map[string]bool)
	for _, name := range flagNames {
		flag := departuresCmd.Flags().Lookup(name)
		if flag == nil {
			t.Fatalf("flag --%s is not registered", name)
		}
		changed[name] = flag.Changed
	}
	t.Cleanup(func() {
		for _, name := range flagNames {
			flag := departuresCmd.Flags().Lookup(name)
			if err := flag.Value.Set(flag.DefValue); err != nil {
				t.Errorf("reset --%s: %v", name, err)
				continue
			}
			flag.Changed = changed[name]
		}
		station, line, direction, providerName = oldStation, oldLine, oldDirection, oldProviderName
	})

	for _, name := range flagNames {
		flag := departuresCmd.Flags().Lookup(name)
		if err := flag.Value.Set(flag.DefValue); err != nil {
			t.Fatalf("reset --%s: %v", name, err)
		}
		flag.Changed = false
	}
	station, line, direction, providerName = "", "", "", ""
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
		Use:           departuresCmd.Use,
		RunE:          departuresCmd.RunE,
		SilenceErrors: true,
		SilenceUsage:  true,
	}
	command.Flags().StringVarP(&station, "station", "s", station, "")
	command.Flags().StringVarP(&line, "line", "l", line, "")
	command.Flags().StringVarP(&direction, "direction", "d", direction, "")
	addProviderFlag(command)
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
