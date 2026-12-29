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

// New initializes the in-package provider and fetches the station matching name.
func New(name string, ctx context.Context) (Board, error) {
	warm := &adapter{}
	if err := warm.Warmup(ctx); err != nil {
		return Board{}, err
	}
	return Fetch(ctx, warm, name)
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

	// Index departures by line ID in a single pass
	// so we don't rescan b.Departures per line.
	byLine := make(map[string][]Departure, len(b.Station.Lines))
	for _, departure := range b.Departures {
		byLine[departure.Line.ID] = append(byLine[departure.Line.ID], departure)
	}

	lines := make([]Line, 0, len(b.Station.Lines)+len(b.Departures))
	seen := make(map[string]struct{}, len(b.Station.Lines))
	for _, line := range b.Station.Lines {
		seen[line.ID] = struct{}{}
		lines = append(lines, line)
	}
	for _, departure := range b.Departures {
		if _, ok := seen[departure.Line.ID]; ok {
			continue
		}
		seen[departure.Line.ID] = struct{}{}
		lines = append(lines, departure.Line)
	}

	for _, line := range lines {
		output.WriteString("\nLine:")
		output.WriteString(line.Name)
		output.WriteString(":\n")

		departures := byLine[line.ID]
		if len(departures) == 0 {
			output.WriteString("  No departures\n")
			continue
		}

		// Indent each departure under its line and terminate with a newline.
		for _, departure := range departures {
			output.WriteString("  ")
			output.WriteString(departure.String())
			output.WriteString("\n")
		}
	}

	return output.String()
}
