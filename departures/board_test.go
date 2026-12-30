package departures

import (
	"context"
	"testing"
	"time"
)

func TestBoardString(t *testing.T) {
	lineA := Line{ID: "A", Name: "A", VehicleType: UnknownVehicleType}
	lineC := Line{ID: "C", Name: "C", VehicleType: UnknownVehicleType}
	lineOne := Line{ID: "line-1", Name: "IDF Line 1", VehicleType: Metro}
	unknownLine := Line{Name: "Unknown", VehicleType: UnknownVehicleType}

	tests := []struct {
		name       string
		departures []Departure
		want       string
	}{
		{
			name: "groups destinations and keeps first-seen line order",
			departures: []Departure{
				boardTestDeparture(lineC, "Lyon", 25),
				boardTestDeparture(lineA, "Melun", 15),
				boardTestDeparture(lineA, "Paris", 20),
			},
			want: "Next departures from station Central:\n" +
				"\nLine C:\n" +
				"  🏫 Lyon ➡️\n" +
				"    09:27:00 ✅ - 🚉 4\n" +
				"\nLine A:\n" +
				"  🏫 Melun ➡️\n" +
				"    09:17:00 ✅ - 🚉 4\n" +
				"  🏫 Paris ➡️\n" +
				"    09:22:00 ✅ - 🚉 4\n",
		},
		{
			name: "groups an empty line ID once in first-seen order",
			departures: []Departure{
				boardTestDeparture(lineC, "Lyon", 25),
				boardTestDeparture(unknownLine, "First", 15),
				boardTestDeparture(unknownLine, "Second", 20),
			},
			want: "Next departures from station Central:\n" +
				"\nLine C:\n" +
				"  🏫 Lyon ➡️\n" +
				"    09:27:00 ✅ - 🚉 4\n" +
				"\nLine Unknown:\n" +
				"  🏫 First ➡️\n" +
				"    09:17:00 ✅ - 🚉 4\n" +
				"  🏫 Second ➡️\n" +
				"    09:22:00 ✅ - 🚉 4\n",
		},
		{
			name: "prints only lines present in departures",
			departures: []Departure{
				boardTestDeparture(lineOne, "Melun", 15),
			},
			want: "Next departures from station Central:\n" +
				"\nLine IDF Line 1:\n" +
				"  🏫 Melun ➡️\n" +
				"    09:17:00 ✅ - 🚉 4 - 🚇\n",
		},
		{
			name: "sorts each destination by expected arrival time",
			departures: []Departure{
				boardTestDeparture(lineA, "Melun", 20),
				boardTestDeparture(lineA, "Paris", 25),
				boardTestDeparture(lineA, "Melun", 5),
				boardTestDeparture(lineA, "Melun", 15),
			},
			want: "Next departures from station Central:\n" +
				"\nLine A:\n" +
				"  🏫 Melun ➡️\n" +
				"    09:07:00 ✅ - 🚉 4\n" +
				"    09:17:00 ✅ - 🚉 4\n" +
				"    09:22:00 ✅ - 🚉 4\n" +
				"  🏫 Paris ➡️\n" +
				"    09:27:00 ✅ - 🚉 4\n",
		},
		{
			name: "prints empty board message",
			want: "Next departures from station Central:\n" +
				"\nNo departures\n",
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			board := Board{
				Station:    Station{Name: "Central"},
				Departures: tt.departures,
			}

			got := board.String()
			if got != tt.want {
				t.Errorf("Board.String() =\n%q\nwant:\n%q", got, tt.want)
			}
		})
	}
}

type boardTestProvider struct {
	station    Station
	departures []Departure
}

func (*boardTestProvider) Name() string { return "fake" }

func (p *boardTestProvider) FindStation(context.Context, string) (Station, error) {
	return p.station, nil
}

func (p *boardTestProvider) Departures(context.Context, Station) ([]Departure, error) {
	return p.departures, nil
}

func TestFetchCharacterizationGoldenBoard(t *testing.T) {
	lineOne := Line{ID: "line-1", Name: "IDF Line 1", VehicleType: Metro}
	provider := &boardTestProvider{
		station: Station{Name: "Central"},
		departures: []Departure{
			boardTestDeparture(lineOne, "Melun", 15),
		},
	}

	got, err := Fetch(context.Background(), provider, "Central")
	if err != nil {
		t.Fatalf("Fetch() error = %v", err)
	}
	want := "Next departures from station Central:\n" +
		"\nLine IDF Line 1:\n" +
		"  🏫 Melun ➡️\n" +
		"    09:17:00 ✅ - 🚉 4 - 🚇\n"
	if got.String() != want {
		t.Errorf("Fetch().String() =\n%q\nwant:\n%q", got.String(), want)
	}
}

func boardTestDeparture(line Line, destination string, minute int) Departure {
	return Departure{
		Line:                  line,
		Destination:           destination,
		Platform:              "4",
		Status:                OnTime,
		AimedArrivalTime:      time.Date(2026, time.March, 4, 9, minute, 0, 0, time.Local),
		AimedDepartureTime:    time.Date(2026, time.March, 4, 9, minute+1, 0, 0, time.Local),
		ExpectedArrivalTime:   time.Date(2026, time.March, 4, 9, minute+2, 0, 0, time.Local),
		ExpectedDepartureTime: time.Date(2026, time.March, 4, 9, minute+3, 0, 0, time.Local),
	}
}
