package prim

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

func NewLines() lines {
	return lines{}
}

func (l line) String() string {
	return ""
}

func (l lines) find(name string) (line, bool) {
	for _, li := range l.lines {
		if li.Name == name {
			return li, true
		}
	}
	return line{}, false
}
