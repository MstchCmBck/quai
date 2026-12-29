package departures

import (
	"context"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"sort"
	"strings"
	"sync"
)

var (
	registryMu sync.RWMutex
	registry   = map[string]Factory{}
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

// Register makes a provider available under name. It panics on an empty name,
// a nil factory, or a duplicate registration, like database/sql.
func Register(name string, f Factory) {
	registryMu.Lock()
	defer registryMu.Unlock()

	if name == "" {
		panic("departures: provider name is empty")
	}
	if f == nil {
		panic("departures: Register provider is nil")
	}
	if _, exists := registry[name]; exists {
		panic("departures: Register called twice for provider " + name)
	}
	registry[name] = f
}

// Open resolves name, applies the per-provider cache directory
// (os.UserCacheDir()/quai/<name>) when Settings.CacheDir is empty, then calls
// the factory. The registration key is authoritative; Provider.Name is only
// informative and is used in messages. An unknown name yields ErrUnknownProvider
// listing the available providers.
func Open(name string, s Settings) (Provider, error) {
	registryMu.RLock()
	f, ok := registry[name]
	registryMu.RUnlock()
	if !ok {
		return nil, fmt.Errorf("%w %q (available: %s)", ErrUnknownProvider, name, strings.Join(Names(), ", "))
	}

	if s.CacheDir == "" {
		dir, err := os.UserCacheDir()
		if err != nil {
			return nil, err
		}
		s.CacheDir = filepath.Join(dir, "quai", name)
	}
	return f(s)
}

// Names returns the registered provider names, sorted.
func Names() []string {
	registryMu.RLock()
	names := make([]string, 0, len(registry))
	for name := range registry {
		names = append(names, name)
	}
	registryMu.RUnlock()

	sort.Strings(names)
	return names
}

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
