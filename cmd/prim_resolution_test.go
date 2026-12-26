package cmd

import (
	"context"
	"strings"
	"testing"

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

func TestResolveDepartureWithOptionsUsesPRIMForAmbiguousCandidates(t *testing.T) {
	const lineRef = "STIF:Line::C01728:"
	seedPRIMResolutionCaches(t, montgeronLineStations(lineRef), []stationref.Line{{ID: "C01728", ShortName: "D", Network: "RER"}})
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
	if resolver.lineRef != lineRef || resolver.destination != "Goussainville" {
		t.Fatalf("PRIM line/destination = %q/%q", resolver.lineRef, resolver.destination)
	}
	if len(resolver.monitoringRefs) != 1 || resolver.monitoringRefs[0] != "STIF:StopArea:SP:47684:" {
		t.Fatalf("monitoring refs = %#v", resolver.monitoringRefs)
	}
	if len(resolver.candidateIDs) != 2 || resolver.candidateIDs[0] != "STIF:StopPoint:Q:470739:" || resolver.candidateIDs[1] != "STIF:StopPoint:Q:471656:" {
		t.Fatalf("candidate IDs = %#v", resolver.candidateIDs)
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
	seedPRIMResolutionCaches(t, montgeronLineStations(lineRef), []stationref.Line{{ID: "C01728", ShortName: "D", Network: "RER"}})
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
	stations := append(montgeronLineStations(explicitLine), stationref.Station{ID: "1", Name: "Montgeron - Crosne", LineRefs: []string{"STIF:Line::C01728:"}})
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
	seedPRIMResolutionCaches(t, montgeronLineStations(lineRef), []stationref.Line{{ID: "C01728", ShortName: "D", Network: "RER", GroupOfLines: "RER D"}})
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

	if err := departuresCmd.RunE(departuresCmd, nil); err != nil {
		t.Fatalf("departures command error = %v", err)
	}
	if resolver.calls != 1 || resolver.destination != "Goussainville" {
		t.Fatalf("PRIM calls = %d, destination = %q", resolver.calls, resolver.destination)
	}
	if departuresCmd.Flags().Lookup("line").Shorthand != "l" || departuresCmd.Flags().Lookup("direction").Shorthand != "d" {
		t.Fatal("expected -l/--line and -d/--direction flags")
	}
}
