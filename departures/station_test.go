package departures

import "testing"

func TestStationString(t *testing.T) {
	tests := []struct {
		name    string
		station Station
		want    string
	}{
		{name: "named", station: Station{Name: "Central"}, want: "Central"},
		{name: "empty", station: Station{}, want: ""},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			if got := tt.station.String(); got != tt.want {
				t.Errorf("station.String() = %q, want %q", got, tt.want)
			}
		})
	}
}
