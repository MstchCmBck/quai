package cmd

import (
	"bytes"
	"context"
	"errors"
	"strings"
	"testing"
	"time"

	"github.com/MstchCmBck/quai/config"
	"github.com/MstchCmBck/quai/idfm"
	stationref "github.com/MstchCmBck/quai/station"
)

func TestDeparturesCmd_MissingStation(t *testing.T) {
	stubDepartures(t, nil)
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
	stubDepartures(t, nil)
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
	stubDepartures(t, []idfm.Departure{{
		LineName:          "RER A",
		LineRef:           "STIF:Line::C01732:",
		Destination:       "Marne-la-Vallée",
		Direction:         "Est",
		ExpectedDeparture: time.Date(2026, 12, 24, 10, 6, 0, 0, time.UTC),
		DeparturePlatform: "2",
		DepartureStatus:   "On time",
	}})
	output := captureDeparturesOutput(t)

	if err := departuresCmd.RunE(departuresCmd, []string{}); err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	for _, want := range []string{
		"Resolved station",
		"Fetching next departures",
		"RER A",
		"Marne-la-Vallée",
		"Est",
		"2026-12-24T10:06:00Z",
		"platform 2",
		"On time",
	} {
		if !strings.Contains(output.String(), want) {
			t.Errorf("output %q does not contain %q", output.String(), want)
		}
	}
}

func TestDeparturesCmd_WithStationAndDirection(t *testing.T) {
	seedDeparturesConfig(t, "test-api-key")
	setDeparturesFlags(t, "Gare de Lyon", "la défense")
	stubDepartures(t, []idfm.Departure{
		{LineName: "RER A", Destination: "Marne-la-Vallée", Direction: "Est"},
		{LineName: "RER A", Destination: "La Défense", Direction: "Nord"},
	})
	output := captureDeparturesOutput(t)

	if err := departuresCmd.RunE(departuresCmd, []string{}); err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if strings.Contains(output.String(), "Marne-la-Vallée") {
		t.Errorf("output contains a departure from another direction: %q", output.String())
	}
	if !strings.Contains(output.String(), "La Défense") {
		t.Errorf("output does not contain requested direction: %q", output.String())
	}
}

func TestDeparturesCmd_NoDepartures(t *testing.T) {
	seedDeparturesConfig(t, "test-api-key")
	const monitoringRef = "STIF:StopArea:SP:42587:"
	setDeparturesFlags(t, monitoringRef, "")
	stubDepartures(t, nil)
	output := captureDeparturesOutput(t)

	if err := departuresCmd.RunE(departuresCmd, []string{}); err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if !strings.Contains(output.String(), "No departures found.") {
		t.Errorf("output = %q, want no-departures message", output.String())
	}
	if !strings.Contains(output.String(), "Resolved station") || !strings.Contains(output.String(), monitoringRef) {
		t.Errorf("output does not preserve resolution information: %q", output.String())
	}
}

func TestDeparturesCmd_NoMatchingDirection(t *testing.T) {
	seedDeparturesConfig(t, "test-api-key")
	setDeparturesFlags(t, "STIF:StopArea:SP:42587:", "Nowhere")
	stubDepartures(t, []idfm.Departure{{LineName: "RER A", Direction: "Est"}})
	output := captureDeparturesOutput(t)

	if err := departuresCmd.RunE(departuresCmd, []string{}); err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if !strings.Contains(output.String(), "No departures found.") {
		t.Errorf("output = %q, want no-departures message", output.String())
	}
}

func TestDeparturesCmd_ExplicitLineDirectionIsLiteralDestination(t *testing.T) {
	seedDeparturesConfig(t, "test-api-key")
	const monitoringRef = "STIF:StopArea:SP:42587:"
	const lineRef = "STIF:Line::C01728:"
	setDeparturesFlagsWithLine(t, monitoringRef, "RER D - Nord", lineRef)
	stubDepartures(t, []idfm.Departure{
		{LineName: "plain", Destination: "Nord"},
		{LineName: "combined", Destination: "RER D - Nord"},
	})
	output := captureDeparturesOutput(t)

	if err := departuresCmd.RunE(departuresCmd, nil); err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if strings.Contains(output.String(), "plain") {
		t.Errorf("output contains a departure for the parsed rather than literal destination: %q", output.String())
	}
	if !strings.Contains(output.String(), "combined") {
		t.Errorf("output does not contain the literal destination match: %q", output.String())
	}
}

func TestDeparturesCmd_LegacyDirectionFiltersParsedDestination(t *testing.T) {
	seedDeparturesConfig(t, "test-api-key")
	const monitoringRef = "STIF:StopArea:SP:42587:"
	const lineRef = "STIF:Line::C01728:"
	setDeparturesFlags(t, monitoringRef, lineRef+" - Nord")
	stubDepartures(t, []idfm.Departure{
		{LineName: "parsed", Destination: "Nord"},
		{LineName: "other", Destination: "Other"},
	})
	output := captureDeparturesOutput(t)

	if err := departuresCmd.RunE(departuresCmd, nil); err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if !strings.Contains(output.String(), "parsed") {
		t.Errorf("output does not contain the parsed destination match: %q", output.String())
	}
	if strings.Contains(output.String(), "other") {
		t.Errorf("output contains a departure for another destination: %q", output.String())
	}
}

func TestDeparturesCmd_NoDirectionDoesNotFilter(t *testing.T) {
	seedDeparturesConfig(t, "test-api-key")
	setDeparturesFlags(t, "STIF:StopArea:SP:42587:", "")
	stubDepartures(t, []idfm.Departure{
		{LineName: "east", Direction: "Est"},
		{LineName: "north", Direction: "Nord"},
	})
	output := captureDeparturesOutput(t)

	if err := departuresCmd.RunE(departuresCmd, nil); err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	for _, want := range []string{"east", "north"} {
		if !strings.Contains(output.String(), want) {
			t.Errorf("output does not contain unfiltered departure %q: %q", want, output.String())
		}
	}
}

func TestDeparturesCmd_APIError(t *testing.T) {
	seedDeparturesConfig(t, "test-api-key")
	setDeparturesFlags(t, "STIF:StopArea:SP:42587:", "")
	previous := fetchDepartures
	fetchDepartures = func(context.Context, string, string, string) ([]idfm.Departure, error) {
		return nil, errors.New("upstream unavailable")
	}
	t.Cleanup(func() { fetchDepartures = previous })

	err := departuresCmd.RunE(departuresCmd, []string{})
	if err == nil || !strings.Contains(err.Error(), "failed to fetch departures") ||
		!strings.Contains(err.Error(), "upstream unavailable") {
		t.Fatalf("error = %v, want wrapped upstream error", err)
	}
}

func TestNextDepartureTimeFallback(t *testing.T) {
	expected := time.Date(2026, 12, 24, 10, 6, 0, 0, time.UTC)
	departure := idfm.Departure{AimedDeparture: expected}
	if got := nextDepartureTime(departure); !got.Equal(expected) {
		t.Fatalf("nextDepartureTime() = %s, want %s", got, expected)
	}
	departure.ExpectedArrival = expected.Add(time.Minute)
	if got := nextDepartureTime(departure); !got.Equal(departure.ExpectedArrival) {
		t.Fatalf("nextDepartureTime() = %s, want expected arrival %s", got, departure.ExpectedArrival)
	}
	departure.ExpectedDeparture = expected.Add(2 * time.Minute)
	if got := nextDepartureTime(departure); !got.Equal(departure.ExpectedDeparture) {
		t.Fatalf("nextDepartureTime() = %s, want expected departure %s", got, departure.ExpectedDeparture)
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

func TestResolveDepartureStationAcceptsStopArea(t *testing.T) {
	t.Setenv("HOME", t.TempDir())
	const id = "STIF:StopArea:SP:42587:"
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

func stubDepartures(t *testing.T, departures []idfm.Departure) {
	t.Helper()
	previous := fetchDepartures
	fetchDepartures = func(_ context.Context, apiKey, _, _ string) ([]idfm.Departure, error) {
		if apiKey != "test-api-key" {
			t.Errorf("API key = %q, want test-api-key", apiKey)
		}
		return departures, nil
	}
	t.Cleanup(func() { fetchDepartures = previous })
}

func captureDeparturesOutput(t *testing.T) *bytes.Buffer {
	t.Helper()
	var output bytes.Buffer
	departuresCmd.SetOut(&output)
	t.Cleanup(func() { departuresCmd.SetOut(nil) })
	return &output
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
