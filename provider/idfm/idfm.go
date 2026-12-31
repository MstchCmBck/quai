// Package idfm implements departures.Provider for Île-de-France Mobilités:
// the PRIM stop-monitoring API plus the explore/v2.1 reference datasets.
package idfm

import (
	"context"
	"net/http"
	"os"
	"path/filepath"
	"time"

	"github.com/MstchCmBck/quai/cache"
	"github.com/MstchCmBck/quai/departures"
)

const providerName = "idfm"

func init() { departures.Register(providerName, New) }

type provider struct {
	dir    string // cache directory (already provider-namespaced when supplied)
	apiKey string
	client *http.Client // seam: tests substitute client.Transport
	arrets []arretJSON
	lines  []lineJSON
	warm   bool // referentials loaded successfully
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
	stations, err := p.warmupStations(ctx)
	if err != nil {
		return err
	}
	lines, linesErr := p.warmupLines(ctx)

	entries := make([]cache.Entry, 0, 2)
	if stations != nil {
		entries = append(entries, cache.Entry{Name: "stations", Content: stations})
	}
	if lines != nil {
		entries = append(entries, cache.Entry{Name: "lines", Content: lines})
	}
	if len(entries) != 0 {
		// Commit fetched stations even when lines fail, preserving the previous
		// write order; a retry carries them into the generation with lines.
		if err := cache.Commit(p.dir, entries...); err != nil {
			return err
		}
	}
	if linesErr != nil {
		return linesErr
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

// Departures returns the departures for every line of the station using a
// single PRIM stop-monitoring request.
func (p *provider) Departures(ctx context.Context, st departures.Station) ([]departures.Departure, error) {
	if p.apiKey == "" {
		return nil, departures.ErrMissingAPIKey
	}
	if err := p.ensureReferentials(ctx); err != nil {
		return nil, err
	}
	return p.stopMonitoring(ctx, wrapStopArea(st.ID))
}
