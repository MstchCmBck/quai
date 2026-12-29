package cmd

import (
	"bytes"
	"context"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"testing"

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
	writeDeparturesCacheForTest(t, cacheHome, "stations.json", `[{"id":`)

	stdout, _, err := executeDeparturesRunEForTest(t)
	if err == nil {
		t.Fatal("RunE() error = nil, want referential initialization error")
	}
	wantErr := `unexpected EOF within "/0/id"`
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
	{"id":"area-1","name":"Central","type":"stop_area","town":"Paris","stops":["stop-1"],"lines":[]}
]`)
	// A non-empty line cache prevents InitLines from fetching. The station has
	// no lines, so getAllDepartures also avoids the real-time HTTP request.
	// TODO(coverage): This test cannot detect lost departures/requests;
	// Departures.String and getRequest remain uncovered.
	writeDeparturesCacheForTest(t, cacheHome, "lines.json", `[
	{"id_line":"line-1","name_line":"Line 1","networkname":"IDF","transportmode":"metro"}
]`)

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
}

func isolateDeparturesCommandState(t *testing.T) {
	// NOTE: departures.New can mutate the departures package's station and line
	// databases. This helper cannot restore those unexported globals, so tests
	// that depend on their initial state can be order-dependent.
	t.Helper()
	oldStation, oldLine, oldDirection := station, line, direction
	changed := make(map[string]bool)
	for _, name := range []string{"station", "line", "direction"} {
		flag := departuresCmd.Flags().Lookup(name)
		if flag == nil {
			t.Fatalf("flag --%s is not registered", name)
		}
		changed[name] = flag.Changed
	}
	t.Cleanup(func() {
		for _, name := range []string{"station", "line", "direction"} {
			flag := departuresCmd.Flags().Lookup(name)
			if err := flag.Value.Set(flag.DefValue); err != nil {
				t.Errorf("reset --%s: %v", name, err)
				continue
			}
			flag.Changed = changed[name]
		}
		station, line, direction = oldStation, oldLine, oldDirection
	})

	for _, name := range []string{"station", "line", "direction"} {
		flag := departuresCmd.Flags().Lookup(name)
		if err := flag.Value.Set(flag.DefValue); err != nil {
			t.Fatalf("reset --%s: %v", name, err)
		}
		flag.Changed = false
	}
	station, line, direction = "", "", ""
}

func requireXDGCacheDir(t *testing.T) {
	t.Helper()
	if runtime.GOOS != "linux" {
		t.Skip("os.UserCacheDir ignores XDG_CACHE_HOME on " + runtime.GOOS)
	}
}

func executeDeparturesRunEForTest(t *testing.T) (string, string, error) {
	t.Helper()
	var stdout, stderr bytes.Buffer
	command := &cobra.Command{
		Use:           departuresCmd.Use,
		RunE:          departuresCmd.RunE,
		SilenceErrors: true,
		SilenceUsage:  true,
	}
	command.SetArgs([]string{})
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
