package departures

import (
	"context"
	"errors"
	"strings"
)

// Holds a station and the departures collected for it across its lines.
type Departures struct {
	station    station
	departures []departure
}

// Initializes a Departures value for the station matching name.
func New(name string, ctx context.Context) (Departures, error) {
	// Ensure station data is loaded before looking up the requested station.
	err := InitStations(ctx)
	if err != nil {
		return Departures{}, err
	}

	// Fill all the lines
	err = InitLines(ctx)
	if err != nil {
		return Departures{}, err
	}

	station, isFound := findStation(name)
	if !isFound {
		err := errors.New("No stations exist with the name " + name)
		return Departures{}, err
	}

	departures, err := getAllDepartures(station, ctx)
	if err != nil {
		return Departures{}, err
	}

	return Departures{station: station, departures: departures}, nil
}

// Formats all departures for the station grouped under each of its lines,
// preserving the order of lines defined on the station.
func (d Departures) String() string {
	var b strings.Builder
	b.WriteString("Next departures from station ")
	b.WriteString(d.station.String())
	b.WriteString(":\n")

	// Index departures by line ID in a single pass
	// so we don't rescan d.departures per line.
	byLine := make(map[string][]departure, len(d.station.lines))
	for _, depart := range d.departures {
		byLine[depart.line.id] = append(byLine[depart.line.id], depart)
	}

	for _, line := range d.station.lines {
		b.WriteString("\nLine:")
		b.WriteString(line.name)
		b.WriteString(":\n")

		departs := byLine[line.id]
		if len(departs) == 0 {
			b.WriteString("  No departures\n")
			continue
		}

		// Indent each departure under its line and terminate with a newline.
		for _, depart := range departs {
			b.WriteString("  ")
			b.WriteString(depart.String())
			b.WriteString("\n")
		}
	}

	return b.String()
}
