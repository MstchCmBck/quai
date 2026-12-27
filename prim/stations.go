package prim

type Stations struct {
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

func NewStations() Stations {
	return Stations{}
}

func (s Stations) find(name string) (station, bool) {
	for _, st := range s.stations {
		if st.Name == name {
			return st, true
		}
	}
	return station{}, false
}
