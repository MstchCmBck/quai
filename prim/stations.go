package prim

import (
	"context"
)

type stations struct {
	stations []station
}

// Station is a stop in the IDFM referential.
type station struct {
	ID       string   `json:"id"`
	Name     string   `json:"name"`
	Type     string   `json:"type"`
	Town     string   `json:"town"`
	ZoneID   string   `json:"zone_id"`
	LineRefs []string `json:"line_refs,omitempty"`
}

func InitStations(ctx context.Context) (stations, error) {
	cache, err := newCache[station]("stations", "arrets")
	if err != nil {
		return stations{}, err
	}

	st, err := cache.load()
	if err != nil {
		return stations{}, err
	}

	if len(st) == 0 {
		cache.fetch(ctx)
	}
	return stations{stations: st}, nil
}

func (s stations) find(name string) (station, bool) {
	for _, st := range s.stations {
		if st.Name == name {
			return st, true
		}
	}
	return station{}, false
}
