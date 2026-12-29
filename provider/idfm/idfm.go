// Package idfm implements departures.Provider for Île-de-France Mobilités:
// the PRIM stop-monitoring API plus the explore/v2.1 reference datasets.
package idfm

import (
	"context"
	"net/http"
	"os"
	"path/filepath"
	"time"

	"github.com/MstchCmBck/quai/departures"
)

const providerName = "idfm"

func init() { departures.Register(providerName, New) }

type provider struct {
	dir      string // cache directory (already provider-namespaced when supplied)
	apiKey   string
	client   *http.Client // seam: tests substitute client.Transport
	stations []stationJSON
	lines    []lineJSON
	warm     bool // referentials loaded successfully
}

// New constructs the IDFM provider.
func New(s departures.Settings) (departures.Provider, error) {
	if s.CacheDir == "" {
		// Open normally supplies the namespaced dir; keep the fallback for direct construction.
		d, err := os.UserCacheDir()
		if err != nil {
			return nil, err
		}
		s.CacheDir = filepath.Join(d, "quai", providerName)
	}
	// The provider owns its credential requirement; Open and the CLI do not.
	if s.APIKey == "" {
		return nil, departures.ErrMissingAPIKey
	}

	return &provider{
		dir:    s.CacheDir,
		apiKey: s.APIKey,
		client: &http.Client{Timeout: 30 * time.Second},
	}, nil
}

func (*provider) Name() string { return providerName }

var (
	_ departures.Provider = (*provider)(nil)
	_ departures.Warmup   = (*provider)(nil)
)

// Warmup loads the station and line referentials (cache first, then network).
func (p *provider) Warmup(ctx context.Context) error { return p.ensureReferentials(ctx) }

// ensureReferentials is memoised on success only, so an error is retried.
func (p *provider) ensureReferentials(ctx context.Context) error {
	if p.warm {
		return nil
	}
	if err := p.warmupStations(ctx); err != nil {
		return err
	}
	if err := p.warmupLines(ctx); err != nil {
		return err
	}
	p.warm = true
	return nil
}

// stationNotFoundError reports a station name that matched no referential entry.
// The message is the long-standing user-facing text; Unwrap exposes
// departures.ErrStationNotFound so callers can use errors.Is.
type stationNotFoundError struct{ name string }

func (e stationNotFoundError) Error() string { return "No stations exist with the name " + e.name }
func (e stationNotFoundError) Unwrap() error { return departures.ErrStationNotFound }

// FindStation is an exact, case-sensitive match on the station name.
func (p *provider) FindStation(ctx context.Context, name string) (departures.Station, error) {
	if err := p.ensureReferentials(ctx); err != nil {
		return departures.Station{}, err
	}
	station, found := p.findStation(name)
	if !found {
		return departures.Station{}, stationNotFoundError{name: name}
	}
	return station, nil
}

// Departures returns the departures for every line of the station, one
// sequential PRIM request per line, fail-fast on the first error.
func (p *provider) Departures(ctx context.Context, st departures.Station) ([]departures.Departure, error) {
	if p.apiKey == "" {
		return nil, departures.ErrMissingAPIKey
	}
	if err := p.ensureReferentials(ctx); err != nil {
		return nil, err
	}

	var departs []departures.Departure
	for _, line := range st.Lines {
		d, err := p.stopMonitoring(ctx, wrapStopArea(st.ID), wrapLineRef(line.ID))
		if err != nil {
			return nil, err
		}
		for i := range d {
			d[i].Line = line
		}
		departs = append(departs, d...)
	}
	return departs, nil
}
