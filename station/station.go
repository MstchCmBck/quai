// Package station downloads and caches the Île-de-France Mobilités stop
// referential used by quai's station-related commands.
package station

import (
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"os"
	"path/filepath"
	"slices"
	"sort"
	"strings"
	"time"
	"unicode"

	"golang.org/x/text/unicode/norm"
)

const (
	// DatasetURL is the official IDFM open-data export for the stop referential.
	DatasetURL = "https://data.iledefrance-mobilites.fr/api/explore/v2.1/catalog/datasets/arrets/exports/json"
	// LineDatasetURL is the official IDFM real-time perimeter export, which
	// maps line references directly to SIRI StopPoint references.
	LineDatasetURL = "https://data.iledefrance.fr/api/explore/v2.1/catalog/datasets/perimetre-des-donnees-temps-reel-disponibles-sur-la-plateforme-dechanges-stif/exports/json"
	cacheFile      = "stations.json"
)

// Station is a stop in the IDFM referential.
type Station struct {
	ID       string   `json:"id"`
	Name     string   `json:"name"`
	Type     string   `json:"type"`
	Town     string   `json:"town"`
	ZoneID   string   `json:"zone_id"`
	LineRefs []string `json:"line_refs,omitempty"`
}

// datasetRecord mirrors the fields used from the IDFM JSON export.
type datasetRecord struct {
	ID     string `json:"arrid"`
	Name   string `json:"arrname"`
	Type   string `json:"arrtype"`
	Town   string `json:"arrtown"`
	ZoneID string `json:"zdaid"`
}

// lineStopRecord mirrors the fields used from the IDFM real-time perimeter
// dataset.
type lineStopRecord struct {
	LineRef      string `json:"line"`
	StopPointRef string `json:"siri_stoppointref"`
}

func (r datasetRecord) station() Station {
	return Station{ID: r.ID, Name: r.Name, Type: r.Type, Town: r.Town, ZoneID: r.ZoneID}
}

// Cache stores the station referential below the user's home directory.
type Cache struct {
	path string
}

// NewCache creates a cache at ~/.local/cache/quai/stations.json.
func NewCache() (*Cache, error) {
	homeDir, err := os.UserHomeDir()
	if err != nil {
		return nil, fmt.Errorf("find home directory: %w", err)
	}

	return &Cache{path: filepath.Join(homeDir, ".local", "cache", "quai", cacheFile)}, nil
}

// Path returns the cached referential file path.
func (c *Cache) Path() string {
	return c.path
}

// Load reads the cached station referential.
func (c *Cache) Load() ([]Station, error) {
	contents, err := os.ReadFile(c.path)
	if err != nil {
		return nil, fmt.Errorf("read station cache %q: %w", c.path, err)
	}

	var stations []Station
	if err := json.Unmarshal(contents, &stations); err != nil {
		return nil, fmt.Errorf("decode station cache %q: %w", c.path, err)
	}
	return stations, nil
}

// Save atomically replaces the cached station referential.
func (c *Cache) Save(stations []Station) error {
	contents, err := json.MarshalIndent(stations, "", "  ")
	if err != nil {
		return fmt.Errorf("encode station cache: %w", err)
	}
	contents = append(contents, '\n')

	dir := filepath.Dir(c.path)
	if err := os.MkdirAll(dir, 0o700); err != nil {
		return fmt.Errorf("create station cache directory: %w", err)
	}

	tmp, err := os.CreateTemp(dir, ".stations-*.tmp")
	if err != nil {
		return fmt.Errorf("create temporary station cache: %w", err)
	}
	tmpPath := tmp.Name()
	defer os.Remove(tmpPath)

	if err := tmp.Chmod(0o600); err != nil {
		_ = tmp.Close()
		return fmt.Errorf("set station cache permissions: %w", err)
	}
	if _, err := tmp.Write(contents); err != nil {
		_ = tmp.Close()
		return fmt.Errorf("write station cache: %w", err)
	}
	if err := tmp.Close(); err != nil {
		return fmt.Errorf("close station cache: %w", err)
	}
	if err := os.Rename(tmpPath, c.path); err != nil {
		return fmt.Errorf("replace station cache: %w", err)
	}
	return nil
}

// Fetcher downloads and caches a station referential.
type Fetcher struct {
	Client  *http.Client
	URL     string
	LineURL string
	Cache   *Cache
}

// FetchAndCache downloads the official referential into the default cache.
// A nil client uses an HTTP client with a 30-second timeout.
func FetchAndCache(ctx context.Context, client *http.Client) error {
	cache, err := NewCache()
	if err != nil {
		return err
	}
	if client == nil {
		client = &http.Client{Timeout: 30 * time.Second}
	}

	fetcher := Fetcher{Client: client, URL: DatasetURL, LineURL: LineDatasetURL, Cache: cache}
	if err := fetcher.FetchAndCache(ctx); err != nil {
		return err
	}
	return FetchLinesAndCache(ctx, client)
}

// FetchAndCache downloads the configured referential into the configured cache.
func (f Fetcher) FetchAndCache(ctx context.Context) error {
	if f.Cache == nil {
		return fmt.Errorf("station cache is not configured")
	}
	if f.URL == "" {
		return fmt.Errorf("station dataset URL is not configured")
	}
	client := f.Client
	if client == nil {
		client = &http.Client{Timeout: 30 * time.Second}
	}

	var records []datasetRecord
	if err := fetchJSON(ctx, client, f.URL, &records, "station referential"); err != nil {
		return err
	}

	stations := make([]Station, 0, len(records))
	for _, record := range records {
		if record.ID == "" || record.Name == "" {
			continue
		}
		stations = append(stations, record.station())
	}
	if len(stations) == 0 {
		return fmt.Errorf("station referential contains no usable stops")
	}

	if f.LineURL != "" {
		var lineRecords []lineStopRecord
		if err := fetchJSON(ctx, client, f.LineURL, &lineRecords, "line referential"); err != nil {
			return err
		}
		attachLineRefs(stations, lineRecords)
	}

	return f.Cache.Save(stations)
}

// fetchJSON downloads a JSON export into destination.
func fetchJSON(ctx context.Context, client *http.Client, url string, destination any, description string) error {
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, url, nil)
	if err != nil {
		return fmt.Errorf("create %s request: %w", description, err)
	}
	resp, err := client.Do(req)
	if err != nil {
		return fmt.Errorf("fetch %s: %w", description, err)
	}
	defer resp.Body.Close()

	if resp.StatusCode != http.StatusOK {
		return fmt.Errorf("fetch %s: unexpected HTTP status %s", description, resp.Status)
	}
	if err := json.NewDecoder(resp.Body).Decode(destination); err != nil {
		return fmt.Errorf("decode %s: %w", description, err)
	}
	return nil
}

// attachLineRefs joins real-time line/stop relations onto the cached physical
// stops using the SIRI StopPointRef, which is already a PRIM Q identifier.
func attachLineRefs(stations []Station, records []lineStopRecord) {
	byStopPoint := make(map[string][]int)
	for i := range stations {
		if stations[i].ID != "" {
			byStopPoint[stations[i].StopPointID()] = append(byStopPoint[stations[i].StopPointID()], i)
		}
	}

	for _, record := range records {
		lineRef, ok := ParseLineRef(record.LineRef)
		if !ok || record.StopPointRef == "" {
			continue
		}
		for _, i := range byStopPoint[record.StopPointRef] {
			addLineRef(&stations[i], lineRef)
		}
	}
	for i := range stations {
		sort.Strings(stations[i].LineRefs)
	}
}

func addLineRef(station *Station, lineRef string) {
	if slices.Contains(station.LineRefs, lineRef) {
		return
	}
	station.LineRefs = append(station.LineRefs, lineRef)
}

// Completions returns sorted, unique station names matching toComplete.
// Matching is case-insensitive and uses a prefix, as expected by Cobra.
func Completions(stations []Station, toComplete string) []string {
	prefix := strings.ToLower(toComplete)
	seen := make(map[string]struct{})
	names := make([]string, 0)
	for _, station := range stations {
		if station.Name == "" || !strings.HasPrefix(strings.ToLower(station.Name), prefix) {
			continue
		}
		if _, ok := seen[station.Name]; ok {
			continue
		}
		seen[station.Name] = struct{}{}
		names = append(names, station.Name)
	}

	sort.Slice(names, func(i, j int) bool {
		left, right := strings.ToLower(names[i]), strings.ToLower(names[j])
		if left == right {
			return names[i] < names[j]
		}
		return left < right
	})
	return names
}

// StopPointID returns the PRIM identifier for this physical stop.
func (s Station) StopPointID() string {
	if strings.HasPrefix(s.ID, "STIF:StopPoint:Q:") {
		return s.ID
	}
	return "STIF:StopPoint:Q:" + s.ID + ":"
}

// ResolveStationName resolves a human-readable station name to its PRIM Stop
// Point identifier. Matching ignores case, accents, punctuation, and repeated
// whitespace. An ambiguous name returns an error instead of selecting an
// arbitrary physical platform.
func ResolveStationName(stations []Station, name string) (string, error) {
	return resolveStationCandidates(stations, name)
}

// StationCandidatesForLine returns the unique physical StopPoints for a
// station name and line. The cache must contain line references joined from
// the IDFM real-time perimeter dataset. Candidates are sorted by StopPoint ID.
func StationCandidatesForLine(stations []Station, name, lineRef string) ([]Station, error) {
	canonicalLineRef, ok := ParseLineRef(lineRef)
	if !ok {
		return nil, fmt.Errorf("invalid line reference %q", lineRef)
	}
	normalizedName := normalizeStationName(name)
	if normalizedName == "" {
		return nil, fmt.Errorf("station name is empty")
	}

	byID := make(map[string]Station)
	conflictingZoneIDs := make(map[string]struct{})
	for _, station := range stations {
		if station.ID == "" || normalizeStationName(station.Name) != normalizedName || !hasLineRef(station, canonicalLineRef) {
			continue
		}
		id := station.StopPointID()
		if _, conflicted := conflictingZoneIDs[id]; conflicted {
			continue
		}
		if existing, ok := byID[id]; ok {
			// Duplicate referential rows can carry complementary zone data.
			if existing.ZoneID == "" && station.ZoneID != "" {
				existing.ZoneID = station.ZoneID
				byID[id] = existing
			} else if existing.ZoneID != "" && station.ZoneID != "" && normalizedZoneID(existing.ZoneID) != normalizedZoneID(station.ZoneID) {
				// Do not let the shared-StopArea fast path hide ambiguous zones.
				existing.ZoneID = ""
				byID[id] = existing
				conflictingZoneIDs[id] = struct{}{}
			}
			continue
		}
		byID[id] = station
	}
	if len(byID) == 0 {
		return nil, fmt.Errorf("station %q is not served by line %q in the cached referential", name, lineRef)
	}

	candidates := make([]Station, 0, len(byID))
	for _, station := range byID {
		candidates = append(candidates, station)
	}
	sort.Slice(candidates, func(i, j int) bool {
		return candidates[i].StopPointID() < candidates[j].StopPointID()
	})
	return candidates, nil
}

// ResolveStationNameForLine resolves a station name to the physical StopPoint
// served by lineRef. It returns an ambiguity error when more than one cached
// StopPoint remains; callers can use StationCandidatesForLine for live
// disambiguation.
func ResolveStationNameForLine(stations []Station, name, lineRef string) (string, error) {
	canonicalLineRef, ok := ParseLineRef(lineRef)
	if !ok {
		return "", fmt.Errorf("invalid line reference %q", lineRef)
	}
	candidates, err := StationCandidatesForLine(stations, name, lineRef)
	if err != nil {
		return "", err
	}
	resolved, err := resolveStationCandidates(candidates, name)
	if err != nil {
		return "", fmt.Errorf("line %q: %w", canonicalLineRef, err)
	}
	return resolved, nil
}

// ParseLineRef converts the accepted LineRef spellings to the canonical PRIM
// form STIF:Line::Cxxxxx:. The boolean is false for ordinary direction labels.
func ParseLineRef(value string) (string, bool) {
	value = strings.TrimSpace(value)
	upperValue := strings.ToUpper(value)
	var id string
	switch {
	case strings.HasPrefix(upperValue, "STIF:LINE::"):
		id = strings.TrimSuffix(value[len("STIF:Line::"):], ":")
	case strings.HasPrefix(upperValue, "IDFM:"):
		id = value[len("IDFM:"):]
	default:
		id = value
	}
	if len(id) < 2 || (id[0] != 'C' && id[0] != 'c') {
		return "", false
	}
	for _, r := range id[1:] {
		if r < '0' || r > '9' {
			return "", false
		}
	}
	return "STIF:Line::" + strings.ToUpper(id) + ":", true
}

func resolveStationCandidates(stations []Station, name string) (string, error) {
	normalizedName := normalizeStationName(name)
	if normalizedName == "" {
		return "", fmt.Errorf("station name is empty")
	}

	matches := make(map[string]struct{})
	for _, station := range stations {
		if station.ID == "" || normalizeStationName(station.Name) != normalizedName {
			continue
		}
		matches[station.StopPointID()] = struct{}{}
	}

	if len(matches) == 0 {
		return "", fmt.Errorf("station %q not found", name)
	}
	if len(matches) > 1 {
		ids := make([]string, 0, len(matches))
		for id := range matches {
			ids = append(ids, id)
		}
		sort.Strings(ids)
		return "", fmt.Errorf("station %q is ambiguous; matching Stop Point IDs: %s", name, strings.Join(ids, ", "))
	}

	for id := range matches {
		return id, nil
	}
	return "", fmt.Errorf("station %q not found", name)
}

// normalizedZoneID returns the comparison form for bare StopArea IDs and
// SP-prefixed monitoring references.
func normalizedZoneID(zoneID string) string {
	const stopAreaPrefix = "STIF:StopArea:SP:"

	zoneID = strings.TrimSpace(zoneID)
	if strings.HasPrefix(zoneID, stopAreaPrefix) {
		zoneID = strings.TrimPrefix(zoneID, stopAreaPrefix)
	}
	return strings.Trim(zoneID, ":")
}

func hasLineRef(station Station, lineRef string) bool {
	for _, ref := range station.LineRefs {
		canonical, ok := ParseLineRef(ref)
		if ok && canonical == lineRef {
			return true
		}
	}
	return false
}

// NormalizeName produces a comparable name key for PRIM and station matching.
// It ignores case, accents, punctuation, and repeated whitespace.
func NormalizeName(name string) string {
	return normalizeStationName(name)
}

// normalizeStationName produces a comparable station-name key. NFD separates
// accented letters from their combining marks; punctuation becomes whitespace.
func normalizeStationName(name string) string {
	var normalized strings.Builder
	pendingSpace := false
	for _, r := range strings.ToLower(norm.NFD.String(name)) {
		if unicode.Is(unicode.Mn, r) {
			continue
		}
		if !unicode.IsLetter(r) && !unicode.IsDigit(r) {
			pendingSpace = true
			continue
		}
		if pendingSpace && normalized.Len() > 0 {
			normalized.WriteByte(' ')
		}
		pendingSpace = false
		normalized.WriteRune(r)
	}
	return normalized.String()
}
