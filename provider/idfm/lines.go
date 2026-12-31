package idfm

import (
	"context"
	"net/url"
	"strings"

	"github.com/MstchCmBck/quai/cache"
	"github.com/MstchCmBck/quai/departures"
)

// lineJSON is a line record in the IDFM referential.
type lineJSON struct {
	ID            string `json:"id_line"`
	Name          string `json:"name_line"`
	ShortName     string `json:"shortname_line"`
	Network       string `json:"networkname"`
	GroupOfLines  string `json:"shortname_groupoflines"`
	TransportMode string `json:"transportmode"`
	Type          string `json:"type"`
	Status        string `json:"status"`
}

// warmupLines loads the line referential from the cache or fetches it via ctx.
// It returns fetched rows for the caller to commit, or nil when the existing
// cache was usable.
func (p *provider) warmupLines(ctx context.Context) ([]lineJSON, error) {
	c := cache.New[lineJSON](p.dir)

	var err error
	p.lines, err = c.Load("lines")
	if err != nil {
		return nil, err
	}

	if len(p.lines) != 0 {
		return nil, nil
	}

	if len(p.lines) == 0 {
		requesturl, err := url.JoinPath(
			"https://data.iledefrance-mobilites.fr/api/explore/v2.1/",
			"catalog/datasets",
			"referentiel-des-lignes",
			"exports",
			"json")
		if err != nil {
			return nil, nil
		}

		p.lines, err = fetchDataset[lineJSON](ctx, p.client, requesturl)
		if err != nil {
			return nil, err
		}

		return p.lines, nil
	}

	return nil, nil
}

// findLine returns the line with the given ID.
func (p *provider) findLine(ref string) (departures.Line, bool) {
	ref = unwrapLineRef(ref)
	for _, l := range p.lines {
		var vtype departures.VehicleType
		switch l.TransportMode {
		case "tram":
			vtype = departures.Tram
		case "rail":
			vtype = departures.Train
		case "bus":
			vtype = departures.Bus
		case "metro":
			vtype = departures.Metro
		default:
			vtype = departures.UnknownVehicleType
		}

		if l.ID == ref {
			return departures.Line{
				ID:          ref,
				Name:        l.resolveName(),
				VehicleType: vtype,
			}, true
		}
	}
	return departures.Line{}, false
}

func (l lineJSON) resolveName() string {
	switch l.TransportMode {
	case "rail":
		return pretifyTrain(l.Name)
	case "bus":
		return pretifyBus(l.Name)
	case "metro":
		return pretifyMetro(l.Name)
	case "tram":
		return pretifyTram(l.Name)
	default:
		return l.Network + " " + l.Name
	}
}

func pretifyTrain(name string) string {
	b := strings.Builder{}

	b.WriteString("🚆RER/Transilien ")

	switch name {
	case "A":
		b.WriteString("🔴")
	case "B":
		b.WriteString("🔵")
	case "C":
		b.WriteString("🟡")
	case "D":
		b.WriteString("🟢")
	case "E":
		b.WriteString("🟣")
	case "H":
		b.WriteString("🟤")
	case "J":
		b.WriteString("🟢")
	case "K":
		b.WriteString("🟡")
	case "L":
		b.WriteString("🟣")
	case "P":
		b.WriteString("🟠")
	case "R":
		b.WriteString("🌸")
	case "U":
		b.WriteString("🔴")
	case "V":
		b.WriteString("🟢")
	}

	b.WriteString(name)

	return b.String()
}

func pretifyBus(name string) string {
	b := strings.Builder{}

	b.WriteString("🚍Bus ")
	b.WriteString(name)

	return b.String()
}

func pretifyMetro(name string) string {
	b := strings.Builder{}

	b.WriteString("🚇Metro ")

	switch name {
	case "1":
		b.WriteString("🟡")
	case "2":
		b.WriteString("🔵")
	case "3":
		b.WriteString("🟢")
	case "3bis":
		b.WriteString("🔵")
	case "4":
		b.WriteString("🟣")
	case "5":
		b.WriteString("🟠")
	case "6":
		b.WriteString("🟢")
	case "7":
		b.WriteString("🩷")
	case "7bis":
		b.WriteString("🟢")
	case "8":
		b.WriteString("🟣")
	case "9":
		b.WriteString("🟡")
	case "10":
		b.WriteString("🟡")
	case "11":
		b.WriteString("🟤")
	case "12":
		b.WriteString("🟢")
	case "13":
		b.WriteString("🔵")
	case "14":
		b.WriteString("🟣")
	}
	b.WriteString(name)

	return b.String()
}

func pretifyTram(name string) string {
	b := strings.Builder{}

	b.WriteString("🚊Tram ")

	switch name {
	case "T1":
		b.WriteString("🔵")
	case "T2":
		b.WriteString("🟣")
	case "T3a":
		b.WriteString("🟠")
	case "T3b":
		b.WriteString("🟢")
	case "T4":
		b.WriteString("🟡")
	case "T5":
		b.WriteString("🟣")
	case "T6":
		b.WriteString("🔴")
	case "T7":
		b.WriteString("🟤")
	case "T8":
		b.WriteString("🟢")
	case "T9":
		b.WriteString("🔵")
	case "T10":
		b.WriteString("🟢")
	case "T11":
		b.WriteString("🟠")
	case "T12":
		b.WriteString("🔴")
	case "T13":
		b.WriteString("🟤")
	case "T14":
		b.WriteString("🟢")
	}
	b.WriteString(name)

	return b.String()
}
