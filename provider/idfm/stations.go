package idfm

import (
	"context"
	"net/url"

	"github.com/MstchCmBck/quai/cache"
	"github.com/MstchCmBck/quai/departures"
)

// datasetRecord mirrors the fields used from the IDFM JSON export.
type stationJSON struct {
	StopPointRef string `json:"arrid"`
	Name         string `json:"arrname"`
	Type         string `json:"arrtype"`
	Town         string `json:"arrtown"`
	StopAreaRef  string `json:"zdaid"`
}

// warmupStations initializes the station cache and populates the in-memory database.
// It first attempts to load existing data from the local cache
// and falls back to fetching fresh data via ctx when the cache is empty.
func (p *provider) warmupStations(ctx context.Context) error {
	stationCache := cache.New[stationJSON](p.dir)

	// Try to retrieve []stationJSON from stations.json file first
	stations, err := stationCache.Load("stations")
	if err != nil {
		return err
	}
	if len(stations) != 0 {
		p.stations = stations
		return err
	}

	// Otherwise, we recreate stations.json
	requesturl, err := url.JoinPath(
		"https://data.iledefrance-mobilites.fr/api/explore/v2.1/",
		"catalog/datasets",
		"arrets",
		"exports",
		"json")
	if err != nil {
		return err
	}

	p.stations, err = fetchDataset[stationJSON](
		ctx,
		p.client,
		requesturl)
	if err != nil {
		return err
	}

	return stationCache.Save(p.stations, "stations")
}

// Searches database for an exact match on Name and returns
// the corresponding station.
// The boolean return value reports whether a matching station was found.
func (p *provider) findStation(name string) (departures.Station, bool) {
	for _, s := range p.stations {
		if s.Name == name {
			return departures.Station{
				ID:   s.StopAreaRef,
				Name: name,
				Town: s.Town,
			}, true
		}
	}
	return departures.Station{}, false
}
