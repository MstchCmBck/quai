package departures

// Line is a route served by a station. ID is opaque and provider-native:
// comparable only within one provider.
type Line struct {
	ID          string
	Name        string
	VehicleType VehicleType
}

// VehicleType is the transport mode of a line.
type VehicleType int

const (
	UnknownVehicleType VehicleType = iota
	Metro
	Train
	LongTrain
	ShortTrain
	Bus
	Tram
)

var vehicleTypeName = map[VehicleType]string{
	Metro:      "🚇",
	Train:      "🚆",
	LongTrain:  "🚄",
	ShortTrain: "🚈",
	Bus:        "🚌",
	Tram:       "🚊",
}

// String returns the display name of the line.
func (l Line) String() string {
	return l.Name
}
