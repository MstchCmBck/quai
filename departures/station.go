package departures

import (
	"context"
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

// Initializes the station cache and populates the in-memory database.
// It first attempts to load existing data from the local cache
// and falls back to fetching fresh data via ctx when the cache is empty.
func InitStations(ctx context.Context) error {
	cache, err := newCache[stationJson]("stations", "arrets")
	if err != nil {
		return err
	}

	stations, err := cache.load()
	if err != nil {
		return err
	}

	// Fetch from source if no cached records are present.
	if len(stations) == 0 {
		err := cache.fetch(ctx)
		if err != nil {
			return err
		}

		stations, err = cache.load()
		if err != nil {
			return err
		}
	}
	stationDatabase = stations
	return nil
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
