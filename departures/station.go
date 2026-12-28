package departures

import (
	"context"
	"net/url"
	"strings"
)

// Normalized domain model returned by lookups.
type station struct {
	name  string
	id    string
	lines []line
}

// Holds the in-memory slice of raw station records
// loaded from cache or fetched remotely.
var stationDatabase []stationJson

// Record in the Île-de-France Mobilités (IDFM) referential.
type stationJson struct {
	ID    string   `json:"id"`
	Name  string   `json:"name"`
	Type  string   `json:"type"`
	Town  string   `json:"town"`
	Stops []string `json:"stops"`
	Lines []string `json:"lines,omitempty"`
}

// datasetRecord mirrors the fields used from the IDFM JSON export.
type arretJson struct {
	StopPointRef string `json:"arrid"`
	Name         string `json:"arrname"`
	Type         string `json:"arrtype"`
	Town         string `json:"arrtown"`
	StopAreaRef  string `json:"zdaid"`
}

// lineStopRecord mirrors the fields used from the IDFM real-time perimeter
// dataset.
type lineStopRecord struct {
	LineRef      string `json:"line"`
	StopPointRef string `json:"stopPoint"`
}

// Initializes the station cache and populates the in-memory database.
// It first attempts to load existing data from the local cache
// and falls back to fetching fresh data via ctx when the cache is empty.
func InitStations(ctx context.Context) error {
	stationCache, err := newCache[stationJson]()
	if err != nil {
		return nil
	}

	// Try to retrieve []stationJson from stations.json file first
	sts, err := stationCache.load("stations")
	if err != nil {
		return nil
	}
	if len(sts) != 0 {
		stationDatabase = sts
		return nil
	}

	// Otherwise, we recreate stations.json from inference of "arrets" and "linerefs"
	arrets, err := initArrets(ctx)
	if err != nil {
		return nil
	}

	lineStops, err := initLineStop(ctx)
	if err != nil {
		return nil
	}

	stationDatabase = generateStations(arrets, lineStops)

	err = stationCache.save(stationDatabase, "stations")
	if err != nil {
		return nil
	}

	return nil
}

// Initialize the arrets cache
func initArrets(ctx context.Context) ([]arretJson, error) {
	cache, err := newCache[arretJson]()
	if err != nil {
		return nil, err
	}

	requesturl, err := url.JoinPath(
		"https://data.iledefrance-mobilites.fr/api/explore/v2.1/",
		"catalog/datasets",
		"arrets",
		"exports",
		"json")

	arrets, err := cache.fetch(requesturl, ctx)
	if err != nil {
		return nil, err
	}

	cache.save(arrets, "arrets")

	return arrets, nil
}

// Initialize the lineStop cache
func initLineStop(ctx context.Context) ([]lineStopRecord, error) {
	cache, err := newCache[lineStopRecord]()
	if err != nil {
		return nil, err
	}

	requestUrl, err := url.JoinPath(
		"https://data.iledefrance.fr/api/explore/v2.1/",
		"catalog/datasets",
		"perimetre-des-donnees-temps-reel-disponibles-sur-la-plateforme-dechanges-stif",
		"exports",
		"json")

	linerefs, err := cache.fetch(requestUrl, ctx)
	if err != nil {
		return nil, err
	}

	cache.save(linerefs, "unformatedlinerefs")

	var formated []lineStopRecord
	for _, l := range linerefs {
		f := lineStopRecord{
			LineRef:      unwrapLineRef(l.LineRef),
			StopPointRef: unwrapStopPointRef(l.StopPointRef),
		}
		formated = append(formated, f)
	}

	cache.save(formated, "linerefs")

	return linerefs, nil
}

func unwrapLineRef(ref string) string {
	trimed := strings.TrimPrefix(ref, "STIF:Line::")
	trimed = strings.TrimSuffix(trimed, ":")
	return trimed
}

func unwrapStopPointRef(ref string) string {
	trimed := strings.TrimPrefix(ref, "STIF:StopPoint:Q:")
	trimed = strings.TrimSuffix(trimed, ":")
	return trimed
}

func generateStations(arrets []arretJson, lines []lineStopRecord) []stationJson {
	// Map each StopPointRef (arrid) to its unique LineRefs.
	linesByStop := make(map[string][]string)
	seenLinesByStop := make(map[string]map[string]struct{})

	for _, l := range lines {
		if l.StopPointRef == "" || l.LineRef == "" {
			continue
		}
		if seenLinesByStop[l.StopPointRef] == nil {
			seenLinesByStop[l.StopPointRef] = make(map[string]struct{})
		}
		if _, exists := seenLinesByStop[l.StopPointRef][l.LineRef]; !exists {
			seenLinesByStop[l.StopPointRef][l.LineRef] = struct{}{}
			linesByStop[l.StopPointRef] = append(linesByStop[l.StopPointRef], l.LineRef)
		}
	}

	// Group arrets into deduplicated stations (keyed by zdaid, fallback to arrid).
	stationsByKey := make(map[string]*stationJson)
	stationOrder := make([]string, 0)
	seenStopsByStation := make(map[string]map[string]struct{})
	seenLinesByStation := make(map[string]map[string]struct{})

	for _, a := range arrets {
		stationKey := a.StopAreaRef
		if stationKey == "" {
			stationKey = a.StopPointRef
		}
		if stationKey == "" {
			continue
		}

		st, exists := stationsByKey[stationKey]
		if !exists {
			st = &stationJson{
				ID:    stationKey,
				Name:  a.Name,
				Type:  a.Type,
				Town:  a.Town,
				Stops: []string{},
			}
			stationsByKey[stationKey] = st
			stationOrder = append(stationOrder, stationKey)
			seenStopsByStation[stationKey] = make(map[string]struct{})
			seenLinesByStation[stationKey] = make(map[string]struct{})
		}

		// Add unique stop point ref to station.Stops.
		if a.StopPointRef != "" {
			if _, seen := seenStopsByStation[stationKey][a.StopPointRef]; !seen {
				seenStopsByStation[stationKey][a.StopPointRef] = struct{}{}
				st.Stops = append(st.Stops, a.StopPointRef)
			}

			// Merge unique lines served by this stop point into station.Lines.
			for _, lineRef := range linesByStop[a.StopPointRef] {
				if _, seen := seenLinesByStation[stationKey][lineRef]; !seen {
					seenLinesByStation[stationKey][lineRef] = struct{}{}
					st.Lines = append(st.Lines, lineRef)
				}
			}
		}
	}

	result := make([]stationJson, 0, len(stationOrder))
	for _, key := range stationOrder {
		result = append(result, *stationsByKey[key])
	}

	return result
}

// Searches database for an exact match on Name and returns
// the corresponding station.
// The boolean return value reports whether a matching station was found.
func findStation(name string) (station, bool) {
	for _, s := range stationDatabase {
		if s.Name == name {
			var lines []line
			for _, ref := range s.Lines {
				l, isFound := findLine(ref)
				if isFound {
					lines = append(lines, l)
				}
			}
			return station{
				name:  name,
				id:    s.wrapStopArea(),
				lines: lines,
			}, true
		}
	}
	return station{}, false
}

func (s station) String() string {
	return "station " + s.name
}

func (s stationJson) wrapStopArea() string {
	return "STIF:StopArea:SP:" + s.ID + ":"
}
