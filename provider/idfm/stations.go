package idfm

import (
	"context"
	"net/url"

	"github.com/MstchCmBck/quai/cache"
	"github.com/MstchCmBck/quai/departures"
)

// arretJSON mirrors the fields used from the IDFM arrets JSON export.
type arretJSON struct {
	StopPointRef string `json:"arrid"`
	Name         string `json:"arrname"`
	Type         string `json:"arrtype"`
	Town         string `json:"arrtown"`
	StopAreaRef  string `json:"zdaid"`
}

// filterUsableArrets rejects legacy derived station records, which decode with
// empty arrid and zdaid fields, and rows that cannot identify a stop area.
func filterUsableArrets(arrets []arretJSON) []arretJSON {
	usable := make([]arretJSON, 0, len(arrets))
	for _, arret := range arrets {
		if arret.StopPointRef != "" && arret.StopAreaRef != "" {
			usable = append(usable, arret)
		}
	}
	return usable
}

// warmupStations loads the raw arrets dataset into the in-memory station
// referential, using the stations cache first and fetching fresh data via ctx
// when no usable cached rows remain. It returns fetched raw rows for the caller
// to commit, or nil when the existing cache was usable.
func (p *provider) warmupStations(ctx context.Context) ([]arretJSON, error) {
	stationCache := cache.New[arretJSON](p.dir)

	// Try to retrieve []arretJSON from the stations cache first.
	arrets, err := stationCache.Load("stations")
	if err != nil {
		return nil, err
	}
	arrets = filterUsableArrets(arrets)
	if len(arrets) != 0 {
		p.arrets = arrets
		return nil, nil
	}

	// Otherwise, we recreate the stations cache from the raw arrets dataset.
	requesturl, err := url.JoinPath(
		"https://data.iledefrance-mobilites.fr/api/explore/v2.1/",
		"catalog/datasets",
		"arrets",
		"exports",
		"json")
	if err != nil {
		return nil, err
	}

	fetchedArrets, err := fetchDataset[arretJSON](
		ctx,
		p.client,
		requesturl)
	if err != nil {
		return nil, err
	}

	p.arrets = filterUsableArrets(fetchedArrets)
	return fetchedArrets, nil
}

// findStation looks up name in the in-memory station referential and returns
// the corresponding station.
// The boolean return value reports whether a matching station was found.
func (p *provider) findStation(name string) (departures.Station, bool) {
	for _, arret := range p.arrets {
		if arret.Name == name {
			return departures.Station{
				ID:   arret.StopAreaRef,
				Name: name,
				Town: arret.Town,
			}, true
		}
	}
	return departures.Station{}, false
}
