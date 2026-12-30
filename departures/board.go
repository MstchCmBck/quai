package departures

import (
	"context"
	"fmt"
	"slices"
	"strings"
)

// Board is a station and the departures collected for it.
type Board struct {
	Station    Station
	Departures []Departure
}

// Fetch resolves a station by name and collects its departures.
func Fetch(ctx context.Context, p Provider, stationName string) (Board, error) {
	station, err := p.FindStation(ctx, stationName)
	if err != nil {
		return Board{}, err
	}

	departures, err := p.Departures(ctx, station)
	if err != nil {
		return Board{}, err
	}

	return Board{Station: station, Departures: departures}, nil
}

type destDepartures struct {
	destination string
	departures  []Departure
}

type lineDepartures struct {
	line         Line
	destinations []*destDepartures
}

// String formats all departures for the station, grouped by line in
// first-appearance order and then by destination. Each destination is printed
// once, followed by its departures sorted by expected arrival time. Lines
// without returned departures are omitted, so departures for line refs that
// station resolution dropped are still shown.
func (b Board) String() string {
	var out strings.Builder
	fmt.Fprintf(&out, "Next departures from station %s:\n", b.Station)

	if len(b.Departures) == 0 {
		out.WriteString("\nNo departures\n")
		return out.String()
	}

	var groups []*lineDepartures
	lineIndex := make(map[string]*lineDepartures)
	destIndex := make(map[string]map[string]*destDepartures)

	for _, dep := range b.Departures {
		lineID := dep.Line.ID
		lg, ok := lineIndex[lineID]
		if !ok {
			lg = &lineDepartures{line: dep.Line}
			lineIndex[lineID] = lg
			destIndex[lineID] = make(map[string]*destDepartures)
			groups = append(groups, lg)
		}

		dg, ok := destIndex[lineID][dep.Destination]
		if !ok {
			dg = &destDepartures{destination: dep.Destination}
			destIndex[lineID][dep.Destination] = dg
			lg.destinations = append(lg.destinations, dg)
		}

		dg.departures = append(dg.departures, dep)
	}

	for _, lg := range groups {
		fmt.Fprintf(&out, "\nLine %s:\n", lg.line.Name)
		for _, dg := range lg.destinations {
			fmt.Fprintf(&out, "  🏫 %s ➡️\n", dg.destination)

			slices.SortFunc(dg.departures, func(a, b Departure) int {
				return a.ExpectedArrivalTime.Compare(b.ExpectedArrivalTime)
			})

			for _, dep := range dg.departures {
				fmt.Fprintf(&out, "    %s\n", dep)
			}
		}
	}

	return out.String()
}
