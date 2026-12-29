package departures

import "testing"

func TestLineString(t *testing.T) {
	tests := []struct {
		name  string
		value Line
		want  string
	}{
		{
			name:  "populated",
			value: Line{ID: "line-1", Name: "Line 1", Mode: "metro"},
			want:  "metro line Line 1",
		},
		{
			name:  "zero value",
			value: Line{},
			want:  " line ",
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			if got := tt.value.String(); got != tt.want {
				t.Errorf("line.String() = %q, want %q", got, tt.want)
			}
		})
	}
}
