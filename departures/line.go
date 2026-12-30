package departures

import "fmt"

// Line is a route served by a station. ID is opaque and provider-native:
// comparable only within one provider.
type Line struct {
	ID          string
	Name        string
	VehicleType VehicleType
}

// VehicleType represent a vehicule type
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

var vehiculeTypeName = map[VehicleType]string{
	Metro:      "🚇",
	Train:      "🚆",
	LongTrain:  "🚄",
	ShortTrain: "🚈",
	Bus:        "🚌",
	Tram:       "🚊",
}

// String print the Line
func (l Line) String() string {
	return fmt.Sprint("%s line %s", l.VehicleType, " line ", l.Name)
}
