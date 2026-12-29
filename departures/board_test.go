package departures

import (
	"context"
	"reflect"
	"testing"
	"time"
)

func TestBoardString(t *testing.T) {
	lineA := Line{ID: "A", Name: "A"}
	lineB := Line{ID: "B", Name: "B"}
	lineC := Line{ID: "C", Name: "C"}
	lineOne := Line{ID: "line-1", Name: "IDF Line 1", Mode: "metro"}
	lineTwo := Line{ID: "line-2", Name: "IDF Line 2", Mode: "bus"}

	tests := []struct {
		name         string
		stationLines []Line
		departures   []Departure
		want         string
	}{
		{
			name:         "appends departure-only lines after station lines",
			stationLines: []Line{lineA, lineB},
			departures: []Departure{
				boardTestDeparture(lineC, "Lyon", 25),
				boardTestDeparture(lineA, "Melun", 15),
				boardTestDeparture(lineA, "Paris", 20),
			},
			want: "Next departures from station Central:\n" +
				"\nLine:A:\n" +
				"  To: Melun - On Platform: 4 - Train length: MI09 - Aimed Arrival Time: 09:15:00 - Aimed Departure Time: 09:16:00 - Expected Arrival Time: 09:17:00 - Expected Departure Time: 09:18:00 - Status: On Time\n" +
				"  To: Paris - On Platform: 4 - Train length: MI09 - Aimed Arrival Time: 09:20:00 - Aimed Departure Time: 09:21:00 - Expected Arrival Time: 09:22:00 - Expected Departure Time: 09:23:00 - Status: On Time\n" +
				"\nLine:B:\n" +
				"  No departures\n" +
				"\nLine:C:\n" +
				"  To: Lyon - On Platform: 4 - Train length: MI09 - Aimed Arrival Time: 09:25:00 - Aimed Departure Time: 09:26:00 - Expected Arrival Time: 09:27:00 - Expected Departure Time: 09:28:00 - Status: On Time\n",
		},
		{
			name:         "prints an empty departure-only line ID once and last",
			stationLines: []Line{lineA},
			departures: []Departure{
				boardTestDeparture(lineC, "Lyon", 25),
				boardTestDeparture(Line{Name: "Unknown"}, "First", 15),
				boardTestDeparture(Line{Name: "Unknown"}, "Second", 20),
			},
			want: "Next departures from station Central:\n" +
				"\nLine:A:\n" +
				"  No departures\n" +
				"\nLine:C:\n" +
				"  To: Lyon - On Platform: 4 - Train length: MI09 - Aimed Arrival Time: 09:25:00 - Aimed Departure Time: 09:26:00 - Expected Arrival Time: 09:27:00 - Expected Departure Time: 09:28:00 - Status: On Time\n" +
				"\nLine:Unknown:\n" +
				"  To: First - On Platform: 4 - Train length: MI09 - Aimed Arrival Time: 09:15:00 - Aimed Departure Time: 09:16:00 - Expected Arrival Time: 09:17:00 - Expected Departure Time: 09:18:00 - Status: On Time\n" +
				"  To: Second - On Platform: 4 - Train length: MI09 - Aimed Arrival Time: 09:20:00 - Aimed Departure Time: 09:21:00 - Expected Arrival Time: 09:22:00 - Expected Departure Time: 09:23:00 - Status: On Time\n",
		},
		{
			name:         "keeps station-lines-only output unchanged",
			stationLines: []Line{lineOne, lineTwo},
			departures: []Departure{
				boardTestDeparture(lineOne, "Melun", 15),
			},
			want: "Next departures from station Central:\n" +
				"\nLine:IDF Line 1:\n" +
				"  To: Melun - On Platform: 4 - Train length: MI09 - Aimed Arrival Time: 09:15:00 - Aimed Departure Time: 09:16:00 - Expected Arrival Time: 09:17:00 - Expected Departure Time: 09:18:00 - Status: On Time\n" +
				"\nLine:IDF Line 2:\n" +
				"  No departures\n",
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			board := Board{
				Station:    Station{Name: "Central", Lines: tt.stationLines},
				Departures: tt.departures,
			}
			originalLines := append([]Line(nil), board.Station.Lines...)
			originalLen := len(board.Station.Lines)

			got := board.String()
			if got != tt.want {
				t.Errorf("Board.String() =\n%q\nwant:\n%q", got, tt.want)
			}
			if len(board.Station.Lines) != originalLen {
				t.Errorf("len(Board.Station.Lines) = %d after String(), want %d", len(board.Station.Lines), originalLen)
			}
			if !reflect.DeepEqual(board.Station.Lines, originalLines) {
				t.Errorf("Board.Station.Lines = %#v after String(), want unchanged %#v", board.Station.Lines, originalLines)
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
	lineOne := Line{ID: "line-1", Name: "IDF Line 1", Mode: "metro"}
	lineTwo := Line{ID: "line-2", Name: "IDF Line 2", Mode: "bus"}
	provider := &boardTestProvider{
		station: Station{Name: "Central", Lines: []Line{lineOne, lineTwo}},
		departures: []Departure{
			boardTestDeparture(lineOne, "Melun", 15),
		},
	}

	got, err := Fetch(context.Background(), provider, "Central")
	if err != nil {
		t.Fatalf("Fetch() error = %v", err)
	}
	want := "Next departures from station Central:\n" +
		"\nLine:IDF Line 1:\n" +
		"  To: Melun - On Platform: 4 - Train length: MI09 - Aimed Arrival Time: 09:15:00 - Aimed Departure Time: 09:16:00 - Expected Arrival Time: 09:17:00 - Expected Departure Time: 09:18:00 - Status: On Time\n" +
		"\nLine:IDF Line 2:\n" +
		"  No departures\n"
	if got.String() != want {
		t.Errorf("Fetch().String() =\n%q\nwant:\n%q", got.String(), want)
	}
}

func boardTestDeparture(line Line, destination string, minute int) Departure {
	return Departure{
		Line:                  line,
		Destination:           destination,
		Platform:              "4",
		Status:                "On Time",
		VehicleFeature:        "MI09",
		AimedArrivalTime:      time.Date(2026, time.March, 4, 9, minute, 0, 0, time.Local),
		AimedDepartureTime:    time.Date(2026, time.March, 4, 9, minute+1, 0, 0, time.Local),
		ExpectedArrivalTime:   time.Date(2026, time.March, 4, 9, minute+2, 0, 0, time.Local),
		ExpectedDepartureTime: time.Date(2026, time.March, 4, 9, minute+3, 0, 0, time.Local),
	}
}
