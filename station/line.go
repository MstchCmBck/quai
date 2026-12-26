package station

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"os"
	"path/filepath"
	"sort"
	"strings"
	"time"
)

const (
	// LinesDatasetURL is the official IDFM line referential export.
	LinesDatasetURL = "https://data.iledefrance-mobilites.fr/api/explore/v2.1/catalog/datasets/referentiel-des-lignes/exports/json"
	linesCacheFile  = "lines.json"
)

// ErrLineNotFound indicates that no cached line matches a human-readable query.
var ErrLineNotFound = errors.New("line not found")

// Line is a line in the IDFM line referential.
type Line struct {
	ID            string `json:"id_line"`
	Name          string `json:"name_line"`
	ShortName     string `json:"shortname_line"`
	Network       string `json:"networkname"`
	GroupOfLines  string `json:"shortname_groupoflines"`
	TransportMode string `json:"transportmode"`
	Type          string `json:"type"`
	Status        string `json:"status"`
}

// LineCache stores the line referential below the user's home directory.
type LineCache struct {
	path string
}

// NewLineCache creates a cache at ~/.local/cache/quai/lines.json.
func NewLineCache() (*LineCache, error) {
	homeDir, err := os.UserHomeDir()
	if err != nil {
		return nil, fmt.Errorf("find home directory: %w", err)
	}
	return &LineCache{path: filepath.Join(homeDir, ".local", "cache", "quai", linesCacheFile)}, nil
}

// Path returns the cached line referential file path.
func (c *LineCache) Path() string {
	return c.path
}

// Load reads the cached line referential.
func (c *LineCache) Load() ([]Line, error) {
	contents, err := os.ReadFile(c.path)
	if err != nil {
		return nil, fmt.Errorf("read line cache %q: %w", c.path, err)
	}
	var lines []Line
	if err := json.Unmarshal(contents, &lines); err != nil {
		return nil, fmt.Errorf("decode line cache %q: %w", c.path, err)
	}
	return lines, nil
}

// Save atomically replaces the cached line referential.
func (c *LineCache) Save(lines []Line) error {
	contents, err := json.MarshalIndent(lines, "", "  ")
	if err != nil {
		return fmt.Errorf("encode line cache: %w", err)
	}
	contents = append(contents, '\n')

	dir := filepath.Dir(c.path)
	if err := os.MkdirAll(dir, 0o700); err != nil {
		return fmt.Errorf("create line cache directory: %w", err)
	}
	tmp, err := os.CreateTemp(dir, ".lines-*.tmp")
	if err != nil {
		return fmt.Errorf("create temporary line cache: %w", err)
	}
	tmpPath := tmp.Name()
	defer os.Remove(tmpPath)
	if err := tmp.Chmod(0o600); err != nil {
		_ = tmp.Close()
		return fmt.Errorf("set line cache permissions: %w", err)
	}
	if _, err := tmp.Write(contents); err != nil {
		_ = tmp.Close()
		return fmt.Errorf("write line cache: %w", err)
	}
	if err := tmp.Close(); err != nil {
		return fmt.Errorf("close line cache: %w", err)
	}
	if err := os.Rename(tmpPath, c.path); err != nil {
		return fmt.Errorf("replace line cache: %w", err)
	}
	return nil
}

// LineFetcher downloads and caches the IDFM line referential.
type LineFetcher struct {
	Client *http.Client
	URL    string
	Cache  *LineCache
}

// FetchLinesAndCache downloads the official line referential into the default cache.
func FetchLinesAndCache(ctx context.Context, client *http.Client) error {
	cache, err := NewLineCache()
	if err != nil {
		return err
	}
	if client == nil {
		client = &http.Client{Timeout: 30 * time.Second}
	}
	fetcher := LineFetcher{Client: client, URL: LinesDatasetURL, Cache: cache}
	return fetcher.FetchAndCache(ctx)
}

// FetchAndCache downloads the configured line referential into the configured cache.
func (f LineFetcher) FetchAndCache(ctx context.Context) error {
	if f.Cache == nil {
		return fmt.Errorf("line cache is not configured")
	}
	if f.URL == "" {
		return fmt.Errorf("line dataset URL is not configured")
	}
	client := f.Client
	if client == nil {
		client = &http.Client{Timeout: 30 * time.Second}
	}

	var records []Line
	if err := fetchJSON(ctx, client, f.URL, &records, "line referential"); err != nil {
		return err
	}
	lines := make([]Line, 0, len(records))
	for _, line := range records {
		if _, ok := ParseLineRef(line.ID); !ok {
			continue
		}
		lines = append(lines, line)
	}
	if len(lines) == 0 {
		return fmt.Errorf("line referential contains no usable lines")
	}
	return f.Cache.Save(lines)
}

// ParseDirection separates a line name from an optional destination label.
// The destination is intentionally not validated against the stop referential.
func ParseDirection(query string) (line, destination string) {
	query = strings.TrimSpace(query)
	separators := []string{" - ", " – ", " — "}
	index := -1
	separator := ""
	for _, candidate := range separators {
		if i := strings.Index(query, candidate); i >= 0 && (index < 0 || i < index) {
			index = i
			separator = candidate
		}
	}
	if index < 0 {
		return query, ""
	}
	return strings.TrimSpace(query[:index]), strings.TrimSpace(query[index+len(separator):])
}

// ResolveLineRef resolves a direct LineRef or a human-readable line name to
// its canonical PRIM LineRef. An optional destination suffix is ignored by the
// resolver and remains available through ParseDirection. Non-replacement
// lines are preferred when both ordinary and replacement lines match.
func ResolveLineRef(lines []Line, query string) (string, error) {
	lineQuery, _ := ParseDirection(query)
	if canonical, ok := ParseLineRef(lineQuery); ok {
		return canonical, nil
	}
	query = strings.TrimSpace(lineQuery)
	normalizedQuery := normalizeStationName(query)
	if normalizedQuery == "" {
		return "", fmt.Errorf("line reference is empty")
	}

	candidates := make(map[string]Line)
	for _, line := range lines {
		canonical, ok := ParseLineRef(line.ID)
		if !ok || !lineMatches(line, normalizedQuery) {
			continue
		}
		candidates[canonical] = line
	}
	if len(candidates) == 0 {
		return "", fmt.Errorf("%w: %q", ErrLineNotFound, query)
	}

	nonReplacement := make(map[string]Line)
	for ref, line := range candidates {
		if !strings.EqualFold(strings.TrimSpace(line.Type), "REPLACEMENT_LINE_TYPE") {
			nonReplacement[ref] = line
		}
	}
	if len(nonReplacement) > 0 {
		candidates = nonReplacement
	}
	if len(candidates) == 1 {
		for ref := range candidates {
			return ref, nil
		}
	}

	refs := make([]string, 0, len(candidates))
	for ref := range candidates {
		refs = append(refs, ref)
	}
	sort.Strings(refs)
	return "", fmt.Errorf("line %q is ambiguous; matching LineRefs: %s", query, strings.Join(refs, ", "))
}

// ResolveLineRefForStation resolves a line name using only lines served by the
// requested station. This disambiguates short names such as "D" without
// confusing them with lines from other networks.
func ResolveLineRefForStation(lines []Line, stations []Station, stationValue, query string) (string, error) {
	lineQuery, _ := ParseDirection(query)
	if canonical, ok := ParseLineRef(lineQuery); ok {
		return canonical, nil
	}

	allowed := make(map[string]struct{})
	normalizedStation := normalizeStationName(stationValue)
	isPRIM := strings.HasPrefix(stationValue, "STIF:StopPoint:Q:")
	isStopArea := strings.HasPrefix(stationValue, "STIF:StopArea:SP:")
	stopAreaID := ""
	if isStopArea {
		stopAreaID = normalizedZoneID(stationValue)
	}
	for _, station := range stations {
		if station.ID == "" {
			continue
		}
		if isStopArea {
			// A StopArea monitoring ref joins to cached stops through ZoneID.
			if stopAreaID == "" || normalizedZoneID(station.ZoneID) != stopAreaID {
				continue
			}
		} else if isPRIM {
			if station.StopPointID() != stationValue {
				continue
			}
		} else if normalizeStationName(station.Name) != normalizedStation {
			continue
		}
		for _, ref := range station.LineRefs {
			if canonical, ok := ParseLineRef(ref); ok {
				allowed[canonical] = struct{}{}
			}
		}
	}
	if len(allowed) == 0 {
		return "", fmt.Errorf("%w: %q", ErrLineNotFound, strings.TrimSpace(lineQuery))
	}

	filtered := make([]Line, 0, len(lines))
	for _, line := range lines {
		canonical, ok := ParseLineRef(line.ID)
		if !ok {
			continue
		}
		if _, ok := allowed[canonical]; ok {
			filtered = append(filtered, line)
		}
	}
	return ResolveLineRef(filtered, lineQuery)
}

func lineMatches(line Line, normalizedQuery string) bool {
	aliases := []string{
		line.GroupOfLines,
		line.Name,
		line.ShortName,
		joinLineAlias(line.Network, line.ShortName),
		joinLineAlias(line.Network, line.Name),
	}
	for _, alias := range aliases {
		if alias != "" && normalizeStationName(alias) == normalizedQuery {
			return true
		}
	}
	return false
}

func joinLineAlias(parts ...string) string {
	nonEmpty := make([]string, 0, len(parts))
	for _, part := range parts {
		if strings.TrimSpace(part) != "" {
			nonEmpty = append(nonEmpty, strings.TrimSpace(part))
		}
	}
	return strings.Join(nonEmpty, " ")
}
