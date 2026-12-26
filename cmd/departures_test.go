package cmd

import (
	"strings"
	"testing"

	"github.com/MstchCmBck/quai/config"
	stationref "github.com/MstchCmBck/quai/station"
)

func TestDeparturesCmd_MissingStation(t *testing.T) {
	setDeparturesFlags(t, "", "")

	err := departuresCmd.RunE(departuresCmd, []string{})
	if err == nil {
		t.Fatalf("expected error when station is missing, got nil")
	}

	expectedErr := "station is required. Use --station flag"
	if err.Error() != expectedErr {
		t.Fatalf("expected error %q, got %q", expectedErr, err.Error())
	}
}

func TestDeparturesCmd_RequiresAPIKey(t *testing.T) {
	t.Setenv("HOME", t.TempDir())
	setDeparturesFlags(t, "Châtelet", "")

	err := departuresCmd.RunE(departuresCmd, []string{})
	if err == nil {
		t.Fatalf("expected error when API key is missing, got nil")
	}

	expectedErr := "API key is not configured. Run 'quai init --api-key YOUR_API_KEY' first"
	if err.Error() != expectedErr {
		t.Fatalf("expected error %q, got %q", expectedErr, err.Error())
	}
}

func TestDeparturesCmd_WithStation(t *testing.T) {
	seedDeparturesConfig(t, "test-api-key")
	setDeparturesFlags(t, "Châtelet", "")

	if err := departuresCmd.RunE(departuresCmd, []string{}); err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
}

func TestDeparturesCmd_WithStationAndDirection(t *testing.T) {
	seedDeparturesConfig(t, "test-api-key")
	setDeparturesFlags(t, "Gare de Lyon", "La Défense")

	if err := departuresCmd.RunE(departuresCmd, []string{}); err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
}

func TestResolveDepartureStation(t *testing.T) {
	t.Setenv("HOME", t.TempDir())
	cache, err := stationref.NewCache()
	if err != nil {
		t.Fatalf("create cache: %v", err)
	}
	if err := cache.Save([]stationref.Station{{ID: "473921", Name: "Châtelet - Les Halles"}}); err != nil {
		t.Fatalf("save cache: %v", err)
	}

	got, err := resolveDepartureStation("Chatelet les Halles", "")
	if err != nil {
		t.Fatalf("resolveDepartureStation() error = %v", err)
	}
	if got != "STIF:StopPoint:Q:473921:" {
		t.Fatalf("resolveDepartureStation() = %q, want %q", got, "STIF:StopPoint:Q:473921:")
	}
}

func TestResolveDepartureStationAcceptsPRIMID(t *testing.T) {
	t.Setenv("HOME", t.TempDir())
	const id = "STIF:StopPoint:Q:473921:"
	got, err := resolveDepartureStation(id, "")
	if err != nil {
		t.Fatalf("resolveDepartureStation() error = %v", err)
	}
	if got != id {
		t.Fatalf("resolveDepartureStation() = %q, want %q", got, id)
	}
}

func TestResolveDepartureStationUsesLineRef(t *testing.T) {
	t.Setenv("HOME", t.TempDir())
	cache, err := stationref.NewCache()
	if err != nil {
		t.Fatalf("create cache: %v", err)
	}
	if err := cache.Save([]stationref.Station{
		{ID: "473921", Name: "Châtelet - Les Halles", LineRefs: []string{"STIF:Line::C01742:"}},
		{ID: "473990", Name: "Châtelet - Les Halles", LineRefs: []string{"STIF:Line::C01743:"}},
	}); err != nil {
		t.Fatalf("save cache: %v", err)
	}

	got, err := resolveDepartureStation("Chatelet les Halles", "STIF:Line::C01742:")
	if err != nil {
		t.Fatalf("resolveDepartureStation() error = %v", err)
	}
	if got != "STIF:StopPoint:Q:473921:" {
		t.Fatalf("resolveDepartureStation() = %q, want %q", got, "STIF:StopPoint:Q:473921:")
	}
}

func TestResolveDepartureStationRequiresCache(t *testing.T) {
	t.Setenv("HOME", t.TempDir())
	_, err := resolveDepartureStation("Gare de Lyon", "")
	if err == nil || !strings.Contains(err.Error(), "not cached") {
		t.Fatalf("resolveDepartureStation() error = %v, want missing-cache error", err)
	}
}

func setDeparturesFlags(t *testing.T, stationName, directionName string) {
	t.Helper()
	setDeparturesFlagsWithLine(t, stationName, directionName, "")
}

func setDeparturesFlagsWithLine(t *testing.T, stationName, directionName, lineName string) {
	t.Helper()

	station = stationName
	direction = directionName
	line = lineName
	if err := departuresCmd.Flags().Set("station", stationName); err != nil {
		t.Fatalf("failed to set station flag: %v", err)
	}
	if err := departuresCmd.Flags().Set("direction", directionName); err != nil {
		t.Fatalf("failed to set direction flag: %v", err)
	}
	if err := departuresCmd.Flags().Set("line", lineName); err != nil {
		t.Fatalf("failed to set line flag: %v", err)
	}
}

func seedDeparturesConfig(t *testing.T, apiKey string) {
	t.Helper()

	t.Setenv("HOME", t.TempDir())
	store := config.NewFileStore(config.TOMLMarshaler{})
	if err := store.Save(&config.Config{APIKey: apiKey}); err != nil {
		t.Fatalf("failed to seed config: %v", err)
	}
	cache, err := stationref.NewCache()
	if err != nil {
		t.Fatalf("failed to resolve station cache: %v", err)
	}
	if err := cache.Save([]stationref.Station{
		{ID: "1", Name: "Châtelet"},
		{ID: "2", Name: "Gare de Lyon"},
	}); err != nil {
		t.Fatalf("failed to seed station cache: %v", err)
	}
}
