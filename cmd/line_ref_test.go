package cmd

import (
	"strings"
	"testing"

	stationref "github.com/MstchCmBck/quai/station"
)

func TestResolveDepartureUsesHumanLineNameAndDestination(t *testing.T) {
	t.Setenv("HOME", t.TempDir())
	stationCache, err := stationref.NewCache()
	if err != nil {
		t.Fatalf("create station cache: %v", err)
	}
	if err := stationCache.Save([]stationref.Station{
		{ID: "473921", Name: "Châtelet - Les Halles", LineRefs: []string{"STIF:Line::C01728:"}},
		{ID: "473990", Name: "Châtelet - Les Halles", LineRefs: []string{"STIF:Line::C01729:"}},
	}); err != nil {
		t.Fatalf("save station cache: %v", err)
	}
	lineCache, err := stationref.NewLineCache()
	if err != nil {
		t.Fatalf("create line cache: %v", err)
	}
	if err := lineCache.Save([]stationref.Line{
		{ID: "C01728", Name: "D", ShortName: "D", Network: "RER", GroupOfLines: "RER D"},
		{ID: "C01852", Name: "Remplacement RER D", ShortName: "D", Network: "RER", GroupOfLines: "RER D", Type: "REPLACEMENT_LINE_TYPE"},
	}); err != nil {
		t.Fatalf("save line cache: %v", err)
	}

	resolution, err := resolveDeparture("Chatelet les Halles", "RER D - Goussainville")
	if err != nil {
		t.Fatalf("resolveDeparture() error = %v", err)
	}
	if resolution.stationID != "STIF:StopPoint:Q:473921:" {
		t.Fatalf("station ID = %q, want %q", resolution.stationID, "STIF:StopPoint:Q:473921:")
	}
	if resolution.lineRef != "STIF:Line::C01728:" {
		t.Fatalf("LineRef = %q, want %q", resolution.lineRef, "STIF:Line::C01728:")
	}
	if resolution.destination != "Goussainville" {
		t.Fatalf("destination = %q, want Goussainville", resolution.destination)
	}
}

func TestResolveDepartureUsesStationToDisambiguateShortLineName(t *testing.T) {
	t.Setenv("HOME", t.TempDir())
	stationCache, err := stationref.NewCache()
	if err != nil {
		t.Fatalf("create station cache: %v", err)
	}
	if err := stationCache.Save([]stationref.Station{{
		ID: "471656", Name: "Montgeron - Crosne",
		LineRefs: []string{"STIF:Line::C01728:", "STIF:Line::C01731:"},
	}}); err != nil {
		t.Fatalf("save station cache: %v", err)
	}
	lineCache, err := stationref.NewLineCache()
	if err != nil {
		t.Fatalf("create line cache: %v", err)
	}
	if err := lineCache.Save([]stationref.Line{
		{ID: "C01728", Name: "D", ShortName: "D", Network: "RER", GroupOfLines: "RER D"},
		{ID: "C01833", Name: "D", ShortName: "D", Network: "Paris-Saclay Mobilités", GroupOfLines: "ABCDE"},
	}); err != nil {
		t.Fatalf("save line cache: %v", err)
	}

	resolution, err := resolveDeparture("Montgeron - Crosne", "D")
	if err != nil {
		t.Fatalf("resolveDeparture() error = %v", err)
	}
	if resolution.stationID != "STIF:StopPoint:Q:471656:" {
		t.Fatalf("station ID = %q, want %q", resolution.stationID, "STIF:StopPoint:Q:471656:")
	}
	if resolution.lineRef != "STIF:Line::C01728:" {
		t.Fatalf("LineRef = %q, want %q", resolution.lineRef, "STIF:Line::C01728:")
	}

	primResolution, err := resolveDeparture("STIF:StopPoint:Q:471656:", "D")
	if err != nil {
		t.Fatalf("resolveDeparture() with PRIM ID error = %v", err)
	}
	if primResolution.stationID != "STIF:StopPoint:Q:471656:" || primResolution.lineRef != "STIF:Line::C01728:" {
		t.Fatalf("PRIM resolution = %#v, want station 471656 on C01728", primResolution)
	}
}

func TestResolveDepartureUsesStopAreaToDisambiguateShortLineName(t *testing.T) {
	t.Setenv("HOME", t.TempDir())
	stationCache, err := stationref.NewCache()
	if err != nil {
		t.Fatalf("create station cache: %v", err)
	}
	if err := stationCache.Save([]stationref.Station{
		{ID: "1", Name: "North stop", ZoneID: "42587", LineRefs: []string{"STIF:Line::C01728:"}},
		{ID: "2", Name: "South stop", ZoneID: "99999", LineRefs: []string{"STIF:Line::C01729:"}},
	}); err != nil {
		t.Fatalf("save station cache: %v", err)
	}
	lineCache, err := stationref.NewLineCache()
	if err != nil {
		t.Fatalf("create line cache: %v", err)
	}
	if err := lineCache.Save([]stationref.Line{
		{ID: "C01728", ShortName: "D", Network: "RER"},
		{ID: "C01729", ShortName: "D", Network: "Other"},
	}); err != nil {
		t.Fatalf("save line cache: %v", err)
	}

	resolution, err := resolveDeparture("STIF:StopArea:SP:42587:", "D")
	if err != nil {
		t.Fatalf("resolveDeparture() error = %v", err)
	}
	if resolution.stationID != "STIF:StopArea:SP:42587:" || resolution.lineRef != "STIF:Line::C01728:" {
		t.Fatalf("resolution = %#v, want StopArea on C01728", resolution)
	}
}

func TestResolveDepartureStationKeepsOrdinaryDirection(t *testing.T) {
	t.Setenv("HOME", t.TempDir())
	cache, err := stationref.NewCache()
	if err != nil {
		t.Fatalf("create cache: %v", err)
	}
	if err := cache.Save([]stationref.Station{{ID: "12345", Name: "Gare de Lyon"}}); err != nil {
		t.Fatalf("save cache: %v", err)
	}

	got, err := resolveDepartureStation("Gare de Lyon", "La Défense")
	if err != nil {
		t.Fatalf("resolveDepartureStation() error = %v", err)
	}
	if got != "STIF:StopPoint:Q:12345:" {
		t.Fatalf("resolveDepartureStation() = %q, want %q", got, "STIF:StopPoint:Q:12345:")
	}
}

func TestResolveDepartureRequiresLineCacheForLineName(t *testing.T) {
	t.Setenv("HOME", t.TempDir())
	_, err := resolveDeparture("STIF:StopPoint:Q:12345:", "RER D")
	if err == nil || !strings.Contains(err.Error(), "line referential is not cached") {
		t.Fatalf("resolveDeparture() error = %v, want missing line-cache error", err)
	}
}
