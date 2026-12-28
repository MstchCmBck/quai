package departures

import (
	"context"
	"net/url"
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
	ID       string   `json:"id"`
	Name     string   `json:"name"`
	Type     string   `json:"type"`
	Town     string   `json:"town"`
	ZoneID   string   `json:"zone_id"`
	LineRefs []string `json:"line_refs,omitempty"`
}

// datasetRecord mirrors the fields used from the IDFM JSON export.
type arretJson struct {
	ID     string `json:"arrid"`
	Name   string `json:"arrname"`
	Type   string `json:"arrtype"`
	Town   string `json:"arrtown"`
	ZoneID string `json:"zdaid"`
}

// Return a partially initialized stationsJson
func (a arretJson) toStation() stationJson {
	return stationJson{
		ID:     a.ID,
		Name:   a.Name,
		Type:   a.Name,
		Town:   a.Town,
		ZoneID: a.ZoneID,
	}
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

	for _, a := range arrets {
		st := a.toStation()
		st.attachLineByRef(lineStops)

		stationDatabase = append(stationDatabase, st)
	}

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

	return linerefs, nil
}

func (s stationJson) attachLineByRef(lines []lineStopRecord) {
}

// Searches database for an exact match on Name and returns
// the corresponding station.
// The boolean return value reports whether a matching station was found.
func findStation(name string) (station, bool) {
	for _, s := range stationDatabase {
		if s.Name == name {
			var lines []line
			for _, ref := range s.LineRefs {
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
