package prim

import (
	"encoding/json"
	"os"
	"path/filepath"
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

func InitStations() (stations, error) {
	cachepath, err := os.UserCacheDir()
	if err != nil {
		return stations{}, err
	}
	path := filepath.Join(cachepath, "quai", "stations.json")
	contents, err := os.ReadFile(path)
	var st []station
	err = json.Unmarshal(contents, &st)
	if err != nil {
		return stations{}, err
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
