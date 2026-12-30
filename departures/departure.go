package departures

import (
	"fmt"
	"strings"
	"time"
)

// Departure is one scheduled/expected vehicle call at a station.
type Departure struct {
	Line                                       Line
	Status                                     DepartureStatus
	Destination, Platform                      string
	AimedArrivalTime, AimedDepartureTime       time.Time
	ExpectedArrivalTime, ExpectedDepartureTime time.Time
}

type DepartureStatus int

const (
	UnknownStatus DepartureStatus = iota
	OnTime
	Delayed
	Canceled
)

// String formats the expected arrival time, status, delay, platform and
// vehicle type of one departure as a single compact row.
func (d Departure) String() string {
	var b strings.Builder

	b.WriteString(formatTime(d.ExpectedArrivalTime))
	switch d.Status {
	case OnTime, UnknownStatus:
		b.WriteString(" ✅")
	case Delayed:
		b.WriteString(" (")
		delay := d.ExpectedArrivalTime.Sub(d.AimedArrivalTime)
		b.WriteString(formatDuration(delay))
		b.WriteString(" 🕙)")
	case Canceled:
		b.WriteString(" Canceled ❌")
	}

	if len(d.Platform) > 0 {
		b.WriteString(" - ")
		b.WriteString("🚉 ")
		b.WriteString(d.Platform)
	}

	if name, ok := vehicleTypeName[d.Line.VehicleType]; ok {
		b.WriteString(" - ")
		b.WriteString(name)
	}

	return b.String()
}

// Formats a timestamp in local time as HH:MM:SS, or a placeholder when absent.
func formatTime(t time.Time) string {
	if t.IsZero() {
		return "--:--:--"
	}
	return t.Local().Format(time.TimeOnly)
}

// formatDuration formats d as MM:SS, or as HH:MM:SS once it is at least an
// hour long, prefixed with "-" when negative.
func formatDuration(d time.Duration) string {
	neg := d < 0
	if neg {
		d = -d
	}

	totalSec := int(d.Seconds())
	h := totalSec / 3600
	m := (totalSec % 3600) / 60
	s := totalSec % 60

	prefix := ""
	if neg {
		prefix = "-"
	}

	if h == 0 {
		return fmt.Sprintf("%s%02d:%02d", prefix, m, s)
	}
	return fmt.Sprintf("%s%02d:%02d:%02d", prefix, h, m, s)
}
