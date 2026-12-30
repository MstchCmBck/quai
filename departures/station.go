package departures

// Station is a place where departures are monitored. ID is opaque and
// provider-native.
type Station struct {
	ID   string
	Name string
	Town string
}

func (s Station) String() string {
	return s.Name
}
