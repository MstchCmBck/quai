package prim

import (
	"context"
	"errors"
	"strings"
)

// Represent
type Departures struct {
	station    station
	departures string
}

// Initialize a new Departures from a unique StopArea identifier
func New(name string, ctx context.Context) (Departures, error) {
	err := InitStations(ctx)
	if err != nil {
		return Departures{}, err
	}

	station, isFound := findStation(name)
	if !isFound {
		err := errors.New("No stations exist with the name " + name)
		return Departures{}, err
	}

	return Departures{station: station}, nil
}

// Display in a string all the
// Each departures is print on its line
func (d Departures) String() string {
	var b strings.Builder
	b.WriteString("Next departures from station ")
	b.WriteString(d.station.String())
	b.WriteString(":\n")

	for _, line := range d.station.lines {
		b.WriteString(line.String())
	}

	return b.String()
}
