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

func TestStationCandidatesForLineDuplicateZoneMerging(t *testing.T) {
	tests := []struct {
		name    string
		zoneIDs []string
		want    string
	}{
		{name: "empty then populated", zoneIDs: []string{"", "zone-10"}, want: "zone-10"},
		{name: "populated then empty", zoneIDs: []string{"zone-10", ""}, want: "zone-10"},
		{name: "consistent zones", zoneIDs: []string{"zone-10", "", "zone-10"}, want: "zone-10"},
		{name: "equivalent zone forms", zoneIDs: []string{"47684", "STIF:StopArea:SP:47684:"}, want: "47684"},
		{name: "reversed equivalent zone forms", zoneIDs: []string{"STIF:StopArea:SP:47684:", "47684"}, want: "STIF:StopArea:SP:47684:"},
		{name: "conflicting zones", zoneIDs: []string{"zone-10", "zone-20"}, want: ""},
		{name: "reversed conflicting zones", zoneIDs: []string{"zone-20", "zone-10"}, want: ""},
		{name: "conflict after empty zone", zoneIDs: []string{"", "zone-10", "zone-20"}, want: ""},
		{name: "reversed conflict after empty zone", zoneIDs: []string{"zone-20", "", "zone-10"}, want: ""},
		{name: "conflict remains empty", zoneIDs: []string{"zone-10", "zone-20", "zone-10"}, want: ""},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			stations := make([]Station, 0, len(tt.zoneIDs))
			for _, zoneID := range tt.zoneIDs {
				stations = append(stations, Station{
					ID:       "10",
					Name:     "Montgeron - Crosne",
					ZoneID:   zoneID,
					LineRefs: []string{"STIF:Line::C01728:"},
				})
			}

			got, err := StationCandidatesForLine(stations, "Montgeron - Crosne", "C01728")
			if err != nil {
				t.Fatalf("StationCandidatesForLine() error = %v", err)
			}
			if len(got) != 1 {
				t.Fatalf("candidate count = %d, want 1: %#v", len(got), got)
			}
			if got[0].ZoneID != tt.want {
				t.Fatalf("candidate ZoneID = %q, want %q: %#v", got[0].ZoneID, tt.want, got[0])
			}
		})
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
