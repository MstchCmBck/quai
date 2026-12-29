package idfm

import (
	"context"
	"net/url"

	"github.com/MstchCmBck/quai/cache"
	"github.com/MstchCmBck/quai/departures"
)

// Record in the Île-de-France Mobilités (IDFM) referential.
type stationJSON struct {
	ID    string   `json:"id"`
	Name  string   `json:"name"`
	Type  string   `json:"type"`
	Town  string   `json:"town"`
	Stops []string `json:"stops"`
	Lines []string `json:"lines,omitempty"`
}

// datasetRecord mirrors the fields used from the IDFM JSON export.
type arretJSON struct {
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

// warmupStations initializes the station cache and populates the in-memory database.
// It first attempts to load existing data from the local cache
// and falls back to fetching fresh data via ctx when the cache is empty.
func (p *provider) warmupStations(ctx context.Context) error {
	stationCache := cache.New[stationJSON](p.dir)

	// Try to retrieve []stationJSON from stations.json file first
	sts, err := stationCache.Load("stations")
	if err != nil {
		return err
	}
	if len(sts) != 0 {
		p.stations = sts
		return err
	}

	// Otherwise, we recreate stations.json from inference of "arrets" and "linerefs"
	arrets, err := p.initArrets(ctx)
	if err != nil {
		return err
	}

	lineStops, err := p.initLineStop(ctx)
	if err != nil {
		return err
	}

	p.stations = generateStations(arrets, lineStops)

	err = stationCache.Save(p.stations, "stations")
	if err != nil {
		return err
	}

	return nil
}

// Initialize the arrets cache
func (p *provider) initArrets(ctx context.Context) ([]arretJSON, error) {
	c := cache.New[arretJSON](p.dir)

	requesturl, err := url.JoinPath(
		"https://data.iledefrance-mobilites.fr/api/explore/v2.1/",
		"catalog/datasets",
		"arrets",
		"exports",
		"json")

	arrets, err := fetchDataset[arretJSON](ctx, p.client, requesturl)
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
func (p *provider) initLineStop(ctx context.Context) ([]lineStopRecord, error) {
	c := cache.New[lineStopRecord](p.dir)

	requestUrl, err := url.JoinPath(
		"https://data.iledefrance.fr/api/explore/v2.1/",
		"catalog/datasets",
		"perimetre-des-donnees-temps-reel-disponibles-sur-la-plateforme-dechanges-stif",
		"exports",
		"json")

	linerefs, err := fetchDataset[lineStopRecord](ctx, p.client, requestUrl)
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

func generateStations(arrets []arretJSON, lines []lineStopRecord) []stationJSON {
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
	stationsByKey := make(map[string]*stationJSON)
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
			st = &stationJSON{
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

	result := make([]stationJSON, 0, len(stationOrder))
	for _, key := range stationOrder {
		result = append(result, *stationsByKey[key])
	}

	return result
}

// Searches database for an exact match on Name and returns
// the corresponding station.
// The boolean return value reports whether a matching station was found.
func (p *provider) findStation(name string) (departures.Station, bool) {
	for _, s := range p.stations {
		if s.Name == name {
			var lines []departures.Line
			for _, ref := range s.Lines {
				l, isFound := p.findLine(ref)
				if isFound {
					lines = append(lines, l)
				}
			}
			return departures.Station{
				ID:    s.ID,
				Name:  name,
				Town:  s.Town,
				Lines: lines,
			}, true
		}
	}
	return departures.Station{}, false
}
