package idfm

import (
	"context"
	"os"
	"path/filepath"
	"reflect"
	"strings"
	"testing"

	"github.com/MstchCmBck/quai/departures"
)

func TestLineJSONResolveName(t *testing.T) {
	tests := []struct {
		name   string
		record lineJSON
		want   string
	}{
		{
			name:   "network and name",
			record: lineJSON{Network: "IDF", Name: "Line 1"},
			want:   "IDF Line 1",
		},
		{
			name:   "rail uses train colors and ignores network",
			record: lineJSON{Network: "IDF", Name: "A", TransportMode: "rail"},
			want:   "🚆RER/Transilien 🔴A",
		},
		{
			name:   "train uses default network and name",
			record: lineJSON{Network: "IDF", Name: "A", TransportMode: "train"},
			want:   "IDF A",
		},
		{
			name:   "bus ignores network",
			record: lineJSON{Network: "IDF", Name: "38", TransportMode: "bus"},
			want:   "🚍Bus 38",
		},
		{
			name:   "metro uses line color and ignores network",
			record: lineJSON{Network: "IDF", Name: "1", TransportMode: "metro"},
			want:   "🚇Metro 🟡1",
		},
		{
			name:   "tram uses line color and ignores network",
			record: lineJSON{Network: "IDF", Name: "T3a", TransportMode: "tram"},
			want:   "🚊Tram 🟠T3a",
		},
		// Characterization tests of current implementation behavior, not desired
		// behavior: the default branch concatenates Network and Name
		// unconditionally, so missing referential fields yield a stray space.
		// Prettified modes ignore Network; "rail" uses pretifyTrain while
		// "train" takes this default branch. Revise these cases together with
		// the implementation when that behavior is fixed.
		{
			name:   "characterization: missing network",
			record: lineJSON{Name: "Line 1"},
			want:   " Line 1",
		},
		{
			name:   "characterization: missing name",
			record: lineJSON{Network: "IDF"},
			want:   "IDF ",
		},
		{
			name:   "characterization: empty record",
			record: lineJSON{},
			want:   " ",
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			if got := tt.record.resolveName(); got != tt.want {
				t.Errorf("resolveName() = %q, want %q", got, tt.want)
			}
		})
	}
}

func TestUnwrapLineRef(t *testing.T) {
	tests := []struct {
		name string
		ref  string
		want string
	}{
		{name: "wrapped", ref: "STIF:Line::line-1:", want: "line-1"},
		{name: "bare", ref: "line-1", want: "line-1"},
		{name: "prefix only", ref: "STIF:Line::line-1", want: "line-1"},
		{name: "suffix only", ref: "line-1:", want: "line-1"},
		{name: "empty", ref: "", want: ""},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			if got := unwrapLineRef(tt.ref); got != tt.want {
				t.Errorf("unwrapLineRef(%q) = %q, want %q", tt.ref, got, tt.want)
			}
		})
	}
}

func TestFindLine(t *testing.T) {
	database := []lineJSON{
		{ID: "line-1", Network: "IDF", Name: "Line 1", TransportMode: "metro"},
		{ID: "line-1", Network: "Other", Name: "Duplicate", TransportMode: "bus"},
		{ID: "line-2", Network: "IDF", Name: "Line 2", TransportMode: "bus"},
		{ID: "line-3", Network: "IDF", Name: "T3a", TransportMode: "tram"},
		{ID: "line-4", Network: "IDF", Name: "A", TransportMode: "rail"},
		{ID: "line-5", Network: "IDF", Name: "A", TransportMode: "train"},
		{ID: "line-6", Network: "IDF", Name: "Ferry", TransportMode: "boat"},
	}
	tests := []struct {
		name      string
		database  []lineJSON
		id        string
		want      departures.Line
		wantFound bool
	}{
		{
			name:      "bare identifier uses first record",
			database:  database,
			id:        "line-1",
			want:      departures.Line{ID: "line-1", Name: "🚇Metro Line 1", VehicleType: departures.Metro},
			wantFound: true,
		},
		{
			name:      "wrapped STIF identifier",
			database:  database,
			id:        "STIF:Line::line-1:",
			want:      departures.Line{ID: "line-1", Name: "🚇Metro Line 1", VehicleType: departures.Metro},
			wantFound: true,
		},
		{
			name:      "second line",
			database:  database,
			id:        "line-2",
			want:      departures.Line{ID: "line-2", Name: "🚍Bus Line 2", VehicleType: departures.Bus},
			wantFound: true,
		},
		{
			name:      "tram line",
			database:  database,
			id:        "line-3",
			want:      departures.Line{ID: "line-3", Name: "🚊Tram 🟠T3a", VehicleType: departures.Tram},
			wantFound: true,
		},
		// The IDFM referential spells mainline rail as "rail".
		{
			name:      "rail line maps to a train",
			database:  database,
			id:        "line-4",
			want:      departures.Line{ID: "line-4", Name: "🚆RER/Transilien 🔴A", VehicleType: departures.Train},
			wantFound: true,
		},
		// Only the dataset's "rail" spelling maps to Train, so the legacy
		// "train" value keeps the Network + Name label and an unknown type.
		{
			name:      "legacy train mode is unmapped",
			database:  database,
			id:        "line-5",
			want:      departures.Line{ID: "line-5", Name: "IDF A", VehicleType: departures.UnknownVehicleType},
			wantFound: true,
		},
		{
			name:      "unknown mode keeps default name and vehicle type",
			database:  database,
			id:        "line-6",
			want:      departures.Line{ID: "line-6", Name: "IDF Ferry", VehicleType: departures.UnknownVehicleType},
			wantFound: true,
		},
		{
			name:     "identifier absent from referential",
			database: database,
			id:       "missing",
		},
		{
			name:     "empty identifier",
			database: database,
			id:       "",
		},
		{
			name: "nil database",
			id:   "line-1",
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			p := &provider{lines: tt.database}
			got, found := p.findLine(tt.id)
			if found != tt.wantFound {
				t.Errorf("findLine() found = %v, want %v", found, tt.wantFound)
			}
			if !reflect.DeepEqual(got, tt.want) {
				t.Errorf("findLine() = %#v, want %#v", got, tt.want)
			}
		})
	}
}

func TestWarmupLinesFromCache(t *testing.T) {
	p := newTestProvider(t)
	writeLineCacheForTest(t, p.dir, `[
	{"id_line":"line-1","name_line":"Line 1","networkname":"IDF","transportmode":"metro"}
]`)
	p.lines = []lineJSON{{ID: "stale"}}
	requestCount := 0
	failHTTPRequestsForTest(p, &requestCount)

	pending, err := p.warmupLines(context.Background())
	if err != nil {
		t.Fatalf("warmupLines() error = %v", err)
	}
	if pending != nil {
		t.Errorf("warmupLines() pending = %#v, want nil for usable cache", pending)
	}
	want := []lineJSON{{
		ID: "line-1", Name: "Line 1", Network: "IDF", TransportMode: "metro",
	}}
	if !reflect.DeepEqual(p.lines, want) {
		t.Errorf("lines = %#v, want %#v", p.lines, want)
	}
	if requestCount != 0 {
		t.Errorf("request count = %d, want 0", requestCount)
	}
}

func TestWarmupLinesRejectsMalformedCache(t *testing.T) {
	p := newTestProvider(t)
	writeLineCacheForTest(t, p.dir, `[{"id_line":`)
	requestCount := 0
	failHTTPRequestsForTest(p, &requestCount)

	pending, err := p.warmupLines(context.Background())
	if err == nil {
		t.Fatal("warmupLines() error = nil, want malformed cache error")
	}
	if pending != nil {
		t.Errorf("warmupLines() pending = %#v, want nil on error", pending)
	}
	wantErr := `unexpected EOF within "/0/id_line"`
	if !strings.Contains(err.Error(), wantErr) {
		t.Errorf("warmupLines() error = %q, want error containing %q", err.Error(), wantErr)
	}
	if requestCount != 0 {
		t.Errorf("request count = %d, want 0", requestCount)
	}
}

func writeLineCacheForTest(t *testing.T, dir, contents string) {
	t.Helper()
	if err := os.MkdirAll(dir, 0o700); err != nil {
		t.Fatalf("create cache directory: %v", err)
	}
	if err := os.WriteFile(filepath.Join(dir, "lines.json"), []byte(contents), 0o600); err != nil {
		t.Fatalf("write lines cache: %v", err)
	}
}
