package departures

import "testing"

func TestLineString(t *testing.T) {
	// These expectations characterize the current buggy fmt.Sprint call, which
	// prints its format string literally instead of formatting the operands.
	// TODO: Line.String should return "<type> line <name>".
	tests := []struct {
		name  string
		value Line
		want  string
	}{
		{
			name:  "populated",
			value: Line{ID: "line-1", Name: "Line 1", VehicleType: Metro},
			want:  "%s line %s0 line Line 1",
		},
		{
			name:  "zero value",
			value: Line{},
			want:  "%s line %s0 line ",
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
