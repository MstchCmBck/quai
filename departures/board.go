package departures

import (
	"context"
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

// String formats all departures for the station grouped by line. Station lines
// are printed first in station order, then lines present only in Departures in
// first-appearance order. Including the latter preserves departures for line
// refs that station resolution dropped because they were absent from the line
// database.
func (b Board) String() string {
	var output strings.Builder
	output.WriteString("Next departures from station ")
	output.WriteString(b.Station.String())
	output.WriteString(":\n")

	if len(b.Departures) == 0 {
		output.WriteString("\nNo departures\n")
		return output.String()
	}

	// Track unique lines in first-seen order and group departures by
	// line ID -> destination -> slice of departures.
	lines := make([]Line, 0)
	seenLines := make(map[string]bool)
	byLine := make(map[string]map[string][]Departure)
	destOrder := make(map[string][]string)

	for _, departure := range b.Departures {
		lineID := departure.Line.ID
		if !seenLines[lineID] {
			seenLines[lineID] = true
			lines = append(lines, departure.Line)
			byLine[lineID] = make(map[string][]Departure)
		}

		dest := departure.Destination
		if _, exists := byLine[lineID][dest]; !exists {
			destOrder[lineID] = append(destOrder[lineID], dest)
		}
		byLine[lineID][dest] = append(byLine[lineID][dest], departure)
	}

	for _, line := range lines {
		output.WriteString("\nLine ")
		output.WriteString(line.Name)
		output.WriteString(":\n")

		for _, dest := range destOrder[line.ID] {
			output.WriteString("  To ")
			output.WriteString(dest)
			output.WriteString(" ➡️:\n")

			for _, departure := range byLine[line.ID][dest] {
				output.WriteString("    ")
				output.WriteString(departure.String())
				output.WriteString("\n")
			}
		}
	}

	return output.String()
}
