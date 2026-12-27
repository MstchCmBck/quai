package prim

import "strings"

// Represent
type StopArea struct {
	Name  string
	id    string
	lines []line
}

// Initialize a new Departures from a unique StopArea identifier
func New(name string) StopArea {
	stop := StopArea{}
	stop.Name = name
	// TODO find the id from the name
	stop.id = ""
	// TODO find the lines from id
	stop.lines = make([]line, 0)

	return stop
}

// Display in a string all the
// Each departures is print on its line
func (stop StopArea) String() string {
	var b strings.Builder
	b.WriteString("Next departures from station ")
	b.WriteString(stop.Name)
	b.WriteString(":\n")

	for _, line := range stop.lines {
		b.WriteString(line.String())
	}

	return b.String()
}
