package prim

import (
	"context"
)

type lines struct {
	lines []line
}

// Line is a line in the IDFM line referential.
type line struct {
	ID            string `json:"id_line"`
	Name          string `json:"name_line"`
	ShortName     string `json:"shortname_line"`
	Network       string `json:"networkname"`
	GroupOfLines  string `json:"shortname_groupoflines"`
	TransportMode string `json:"transportmode"`
	Type          string `json:"type"`
	Status        string `json:"status"`
}

func InitLines(ctx context.Context) (lines, error) {
	cache, err := newCache[line]("lines", "referentiel-des-lignes")
	if err != nil {
		return lines{}, err
	}

	ls, err := cache.load()
	if err != nil {
		return lines{}, err
	}

	if len(ls) == 0 {
		cache.fetch(ctx)
	}
	return lines{lines: ls}, nil
}

func (l line) String() string {
	return ""
}

// Return the line that match the given name
func (l lines) find(name string) (line, bool) {
	for _, li := range l.lines {
		if li.Name == name {
			return li, true
		}
	}
	return line{}, false
}
