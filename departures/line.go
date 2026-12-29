package departures

import (
	"context"
	"net/url"
	"strings"
)

type line struct {
	id   string
	name string
	mode string
}

var lineDatabase []lineJson

// Line is a lineJson in the IDFM lineJson referential.
type lineJson struct {
	ID            string `json:"id_line"`
	Name          string `json:"name_line"`
	ShortName     string `json:"shortname_line"`
	Network       string `json:"networkname"`
	GroupOfLines  string `json:"shortname_groupoflines"`
	TransportMode string `json:"transportmode"`
	Type          string `json:"type"`
	Status        string `json:"status"`
}

func InitLines(ctx context.Context) error {
	cache, err := newCache[lineJson]()
	if err != nil {
		return err
	}

	lineDatabase, err = cache.load("lines")
	if err != nil {
		return err
	}

	if len(lineDatabase) != 0 {
		return nil
	}

	if len(lineDatabase) == 0 {
		requesturl, err := url.JoinPath(
			"https://data.iledefrance-mobilites.fr/api/explore/v2.1/",
			"catalog/datasets",
			"referentiel-des-lignes",
			"exports",
			"json")

		lineDatabase, err = cache.fetch(requesturl, ctx)
		if err != nil {
			return err
		}

		err = cache.save(lineDatabase, "lines")
		if err != nil {
			return err
		}
	}

	return nil
}

func (l line) String() string {
	return l.mode + " line " + l.name
}

// Return the line that match the given name
func findLine(id string) (line, bool) {
	for _, l := range lineDatabase {
		if l.ID == id {
			return line{
				id:   wrapLineRef(id),
				name: l.resolveName(),
				mode: l.TransportMode,
			}, true
		}
	}
	return line{}, false
}

const (
	stifPrefix = "STIF:Line::"
	stifSufix  = ":"
)

func unwrapLineRef(ref string) string {
	trimed := strings.TrimPrefix(ref, stifPrefix)
	trimed = strings.TrimSuffix(trimed, stifSufix)
	return trimed
}

func wrapLineRef(ref string) string {
	return stifPrefix + ref + stifSufix
}

func (l lineJson) resolveName() string {
	return l.Network + " " + l.Name
}
