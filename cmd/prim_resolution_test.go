package cmd

import (
	"context"
	"slices"
	"strings"
	"testing"

	"github.com/MstchCmBck/quai/idfm"
	stationref "github.com/MstchCmBck/quai/station"
)

type recordingPRIMResolver struct {
	apiKey         string
	calls          int
	monitoringRefs []string
	lineRef        string
	destination    string
	candidateIDs   []string
	result         string
	err            error
}

func (r *recordingPRIMResolver) ResolveStopPoint(_ context.Context, monitoringRefs []string, lineRef, destination string, candidateIDs []string) (string, error) {
	r.calls++
	r.monitoringRefs = append([]string(nil), monitoringRefs...)
	r.lineRef = lineRef
	r.destination = destination
	r.candidateIDs = append([]string(nil), candidateIDs...)
	return r.result, r.err
}

func useRecordingPRIMResolver(t *testing.T, resolver *recordingPRIMResolver) {
	t.Helper()
	original := newPRIMResolver
	newPRIMResolver = func(apiKey string) stopPointResolver {
		resolver.apiKey = apiKey
		return resolver
	}
	t.Cleanup(func() { newPRIMResolver = original })
}

func seedPRIMResolutionCaches(t *testing.T, stations []stationref.Station, lines []stationref.Line) {
	t.Helper()
	t.Setenv("HOME", t.TempDir())
	stationCache, err := stationref.NewCache()
	if err != nil {
		t.Fatalf("create station cache: %v", err)
	}
	if err := stationCache.Save(stations); err != nil {
		t.Fatalf("save station cache: %v", err)
	}
	lineCache, err := stationref.NewLineCache()
	if err != nil {
		t.Fatalf("create line cache: %v", err)
	}
	if err := lineCache.Save(lines); err != nil {
		t.Fatalf("save line cache: %v", err)
	}
}

func montgeronLineStations(lineRef string) []stationref.Station {
	return []stationref.Station{
		{ID: "471656", Name: "Montgeron - Crosne", ZoneID: "47684", LineRefs: []string{lineRef}},
		{ID: "470739", Name: "Montgeron Crosne", ZoneID: "47684", LineRefs: []string{lineRef}},
	}
}

func TestResolveDepartureWithOptionsUsesSharedStopArea(t *testing.T) {
	const lineRef = "STIF:Line::C01728:"
	tests := []struct {
		name        string
		destination string
		zoneIDs     [2]string
	}{
		{name: "with destination", destination: "Goussainville", zoneIDs: [2]string{"47684", "47684"}},
		{name: "without destination", zoneIDs: [2]string{"47684", "STIF:StopArea:SP:47684:"}},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			stations := montgeronLineStations(lineRef)
			stations[0].ZoneID = tt.zoneIDs[0]
			stations[1].ZoneID = tt.zoneIDs[1]
			seedPRIMResolutionCaches(t, stations, []stationref.Line{{ID: "C01728", ShortName: "D", Network: "RER"}})
			resolver := &recordingPRIMResolver{result: "STIF:StopPoint:Q:470739:"}
			useRecordingPRIMResolver(t, resolver)

			resolution, err := resolveDepartureWithOptions(context.Background(), "Montgeron - Crosne", tt.destination, "D", "configured-key")
			if err != nil {
				t.Fatalf("resolveDepartureWithOptions() error = %v", err)
			}
			if resolution.stationID != "STIF:StopArea:SP:47684:" {
				t.Fatalf("station ID = %q", resolution.stationID)
			}
			if resolution.lineRef != lineRef || resolution.destination != tt.destination {
				t.Fatalf("resolution line/destination = %q/%q", resolution.lineRef, resolution.destination)
			}
			if resolver.calls != 0 || resolver.apiKey != "" {
				t.Fatalf("PRIM calls = %d, API key = %q; want no resolver construction or call", resolver.calls, resolver.apiKey)
			}
		})
	}
}

func TestResolveDepartureWithOptionsUsesPRIMWithoutSharedStopArea(t *testing.T) {
	const lineRef = "STIF:Line::C01728:"
	tests := []struct {
		name               string
		zoneIDs            [2]string
		wantMonitoringRefs []string
	}{
		{
			name:               "mismatched zones",
			zoneIDs:            [2]string{"47684", "47685"},
			wantMonitoringRefs: []string{"STIF:StopArea:SP:47684:", "STIF:StopArea:SP:47685:"},
		},
		{
			name:               "missing zone",
			zoneIDs:            [2]string{"47684", ""},
			wantMonitoringRefs: []string{"STIF:StopArea:SP:47684:", "STIF:StopPoint:Q:470739:"},
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			stations := montgeronLineStations(lineRef)
			stations[0].ZoneID = tt.zoneIDs[0]
			stations[1].ZoneID = tt.zoneIDs[1]
			seedPRIMResolutionCaches(t, stations, []stationref.Line{{ID: "C01728", ShortName: "D", Network: "RER"}})
			resolver := &recordingPRIMResolver{result: "STIF:StopPoint:Q:470739:"}
			useRecordingPRIMResolver(t, resolver)

			resolution, err := resolveDepartureWithOptions(context.Background(), "Montgeron - Crosne", "Goussainville", "D", "configured-key")
			if err != nil {
				t.Fatalf("resolveDepartureWithOptions() error = %v", err)
			}
			if resolution.stationID != "STIF:StopPoint:Q:470739:" {
				t.Fatalf("station ID = %q", resolution.stationID)
			}
			if resolver.calls != 1 || resolver.apiKey != "configured-key" {
				t.Fatalf("PRIM calls = %d, API key = %q", resolver.calls, resolver.apiKey)
			}
			if !slices.Equal(resolver.monitoringRefs, tt.wantMonitoringRefs) {
				t.Fatalf("monitoring refs = %#v, want %#v", resolver.monitoringRefs, tt.wantMonitoringRefs)
			}
			if len(resolver.candidateIDs) != 2 || resolver.candidateIDs[0] != "STIF:StopPoint:Q:470739:" || resolver.candidateIDs[1] != "STIF:StopPoint:Q:471656:" {
				t.Fatalf("candidate IDs = %#v", resolver.candidateIDs)
			}
		})
	}
}

func TestResolveDepartureWithOptionsConflictingDuplicateZonesUsePRIM(t *testing.T) {
	const lineRef = "STIF:Line::C01728:"
	tests := []struct {
		name    string
		zoneIDs [2]string
	}{
		{name: "first duplicate zone", zoneIDs: [2]string{"47684", "47685"}},
		{name: "reversed duplicate zones", zoneIDs: [2]string{"47685", "47684"}},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			stations := []stationref.Station{
				{ID: "470739", Name: "Montgeron - Crosne", ZoneID: tt.zoneIDs[0], LineRefs: []string{lineRef}},
				{ID: "470739", Name: "Montgeron Crosne", ZoneID: tt.zoneIDs[1], LineRefs: []string{lineRef}},
				{ID: "471656", Name: "Montgeron - Crosne", ZoneID: "47684", LineRefs: []string{lineRef}},
			}
			seedPRIMResolutionCaches(t, stations, []stationref.Line{{ID: "C01728", ShortName: "D", Network: "RER"}})
			resolver := &recordingPRIMResolver{result: "STIF:StopPoint:Q:471656:"}
			useRecordingPRIMResolver(t, resolver)

			resolution, err := resolveDepartureWithOptions(context.Background(), "Montgeron - Crosne", "Goussainville", "D", "configured-key")
			if err != nil {
				t.Fatalf("resolveDepartureWithOptions() error = %v", err)
			}
			if resolution.stationID != "STIF:StopPoint:Q:471656:" {
				t.Fatalf("station ID = %q, want PRIM-resolved StopPoint", resolution.stationID)
			}
			if resolver.calls != 1 || resolver.apiKey != "configured-key" {
				t.Fatalf("PRIM calls = %d, API key = %q; want safe live disambiguation", resolver.calls, resolver.apiKey)
			}
			wantMonitoringRefs := []string{"STIF:StopArea:SP:47684:", "STIF:StopPoint:Q:470739:"}
			if !slices.Equal(resolver.monitoringRefs, wantMonitoringRefs) {
				t.Fatalf("monitoring refs = %#v, want %#v", resolver.monitoringRefs, wantMonitoringRefs)
			}
		})
	}
}

func TestResolveDepartureWithOptionsSkipsPRIMForUniqueCandidate(t *testing.T) {
	const lineRef = "STIF:Line::C01728:"
	seedPRIMResolutionCaches(t, []stationref.Station{{ID: "470739", Name: "Montgeron - Crosne", ZoneID: "47684", LineRefs: []string{lineRef}}}, []stationref.Line{{ID: "C01728", ShortName: "D", Network: "RER"}})
	resolver := &recordingPRIMResolver{result: "STIF:StopPoint:Q:999999:"}
	useRecordingPRIMResolver(t, resolver)

	resolution, err := resolveDepartureWithOptions(context.Background(), "Montgeron - Crosne", "Goussainville", "D", "key")
	if err != nil {
		t.Fatalf("resolveDepartureWithOptions() error = %v", err)
	}
	if resolution.stationID != "STIF:StopPoint:Q:470739:" || resolver.calls != 0 {
		t.Fatalf("resolution = %#v, PRIM calls = %d", resolution, resolver.calls)
	}
}

func TestResolveDepartureWithOptionsRequiresDestinationForAmbiguousCandidates(t *testing.T) {
	const lineRef = "STIF:Line::C01728:"
	stations := montgeronLineStations(lineRef)
	stations[1].ZoneID = "47685"
	seedPRIMResolutionCaches(t, stations, []stationref.Line{{ID: "C01728", ShortName: "D", Network: "RER"}})
	resolver := &recordingPRIMResolver{result: "STIF:StopPoint:Q:470739:"}
	useRecordingPRIMResolver(t, resolver)

	_, err := resolveDepartureWithOptions(context.Background(), "Montgeron - Crosne", "", "D", "key")
	if err == nil || !strings.Contains(err.Error(), "ambiguous") || !strings.Contains(err.Error(), "STIF:StopPoint:Q:470739:") || !strings.Contains(err.Error(), "STIF:StopPoint:Q:471656:") {
		t.Fatalf("error = %v, want ambiguity with candidates", err)
	}
	if resolver.calls != 0 {
		t.Fatalf("PRIM calls = %d, want 0", resolver.calls)
	}
}

func TestResolveDepartureWithOptionsExplicitLinePrecedesLegacyDirection(t *testing.T) {
	const explicitLine = "STIF:Line::C01731:"
	stations := montgeronLineStations(explicitLine)
	stations[1].ZoneID = "47685"
	stations = append(stations, stationref.Station{ID: "1", Name: "Montgeron - Crosne", LineRefs: []string{"STIF:Line::C01728:"}})
	seedPRIMResolutionCaches(t, stations, []stationref.Line{
		{ID: "C01728", ShortName: "D", Network: "RER"},
		{ID: "C01731", ShortName: "D", Network: "Other"},
	})
	resolver := &recordingPRIMResolver{result: "STIF:StopPoint:Q:470739:"}
	useRecordingPRIMResolver(t, resolver)

	resolution, err := resolveDepartureWithOptions(context.Background(), "Montgeron - Crosne", "RER D - Goussainville", explicitLine, "key")
	if err != nil {
		t.Fatalf("resolveDepartureWithOptions() error = %v", err)
	}
	if resolver.lineRef != explicitLine || resolver.destination != "RER D - Goussainville" {
		t.Fatalf("PRIM line/destination = %q/%q, want explicit line and literal destination", resolver.lineRef, resolver.destination)
	}
	if resolution.lineRef != explicitLine || resolution.destination != "RER D - Goussainville" {
		t.Fatalf("resolution = %#v", resolution)
	}
}

func TestResolveDepartureLegacyCombinedDirectionUsesPRIM(t *testing.T) {
	const lineRef = "STIF:Line::C01728:"
	stations := montgeronLineStations(lineRef)
	stations[1].ZoneID = "47685"
	seedPRIMResolutionCaches(t, stations, []stationref.Line{{ID: "C01728", ShortName: "D", Network: "RER", GroupOfLines: "RER D"}})
	resolver := &recordingPRIMResolver{result: "STIF:StopPoint:Q:470739:"}
	useRecordingPRIMResolver(t, resolver)

	resolution, err := resolveDeparture("Montgeron - Crosne", "RER D - Goussainville")
	if err != nil {
		t.Fatalf("resolveDeparture() error = %v", err)
	}
	if resolver.calls != 1 || resolver.destination != "Goussainville" || resolver.lineRef != lineRef {
		t.Fatalf("PRIM call = %#v", resolver)
	}
	if resolution.stationID != "STIF:StopPoint:Q:470739:" {
		t.Fatalf("station ID = %q", resolution.stationID)
	}
}

func TestMonitoringRefsUseZonesFallbackAndSorting(t *testing.T) {
	candidates := []stationref.Station{
		{ID: "2", ZoneID: ""},
		{ID: "1", ZoneID: "47684"},
		{ID: "3", ZoneID: "STIF:StopArea:SP:47685:"},
		{ID: "4", ZoneID: "47684"},
	}
	got := monitoringRefsForCandidates(candidates)
	want := []string{"STIF:StopArea:SP:47684:", "STIF:StopArea:SP:47685:", "STIF:StopPoint:Q:2:"}
	if len(got) != len(want) {
		t.Fatalf("monitoring refs = %#v, want %#v", got, want)
	}
	for i := range want {
		if got[i] != want[i] {
			t.Fatalf("monitoring refs = %#v, want %#v", got, want)
		}
	}
}

func TestDeparturesCmdExplicitLineAndDestinationFlags(t *testing.T) {
	seedDeparturesConfig(t, "test-api-key")
	const lineRef = "STIF:Line::C01728:"
	stationCache, err := stationref.NewCache()
	if err != nil {
		t.Fatalf("create station cache: %v", err)
	}
	if err := stationCache.Save(montgeronLineStations(lineRef)); err != nil {
		t.Fatalf("save station cache: %v", err)
	}
	lineCache, err := stationref.NewLineCache()
	if err != nil {
		t.Fatalf("create line cache: %v", err)
	}
	if err := lineCache.Save([]stationref.Line{{ID: "C01728", ShortName: "D", Network: "RER"}}); err != nil {
		t.Fatalf("save line cache: %v", err)
	}
	resolver := &recordingPRIMResolver{result: "STIF:StopPoint:Q:470739:"}
	useRecordingPRIMResolver(t, resolver)
	setDeparturesFlagsWithLine(t, "Montgeron - Crosne", "Goussainville", "D")
	var fetchedMonitoringRef, fetchedLineRef string
	previousFetch := fetchDepartures
	fetchDepartures = func(_ context.Context, apiKey, monitoringRef, lineRef string) ([]idfm.Departure, error) {
		if apiKey != "test-api-key" {
			t.Errorf("API key = %q, want test-api-key", apiKey)
		}
		fetchedMonitoringRef = monitoringRef
		fetchedLineRef = lineRef
		return nil, nil
	}
	t.Cleanup(func() { fetchDepartures = previousFetch })
	output := captureDeparturesOutput(t)

	if err := departuresCmd.RunE(departuresCmd, nil); err != nil {
		t.Fatalf("departures command error = %v", err)
	}
	if fetchedMonitoringRef != "STIF:StopArea:SP:47684:" || fetchedLineRef != lineRef {
		t.Fatalf("fetch arguments = %q/%q, want resolved StopArea/%q", fetchedMonitoringRef, fetchedLineRef, lineRef)
	}
	if !strings.Contains(output.String(), "No departures found.") {
		t.Fatalf("output = %q, want no-departures message", output.String())
	}
	if resolver.calls != 0 || resolver.apiKey != "" {
		t.Fatalf("PRIM calls = %d, API key = %q; want shared StopArea resolution without PRIM", resolver.calls, resolver.apiKey)
	}
	if departuresCmd.Flags().Lookup("line").Shorthand != "l" || departuresCmd.Flags().Lookup("direction").Shorthand != "d" {
		t.Fatal("expected -l/--line and -d/--direction flags")
	}
}
