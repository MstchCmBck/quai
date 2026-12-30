package departures

import (
	"strings"
	"testing"
	"time"
)

func TestFormatTime(t *testing.T) {
	t.Run("zero", func(t *testing.T) {
		if got := formatTime(time.Time{}); got != "--:--:--" {
			t.Errorf("formatTime(time.Time{}) = %q, want %q", got, "--:--:--")
		}
	})

	t.Run("local time", func(t *testing.T) {
		originalLocal := time.Local
		time.Local = time.FixedZone("UTC+2", 2*60*60)
		t.Cleanup(func() { time.Local = originalLocal })

		knownUTC := time.Date(2026, time.March, 1, 12, 34, 56, 0, time.UTC)
		if got := formatTime(knownUTC); got != "14:34:56" {
			t.Errorf("formatTime(%v) = %q, want %q", knownUTC, got, "14:34:56")
		}
	})
}

func TestFormatDuration(t *testing.T) {
	tests := []struct {
		name string
		d    time.Duration
		want string
	}{
		{name: "zero", d: 0, want: "00:00"},
		{name: "sub-minute", d: 45 * time.Second, want: "00:45"},
		{name: "minutes", d: 2*time.Minute + 30*time.Second, want: "02:30"},
		{name: "one hour", d: time.Hour + 5*time.Minute, want: "01:05:00"},
		{name: "over an hour", d: 71 * time.Minute, want: "01:11:00"},
		{name: "negative", d: -90 * time.Second, want: "-01:30"},
		{name: "negative over an hour", d: -time.Hour - 5*time.Minute, want: "-01:05:00"},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			if got := formatDuration(tt.d); got != tt.want {
				t.Errorf("formatDuration(%v) = %q, want %q", tt.d, got, tt.want)
			}
		})
	}
}

func TestDepartureStringMissingTimes(t *testing.T) {
	got := (Departure{}).String()
	if !strings.Contains(got, "--:--:--") {
		t.Errorf("departure.String() = %q, want missing-time placeholder", got)
	}
}

func TestDepartureStringCharacterizationZeroTimes(t *testing.T) {
	got := (Departure{
		Line:        Line{VehicleType: Train},
		Destination: "Melun",
		Platform:    "4",
		Status:      UnknownStatus,
	}).String()
	want := "--:--:-- ❔ - 🚉 4 - 🚆"
	if got != want {
		t.Errorf("departure.String() = %q, want %q", got, want)
	}
}

func TestDepartureStringCompactFormat(t *testing.T) {
	aimedArrival := time.Date(2026, time.March, 1, 9, 0, 0, 0, time.Local)

	tests := []struct {
		name      string
		departure Departure
		want      string
	}{
		{
			name: "on time without platform or known vehicle",
			departure: Departure{
				Line:                Line{VehicleType: UnknownVehicleType},
				Status:              OnTime,
				ExpectedArrivalTime: aimedArrival,
			},
			want: "09:00:00 ✅",
		},
		{
			name: "on time with platform and known vehicle",
			departure: Departure{
				Line:                Line{VehicleType: Metro},
				Status:              OnTime,
				Platform:            "4",
				ExpectedArrivalTime: aimedArrival,
			},
			want: "09:00:00 ✅ - 🚉 4 - 🚇",
		},
		{
			name: "delayed uses formatted duration",
			departure: Departure{
				Line:                Line{VehicleType: UnknownVehicleType},
				Status:              Delayed,
				AimedArrivalTime:    aimedArrival,
				ExpectedArrivalTime: aimedArrival.Add(2*time.Minute + 30*time.Second),
			},
			want: "09:02:30 (02:30 🕙)",
		},
		{
			name: "canceled with platform and known vehicle",
			departure: Departure{
				Line:                Line{VehicleType: Train},
				Status:              Canceled,
				Platform:            "2",
				ExpectedArrivalTime: aimedArrival.Add(5 * time.Minute),
			},
			want: "09:05:00 Canceled ❌ - 🚉 2 - 🚆",
		},
		{
			name: "unknown status without platform or known vehicle",
			departure: Departure{
				Line:                Line{VehicleType: UnknownVehicleType},
				Status:              UnknownStatus,
				ExpectedArrivalTime: aimedArrival.Add(10 * time.Minute),
			},
			want: "09:10:00 ❔",
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			if got := tt.departure.String(); got != tt.want {
				t.Errorf("departure.String() = %q, want %q", got, tt.want)
			}
		})
	}
}
