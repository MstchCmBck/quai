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

// String formats all departures for the station grouped under each of its lines,
// preserving the order of lines defined on the station.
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

	for _, line := range b.Station.Lines {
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
