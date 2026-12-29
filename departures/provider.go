package departures

import (
	"context"
	"errors"
)

var (
	// ErrStationNotFound reports that no station matches the requested name.
	ErrStationNotFound = errors.New("station not found")
	// ErrMissingAPIKey reports that provider credentials are not configured.
	ErrMissingAPIKey = errors.New("provider credentials are not configured")
	// ErrUnknownProvider reports a request for an unregistered provider.
	// (used by the provider registry)
	ErrUnknownProvider = errors.New("unknown provider")
)

// Settings contains the configuration needed to construct a provider.
type Settings struct {
	CacheDir string
	APIKey   string
}

// Factory constructs a Provider from its settings.
type Factory func(Settings) (Provider, error)

// StationFinder resolves a station by name.
type StationFinder interface {
	FindStation(ctx context.Context, name string) (Station, error)
}

// DepartureLister collects the departures for a station.
type DepartureLister interface {
	Departures(ctx context.Context, station Station) ([]Departure, error)
}

// Provider combines station lookup and departure listing with a provider name.
type Provider interface {
	StationFinder
	DepartureLister
	Name() string
}

// Warmup initializes the referentials needed by a provider.
type Warmup interface {
	Warmup(ctx context.Context) error
}
