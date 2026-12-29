package departures

import (
	"strings"
	"testing"
	"time"
)

func TestParseTime(t *testing.T) {
	tests := []struct {
		name    string
		raw     string
		want    time.Time
		wantErr bool
	}{
		{
			name: "UTC",
			raw:  "2026-03-01T12:34:56Z",
			want: time.Date(2026, time.March, 1, 12, 34, 56, 0, time.UTC),
		},
		{
			name: "offset",
			raw:  "2026-03-01T12:34:56+02:00",
			want: time.Date(2026, time.March, 1, 10, 34, 56, 0, time.UTC),
		},
		{
			name: "fractional seconds",
			raw:  "2026-03-01T12:34:56.123456789Z",
			want: time.Date(2026, time.March, 1, 12, 34, 56, 123456789, time.UTC),
		},
		{
			name: "empty",
			raw:  "",
			want: time.Time{},
		},
		{
			name:    "garbage",
			raw:     "not-a-time",
			wantErr: true,
		},
		{
			name:    "invalid date and time",
			raw:     "2026-13-45T99:99:99Z",
			wantErr: true,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			got, err := parseTime(tt.raw)
			if tt.wantErr {
				if err == nil {
					t.Fatal("parseTime() error = nil, want error")
				}
				if !got.IsZero() {
					t.Errorf("parseTime() time = %v, want zero time", got)
				}
				if !strings.Contains(err.Error(), tt.raw) {
					t.Errorf("parseTime() error = %q, want offending value %q", err, tt.raw)
				}
				return
			}
			if err != nil {
				t.Fatalf("parseTime() error = %v", err)
			}
			if !got.Equal(tt.want) {
				t.Errorf("parseTime() time = %v, want %v", got, tt.want)
			}
		})
	}
}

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
	got := (departure{}).String()
	if !strings.Contains(got, "--:--:--") {
		t.Errorf("departure.String() = %q, want missing-time placeholder", got)
	}
}
