package departures

import (
	"context"
	"os"
	"path/filepath"
	"reflect"
	"runtime"
	"strings"
	"testing"
)

// InitLines' cache-miss path fetches a hard-coded remote URL and has no
// injectable HTTP client or base URL, so its network path is not exercised.
func TestLineString(t *testing.T) {
	tests := []struct {
		name  string
		value line
		want  string
	}{
		{
			name:  "populated",
			value: line{id: "line-1", name: "Line 1", mode: "metro"},
			want:  "metro line Line 1",
		},
		{
			name:  "zero value",
			value: line{},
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

func TestLineJSONResolveName(t *testing.T) {
	tests := []struct {
		name   string
		record lineJson
		want   string
	}{
		{
			name:   "network and name",
			record: lineJson{Network: "IDF", Name: "Line 1"},
			want:   "IDF Line 1",
		},
		// Characterization tests of current implementation behavior, not desired
		// behavior: resolveName in departures/line.go concatenates Network and
		// Name unconditionally. Missing referential fields therefore yield a
		// stray space. Revise these cases together with the implementation when
		// that behavior is fixed.
		{
			name:   "characterization: missing network",
			record: lineJson{Name: "Line 1"},
			want:   " Line 1",
		},
		{
			name:   "characterization: missing name",
			record: lineJson{Network: "IDF"},
			want:   "IDF ",
		},
		{
			name:   "characterization: empty record",
			record: lineJson{},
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

func TestWrapLineRef(t *testing.T) {
	tests := []struct {
		name string
		ref  string
		want string
	}{
		{name: "identifier", ref: "line-1", want: "STIF:Line::line-1:"},
		{name: "empty identifier", ref: "", want: "STIF:Line:::"},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			if got := wrapLineRef(tt.ref); got != tt.want {
				t.Errorf("wrapLineRef(%q) = %q, want %q", tt.ref, got, tt.want)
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
	preserveLineDatabaseForTest(t)
	database := []lineJson{
		{ID: "line-1", Network: "IDF", Name: "Line 1", TransportMode: "metro"},
		{ID: "line-1", Network: "Other", Name: "Duplicate", TransportMode: "bus"},
		{ID: "line-2", Network: "IDF", Name: "Line 2", TransportMode: "bus"},
	}
	tests := []struct {
		name      string
		database  []lineJson
		id        string
		want      line
		wantFound bool
	}{
		{
			name:      "match uses first record",
			database:  database,
			id:        "line-1",
			want:      line{id: "STIF:Line::line-1:", name: "IDF Line 1", mode: "metro"},
			wantFound: true,
		},
		{
			name:      "second line",
			database:  database,
			id:        "line-2",
			want:      line{id: "STIF:Line::line-2:", name: "IDF Line 2", mode: "bus"},
			wantFound: true,
		},
		{
			name:     "unknown identifier",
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
			lineDatabase = tt.database
			got, found := findLine(tt.id)
			if found != tt.wantFound {
				t.Errorf("findLine() found = %v, want %v", found, tt.wantFound)
			}
			if !reflect.DeepEqual(got, tt.want) {
				t.Errorf("findLine() = %#v, want %#v", got, tt.want)
			}
		})
	}
}

func TestInitLinesFromCache(t *testing.T) {
	requireXDGCacheDir(t)
	preserveLineDatabaseForTest(t)
	cacheHome := t.TempDir()
	t.Setenv("XDG_CACHE_HOME", cacheHome)
	writeLineCacheForTest(t, cacheHome, `[
	{"id_line":"line-1","name_line":"Line 1","networkname":"IDF","transportmode":"metro"}
]`)
	lineDatabase = []lineJson{{ID: "stale"}}

	if err := InitLines(context.Background()); err != nil {
		t.Fatalf("InitLines() error = %v", err)
	}
	want := []lineJson{{
		ID: "line-1", Name: "Line 1", Network: "IDF", TransportMode: "metro",
	}}
	if !reflect.DeepEqual(lineDatabase, want) {
		t.Errorf("lineDatabase = %#v, want %#v", lineDatabase, want)
	}
}

func TestInitLinesRejectsMalformedCache(t *testing.T) {
	requireXDGCacheDir(t)
	preserveLineDatabaseForTest(t)
	cacheHome := t.TempDir()
	t.Setenv("XDG_CACHE_HOME", cacheHome)
	writeLineCacheForTest(t, cacheHome, `[{"id_line":`)

	err := InitLines(context.Background())
	if err == nil {
		t.Fatal("InitLines() error = nil, want malformed cache error")
	}
	wantErr := `unexpected EOF within "/0/id_line"`
	if !strings.Contains(err.Error(), wantErr) {
		t.Errorf("InitLines() error = %q, want error containing %q", err.Error(), wantErr)
	}
}

func TestInitLinesRejectsInvalidCacheDirectory(t *testing.T) {
	requireXDGCacheDir(t)
	preserveLineDatabaseForTest(t)
	t.Setenv("HOME", t.TempDir())
	t.Setenv("XDG_CACHE_HOME", "relative-cache")
	lineDatabase = []lineJson{{ID: "stale"}}
	wantDatabase := []lineJson{{ID: "stale"}}

	err := InitLines(context.Background())
	if err == nil {
		t.Fatal("InitLines() error = nil, want cache directory error")
	}
	wantErr := "path in $XDG_CACHE_HOME is relative"
	if !strings.Contains(err.Error(), wantErr) {
		t.Errorf("InitLines() error = %q, want error containing %q", err.Error(), wantErr)
	}
	if !reflect.DeepEqual(lineDatabase, wantDatabase) {
		t.Errorf("lineDatabase = %#v, want unchanged %#v", lineDatabase, wantDatabase)
	}
}

func requireXDGCacheDir(t *testing.T) {
	t.Helper()
	if runtime.GOOS != "linux" {
		t.Skip("os.UserCacheDir ignores XDG_CACHE_HOME on " + runtime.GOOS)
	}
}

func preserveLineDatabaseForTest(t *testing.T) {
	t.Helper()
	original := lineDatabase
	t.Cleanup(func() { lineDatabase = original })
}

func writeLineCacheForTest(t *testing.T, cacheHome, contents string) {
	t.Helper()
	dir := filepath.Join(cacheHome, "quai")
	if err := os.MkdirAll(dir, 0o700); err != nil {
		t.Fatalf("create cache directory: %v", err)
	}
	if err := os.WriteFile(filepath.Join(dir, "lines.json"), []byte(contents), 0o600); err != nil {
		t.Fatalf("write lines cache: %v", err)
	}
}
