package prim

import (
	"strings"
	"time"
)

// Represents a single train stop/departure at a station on a given line.
type departure struct {
	line                  line
	destination           string
	platform              string
	status                string
	vehiculeFeature       string
	aimedArrivalTime      time.Time
	aimedDepartureTime    time.Time
	expectedArrivalTime   time.Time
	expectedDepartureTime time.Time
}

// Formats a single departure's destination, platform, rolling-stock info,
// scheduled/expected times, and status as a single line.
func (d departure) String() string {
	var b strings.Builder

	b.WriteString("To: ")
	b.WriteString(d.destination)
	b.WriteString(" - ")

	b.WriteString("On Platform: ")
	b.WriteString(d.platform)
	b.WriteString(" - ")

	b.WriteString("Train length: ")
	b.WriteString(d.vehiculeFeature)
	b.WriteString(" - ")

	b.WriteString("Aimed Arrival Time: ")
	b.WriteString(resolveTime(d.aimedArrivalTime))
	b.WriteString(" - ")

	b.WriteString("Aimed Departure Time: ")
	b.WriteString(resolveTime(d.aimedDepartureTime))
	b.WriteString(" - ")

	b.WriteString("Expected Arrival Time: ")
	b.WriteString(resolveTime(d.expectedArrivalTime))
	b.WriteString(" - ")

	b.WriteString("Expected Departure Time: ")
	b.WriteString(resolveTime(d.expectedDepartureTime))
	b.WriteString(" - ")

	b.WriteString("Status: ")
	b.WriteString(d.status)

	return b.String()
}

// Converts a timestamp to the local timezone and formats it as HH:MM:SS.
func resolveTime(t time.Time) string {
	return t.Local().Format(time.TimeOnly)
}
