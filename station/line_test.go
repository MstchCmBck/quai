package station

import (
	"context"
	"errors"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"reflect"
	"strings"
	"testing"
)

func TestLineCachePathAndRoundTrip(t *testing.T) {
	home := t.TempDir()
	t.Setenv("HOME", home)
	cache, err := NewLineCache()
	if err != nil {
		t.Fatalf("NewLineCache() error = %v", err)
	}
	wantPath := filepath.Join(home, ".local", "cache", "quai", "lines.json")
	if cache.Path() != wantPath {
		t.Fatalf("Path() = %q, want %q", cache.Path(), wantPath)
	}

	want := []Line{{
		ID: "C01728", Name: "D", ShortName: "D", Network: "RER",
		GroupOfLines: "RER D", TransportMode: "rail", Status: "active",
	}}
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
		t.Fatalf("stat line cache: %v", err)
	}
	if got := info.Mode().Perm(); got != 0o600 {
		t.Fatalf("line cache permissions = %o, want 600", got)
	}
}

func TestLineFetcherFetchesAndCachesIDFMRecords(t *testing.T) {
	t.Setenv("HOME", t.TempDir())
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		_, _ = w.Write([]byte(`[
			{"id_line":"C01728","name_line":"D","shortname_line":"D","networkname":"RER","shortname_groupoflines":"RER D","transportmode":"rail","status":"active"},
			{"id_line":"not-a-line","name_line":"ignored"}
		]`))
	}))
	defer server.Close()

	cache, err := NewLineCache()
	if err != nil {
		t.Fatalf("NewLineCache() error = %v", err)
	}
	fetcher := LineFetcher{Client: server.Client(), URL: server.URL, Cache: cache}
	if err := fetcher.FetchAndCache(context.Background()); err != nil {
		t.Fatalf("FetchAndCache() error = %v", err)
	}
	got, err := cache.Load()
	if err != nil {
		t.Fatalf("Load() error = %v", err)
	}
	want := []Line{{
		ID: "C01728", Name: "D", ShortName: "D", Network: "RER",
		GroupOfLines: "RER D", TransportMode: "rail", Status: "active",
	}}
	if !reflect.DeepEqual(got, want) {
		t.Fatalf("cached lines = %#v, want %#v", got, want)
	}
}

func TestParseDirection(t *testing.T) {
	tests := []struct {
		input           string
		wantLine        string
		wantDestination string
	}{
		{input: "RER D - Goussainville", wantLine: "RER D", wantDestination: "Goussainville"},
		{input: "RER D – Goussainville", wantLine: "RER D", wantDestination: "Goussainville"},
		{input: "RER D - First - Second", wantLine: "RER D", wantDestination: "First - Second"},
		{input: "La Défense", wantLine: "La Défense"},
	}
	for _, tt := range tests {
		t.Run(tt.input, func(t *testing.T) {
			line, destination := ParseDirection(tt.input)
			if line != tt.wantLine || destination != tt.wantDestination {
				t.Fatalf("ParseDirection(%q) = (%q, %q), want (%q, %q)", tt.input, line, destination, tt.wantLine, tt.wantDestination)
			}
		})
	}
}

func TestResolveLineRef(t *testing.T) {
	lines := []Line{
		{ID: "C01728", Name: "D", ShortName: "D", Network: "RER", GroupOfLines: "RER D"},
		{ID: "C01852", Name: "Remplacement RER D", ShortName: "D", Network: "RER", GroupOfLines: "RER D", Type: "REPLACEMENT_LINE_TYPE"},
	}
	for input, want := range map[string]string{
		"STIF:Line::C01728:":    "STIF:Line::C01728:",
		"IDFM:C01728":           "STIF:Line::C01728:",
		"C01728":                "STIF:Line::C01728:",
		"RER D":                 "STIF:Line::C01728:",
		"rer d":                 "STIF:Line::C01728:",
		"RER D - Goussainville": "STIF:Line::C01728:",
	} {
		got, err := ResolveLineRef(lines, input)
		if err != nil || got != want {
			t.Errorf("ResolveLineRef(%q) = %q, %v; want %q", input, got, err, want)
		}
	}

	if _, err := ResolveLineRef(lines, "Unknown line"); !errors.Is(err, ErrLineNotFound) {
		t.Fatalf("unknown line error = %v, want ErrLineNotFound", err)
	}
}

func TestResolveLineRefRejectsAmbiguousNames(t *testing.T) {
	lines := []Line{
		{ID: "C01002", Name: "D", Network: "RER", GroupOfLines: "RER D"},
		{ID: "C01001", Name: "D", Network: "RER", GroupOfLines: "RER D"},
	}
	_, err := ResolveLineRef(lines, "RER D")
	if err == nil || !strings.Contains(err.Error(), "STIF:Line::C01001:") || !strings.Contains(err.Error(), "STIF:Line::C01002:") {
		t.Fatalf("ResolveLineRef() error = %v, want sorted candidate refs", err)
	}
}

func TestResolveLineRefMatchesNetworkAndShortName(t *testing.T) {
	lines := []Line{{ID: "C01728", ShortName: "D", Network: "RER"}}
	got, err := ResolveLineRef(lines, "RER D")
	if err != nil || got != "STIF:Line::C01728:" {
		t.Fatalf("ResolveLineRef() = %q, %v; want canonical RER D ref", got, err)
	}
}
