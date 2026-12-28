package prim

import (
	"context"
	"errors"
	"strings"
)

// Represent
type Departures struct {
	Name  string
	id    string
	lines []line
}

// Initialize a new Departures from a unique StopArea identifier
func New(name string, ctx context.Context) (Departures, error) {
	stop := Departures{}
	stop.Name = name

	// TODO Stations shouldn't be initialized here
	stations, err := InitStations(ctx)
	if err != nil {
		return Departures{}, err
	}
	station, isFound := stations.find(name)
	if !isFound {
		err := errors.New("No stations exist with the name " + name)
		return Departures{}, err
	}
	stop.id = station.ID

	for _, ref := range station.LineRefs {
		// TODO We shouldn't initialize lines here
		lines, err := InitLines(ctx)
		if err != nil {
			return Departures{}, err
		}
		line, isFound := lines.find(ref)
		if !isFound {
			continue
		}
		stop.lines = append(stop.lines, line)
	}

	if len(stop.lines) == 0 {
		err := errors.New("Stations " + name + " doesn't have any line.")
		return Departures{}, err
	}

	return stop, nil
}

// Display in a string all the
// Each departures is print on its line
func (stop Departures) String() string {
	var b strings.Builder
	b.WriteString("Next departures from station ")
	b.WriteString(stop.Name)
	b.WriteString(":\n")

	for _, line := range stop.lines {
		b.WriteString(line.String())
	}

	return b.String()
}
