package departures

import (
	"context"
	"net/url"
	"strings"

	"github.com/MstchCmBck/quai/cache"
)

var lineDatabase []lineJson

// lineJson is a line record in the IDFM referential.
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
	dir, err := cacheDir(idfmProviderName)
	if err != nil {
		return err
	}
	c := cache.New[lineJson](dir)

	lineDatabase, err = c.Load("lines")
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

		lineDatabase, err = fetchDataset[lineJson](ctx, requesturl)
		if err != nil {
			return err
		}

		err = c.Save(lineDatabase, "lines")
		if err != nil {
			return err
		}
	}

	return nil
}

// Return the line that match the given name.
func findLine(id string) (Line, bool) {
	for _, l := range lineDatabase {
		if l.ID == id {
			return Line{
				ID:   id,
				Name: l.resolveName(),
				Mode: l.TransportMode,
			}, true
		}
	}
	return Line{}, false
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
