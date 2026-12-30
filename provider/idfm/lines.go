package idfm

import (
	"context"
	"net/url"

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

func (p *provider) warmupLines(ctx context.Context) error {
	c := cache.New[lineJSON](p.dir)

	var err error
	p.lines, err = c.Load("lines")
	if err != nil {
		return err
	}

	if len(p.lines) != 0 {
		return nil
	}

	if len(p.lines) == 0 {
		requesturl, err := url.JoinPath(
			"https://data.iledefrance-mobilites.fr/api/explore/v2.1/",
			"catalog/datasets",
			"referentiel-des-lignes",
			"exports",
			"json")

		p.lines, err = fetchDataset[lineJSON](ctx, p.client, requesturl)
		if err != nil {
			return err
		}

		err = c.Save(p.lines, "lines")
		if err != nil {
			return err
		}
	}

	return nil
}

// findLine returns the line with the given ID.
func (p *provider) findLine(ref string) (departures.Line, bool) {
	ref = unwrapLineRef(ref)
	for _, l := range p.lines {
		if l.ID == ref {
			return departures.Line{
				ID:   ref,
				Name: l.resolveName(),
				Mode: l.TransportMode,
			}, true
		}
	}
	return departures.Line{}, false
}

func (l lineJSON) resolveName() string {
	return l.Network + " " + l.Name
}
