package departures

import (
	"context"
	"net/url"
	"strings"

	"github.com/MstchCmBck/quai/cache"
)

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
	StopPointRef string `json:"siri_stoppointref"`
}

// Initializes the station cache and populates the in-memory database.
// It first attempts to load existing data from the local cache
// and falls back to fetching fresh data via ctx when the cache is empty.
func InitStations(ctx context.Context) error {
	dir, err := cacheDir(idfmProviderName)
	if err != nil {
		return err
	}
	stationCache := cache.New[stationJson](dir)

	// Try to retrieve []stationJson from stations.json file first
	sts, err := stationCache.Load("stations")
	if err != nil {
		return err
	}
	if len(sts) != 0 {
		stationDatabase = sts
		return err
	}

	// Otherwise, we recreate stations.json from inference of "arrets" and "linerefs"
	arrets, err := initArrets(ctx)
	if err != nil {
		return err
	}

	lineStops, err := initLineStop(ctx)
	if err != nil {
		return err
	}

	stationDatabase = generateStations(arrets, lineStops)

	err = stationCache.Save(stationDatabase, "stations")
	if err != nil {
		return err
	}

	return nil
}

// Initialize the arrets cache
func initArrets(ctx context.Context) ([]arretJson, error) {
	dir, err := cacheDir(idfmProviderName)
	if err != nil {
		return nil, err
	}
	c := cache.New[arretJson](dir)

	requesturl, err := url.JoinPath(
		"https://data.iledefrance-mobilites.fr/api/explore/v2.1/",
		"catalog/datasets",
		"arrets",
		"exports",
		"json")

	arrets, err := fetchDataset[arretJson](ctx, requesturl)
	if err != nil {
		return nil, err
	}

	err = c.Save(arrets, "arrets")
	if err != nil {
		return nil, err
	}

	return arrets, nil
}

// Initialize the lineStop cache
func initLineStop(ctx context.Context) ([]lineStopRecord, error) {
	dir, err := cacheDir(idfmProviderName)
	if err != nil {
		return nil, err
	}
	c := cache.New[lineStopRecord](dir)

	requestUrl, err := url.JoinPath(
		"https://data.iledefrance.fr/api/explore/v2.1/",
		"catalog/datasets",
		"perimetre-des-donnees-temps-reel-disponibles-sur-la-plateforme-dechanges-stif",
		"exports",
		"json")

	linerefs, err := fetchDataset[lineStopRecord](ctx, requestUrl)
	if err != nil {
		return nil, err
	}

	err = c.Save(linerefs, "unformatedlinerefs")
	if err != nil {
		return nil, err
	}

	var formated []lineStopRecord
	for _, l := range linerefs {
		f := lineStopRecord{
			LineRef:      unwrapLineRef(l.LineRef),
			StopPointRef: unwrapStopPointRef(l.StopPointRef),
		}
		formated = append(formated, f)
	}

	err = c.Save(formated, "linerefs")
	if err != nil {
		return nil, err
	}

	return formated, nil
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
func findStation(name string) (Station, bool) {
	for _, s := range stationDatabase {
		if s.Name == name {
			var lines []Line
			for _, ref := range s.Lines {
				l, isFound := findLine(ref)
				if isFound {
					lines = append(lines, l)
				}
			}
			return Station{
				ID:    s.ID,
				Name:  name,
				Town:  s.Town,
				Lines: lines,
			}, true
		}
	}
	return Station{}, false
}

func wrapStopArea(id string) string {
	return "STIF:StopArea:SP:" + id + ":"
}
