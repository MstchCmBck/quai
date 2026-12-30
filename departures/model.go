package departures

import (
	"fmt"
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
	ID   string
	Name string
	Town string
}

func (s Station) String() string {
	return s.Name
}

type Status int

const (
	OnTime Status = iota
	Delayed
	Canceled
	Unknown
)

// Departure is one scheduled/expected vehicle call at a station.
type Departure struct {
	Line                                       Line
	Status                                     Status
	Destination, Platform, VehicleFeature      string
	AimedArrivalTime, AimedDepartureTime       time.Time
	ExpectedArrivalTime, ExpectedDepartureTime time.Time
}

// Formats a single departure's destination, platform, rolling-stock info,
// scheduled/expected times, and status as a single line.
func (d Departure) String() string {
	var b strings.Builder

	switch d.Status {
	case OnTime, Unknown:
		b.WriteString(formatTime(d.ExpectedArrivalTime))
		b.WriteString(" ✅")
		b.WriteString(formatTime(d.ExpectedDepartureTime))
		b.WriteString(" ✅")
	case Delayed:
		b.WriteString(formatTime(d.ExpectedArrivalTime))
		delay := d.ExpectedArrivalTime.Sub(d.AimedArrivalTime)
		b.WriteString(formatDuration(delay))
		b.WriteString(" 🕙")
	case Canceled:
		b.WriteString("Canceled ❌")
	}
	b.WriteString("On Platform: ")
	b.WriteString(d.Platform)
	b.WriteString(" - ")

	b.WriteString("Train length: ")
	b.WriteString(d.VehicleFeature)
	b.WriteString(" - ")



	b.WriteString("Status: ")
	b.WriteString(d.Status)

	return b.String()
}

// Formats a timestamp in local time as HH:MM:SS, or a placeholder when absent.
func formatTime(t time.Time) string {
	if t.IsZero() {
		return "--:--:--"
	}
	return t.Local().Format(time.TimeOnly)
}

// Formats a timestamp in local time as HH:MM:SS, or a placeholder when absent.
func formatDuration(d time.Duration) string {
	neg := d < 0
	if neg {
		d = -d
	}
	totalSec := int(d.Seconds())
	h := totalSec / 3600
	m := (totalSec % 3600) / 60
	s := totalSec % 60
	if neg {
		return fmt.Sprintf("-%02d:%02d:%02d", h, m, s)
	}
	return fmt.Sprintf("%02d:%02d:%02d", h, m, s)
}
