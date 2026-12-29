package departures

import (
	"strings"
	"testing"
	"time"
)

func TestResolveTime(t *testing.T) {
	t.Run("zero", func(t *testing.T) {
		if got := resolveTime(time.Time{}); got != "--:--:--" {
			t.Errorf("resolveTime(time.Time{}) = %q, want %q", got, "--:--:--")
		}
	})

	t.Run("local time", func(t *testing.T) {
		originalLocal := time.Local
		time.Local = time.FixedZone("UTC+2", 2*60*60)
		t.Cleanup(func() { time.Local = originalLocal })

		knownUTC := time.Date(2026, time.March, 1, 12, 34, 56, 0, time.UTC)
		if got := resolveTime(knownUTC); got != "14:34:56" {
			t.Errorf("resolveTime(%v) = %q, want %q", knownUTC, got, "14:34:56")
		}
	})
}

func TestDepartureStringMissingTimes(t *testing.T) {
	got := (Departure{}).String()
	if !strings.Contains(got, "--:--:--") {
		t.Errorf("departure.String() = %q, want missing-time placeholder", got)
	}
}

func TestDepartureStringCharacterizationZeroTimes(t *testing.T) {
	got := (Departure{
		Destination:    "Melun",
		Platform:       "4",
		VehicleFeature: "MI09",
		Status:         "Unknown",
	}).String()
	want := "To: Melun - On Platform: 4 - Train length: MI09 - Aimed Arrival Time: --:--:-- - Aimed Departure Time: --:--:-- - Expected Arrival Time: --:--:-- - Expected Departure Time: --:--:-- - Status: Unknown"
	if got != want {
		t.Errorf("departure.String() = %q, want %q", got, want)
	}
}
