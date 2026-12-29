package departures

import (
	"strings"
	"time"
)

// Line is a route served by a station. ID is opaque and provider-native:
// comparable only within one provider.
type Line struct {
	ID   string
	Name string
	Mode string
}

func (l Line) String() string {
	return l.Mode + " line " + l.Name
}

// Station is a place where departures are monitored. ID is opaque and
// provider-native.
type Station struct {
	ID    string
	Name  string
	Town  string
	Lines []Line
}

func (s Station) String() string {
	return s.Name
}

// Departure is one scheduled/expected vehicle call at a station.
type Departure struct {
	Line                                          Line
	Destination, Platform, Status, VehicleFeature string
	AimedArrivalTime, AimedDepartureTime          time.Time
	ExpectedArrivalTime, ExpectedDepartureTime    time.Time
}

// Formats a single departure's destination, platform, rolling-stock info,
// scheduled/expected times, and status as a single line.
func (d Departure) String() string {
	var b strings.Builder

	b.WriteString("To: ")
	b.WriteString(d.Destination)
	b.WriteString(" - ")

	b.WriteString("On Platform: ")
	b.WriteString(d.Platform)
	b.WriteString(" - ")

	b.WriteString("Train length: ")
	b.WriteString(d.VehicleFeature)
	b.WriteString(" - ")

	b.WriteString("Aimed Arrival Time: ")
	b.WriteString(resolveTime(d.AimedArrivalTime))
	b.WriteString(" - ")

	b.WriteString("Aimed Departure Time: ")
	b.WriteString(resolveTime(d.AimedDepartureTime))
	b.WriteString(" - ")

	b.WriteString("Expected Arrival Time: ")
	b.WriteString(resolveTime(d.ExpectedArrivalTime))
	b.WriteString(" - ")

	b.WriteString("Expected Departure Time: ")
	b.WriteString(resolveTime(d.ExpectedDepartureTime))
	b.WriteString(" - ")

	b.WriteString("Status: ")
	b.WriteString(d.Status)

	return b.String()
}

// Formats a timestamp in local time as HH:MM:SS, or a placeholder when absent.
func resolveTime(t time.Time) string {
	if t.IsZero() {
		return "--:--:--"
	}
	return t.Local().Format(time.TimeOnly)
}
