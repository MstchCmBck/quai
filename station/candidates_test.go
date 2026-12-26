package station

import "testing"

func TestStationCandidatesForLineReturnsUniqueSortedCandidates(t *testing.T) {
	stations := []Station{
		{ID: "20", Name: "Montgeron - Crosne", ZoneID: "zone-20", LineRefs: []string{"IDFM:C01728"}},
		{ID: "10", Name: "Montgeron Crosne", LineRefs: []string{"STIF:Line::C01728:"}},
		{ID: "10", Name: "Montgeron - Crosne", ZoneID: "zone-10", LineRefs: []string{"STIF:Line::C01728:"}},
		{ID: "30", Name: "Montgeron - Crosne", LineRefs: []string{"STIF:Line::C01731:"}},
		{ID: "40", Name: "Other station", LineRefs: []string{"STIF:Line::C01728:"}},
	}

	got, err := StationCandidatesForLine(stations, "montgeron-crosne", "C01728")
	if err != nil {
		t.Fatalf("StationCandidatesForLine() error = %v", err)
	}
	if len(got) != 2 {
		t.Fatalf("candidate count = %d, want 2: %#v", len(got), got)
	}
	if got[0].StopPointID() != "STIF:StopPoint:Q:10:" || got[1].StopPointID() != "STIF:StopPoint:Q:20:" {
		t.Fatalf("candidate order = %#v", got)
	}
	if got[0].ZoneID != "zone-10" {
		t.Fatalf("duplicate candidate lost zone data: %#v", got[0])
	}
}

func TestStationCandidatesForLineNotServed(t *testing.T) {
	_, err := StationCandidatesForLine([]Station{{ID: "1", Name: "Station", LineRefs: []string{"C01728"}}}, "Station", "C01731")
	if err == nil {
		t.Fatal("expected not-served error")
	}
}

func TestNormalizeNameIgnoresAccentsCaseAndPunctuation(t *testing.T) {
	if got, want := NormalizeName("  MÉLÜN—North  "), NormalizeName("melun north"); got != want {
		t.Fatalf("NormalizeName() = %q, want %q", got, want)
	}
}
