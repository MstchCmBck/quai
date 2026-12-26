package cmd

import (
	"context"
	"os"
	"path/filepath"
	"strings"
	"testing"

	stationref "github.com/MstchCmBck/quai/station"
)

func writeInvalidCache(t *testing.T, path string) {
	t.Helper()
	if err := os.MkdirAll(filepath.Dir(path), 0o700); err != nil {
		t.Fatalf("create cache directory: %v", err)
	}
	if err := os.WriteFile(path, []byte("{"), 0o600); err != nil {
		t.Fatalf("write invalid cache: %v", err)
	}
}

func TestResolveDeparturePropagatesCorruptedStationCache(t *testing.T) {
	t.Setenv("HOME", t.TempDir())
	cache, err := stationref.NewCache()
	if err != nil {
		t.Fatalf("create station cache: %v", err)
	}
	writeInvalidCache(t, cache.Path())

	_, err = resolveDepartureWithOptions(context.Background(), "STIF:StopArea:SP:42587:", "Nord", "", "")
	if err == nil || !strings.Contains(err.Error(), "failed to load station referential") {
		t.Fatalf("resolveDepartureWithOptions() error = %v, want station cache error", err)
	}
}

func TestResolveDeparturePropagatesCorruptedLineCacheForDirection(t *testing.T) {
	t.Setenv("HOME", t.TempDir())
	cache, err := stationref.NewLineCache()
	if err != nil {
		t.Fatalf("create line cache: %v", err)
	}
	writeInvalidCache(t, cache.Path())

	_, err = resolveDepartureWithOptions(context.Background(), "STIF:StopArea:SP:42587:", "Nord", "", "")
	if err == nil || !strings.Contains(err.Error(), "failed to load line referential") {
		t.Fatalf("resolveDepartureWithOptions() error = %v, want line cache error", err)
	}
}

func TestResolveDepartureShortLineFailureDoesNotFallBack(t *testing.T) {
	t.Setenv("HOME", t.TempDir())
	lineCache, err := stationref.NewLineCache()
	if err != nil {
		t.Fatalf("create line cache: %v", err)
	}
	if err := lineCache.Save([]stationref.Line{}); err != nil {
		t.Fatalf("save line cache: %v", err)
	}

	_, err = resolveDepartureWithOptions(context.Background(), "STIF:StopArea:SP:42587:", "D", "", "")
	if err == nil || !strings.Contains(err.Error(), "failed to resolve direction") {
		t.Fatalf("resolveDepartureWithOptions() error = %v, want short-line resolution error", err)
	}
}
