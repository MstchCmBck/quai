// Package config manages quai's user configuration.
package config

import (
	"errors"
	"strings"
)

// QuaiConfig provides high-level configuration loading and saving.
type QuaiConfig struct {
	store Store
}

// New creates a QuaiConfig using marshaler and the default Linux file store.
func New(marshaler Marshaler) *QuaiConfig {
	return &QuaiConfig{store: NewFileStore(marshaler)}
}

// NewWithStore creates a QuaiConfig using a custom storage backend.
func NewWithStore(store Store) *QuaiConfig {
	return &QuaiConfig{store: store}
}

// Load reads the configuration from the configured store.
func (q *QuaiConfig) Load() (*Config, error) {
	if q == nil || q.store == nil {
		return nil, errors.New("config store is not configured")
	}

	return q.store.Load()
}

// Save writes the configuration to the configured store.
func (q *QuaiConfig) Save(cfg *Config) error {
	if q == nil || q.store == nil {
		return errors.New("config store is not configured")
	}

	return q.store.Save(cfg)
}

// GetApi returns the currently persisted API key.
func (q *QuaiConfig) GetApi() (string, error) {
	cfg, err := q.Load()
	if err != nil {
		return "", err
	}

	return cfg.APIKey, nil
}

// GetProvider returns the currently persisted provider name.
func (q *QuaiConfig) GetProvider() (string, error) {
	cfg, err := q.Load()
	if err != nil {
		return "", err
	}

	return cfg.Provider, nil
}

// SetApi updates and immediately persists the API key.
func (q *QuaiConfig) SetApi(apiKey string) error {
	cfg, err := q.Load()
	if err != nil {
		return err
	}

	cfg.APIKey = apiKey
	return q.Save(cfg)
}

// GetTrip returns the trip with the given alias.
func (q *QuaiConfig) GetTrip(alias string) (Trip, error) {
	cfg, err := q.Load()
	if err != nil {
		return Trip{}, err
	}

	for _, trip := range cfg.Trips {
		if trip.Alias == alias {
			return trip, nil
		}
	}

	return Trip{}, ErrTripNotFound
}

// CreateTrip adds a trip and immediately persists the updated configuration.
func (q *QuaiConfig) CreateTrip(trip Trip) error {
	if strings.TrimSpace(trip.Alias) == "" {
		return ErrTripAliasRequired
	}

	cfg, err := q.Load()
	if err != nil {
		return err
	}
	for _, existing := range cfg.Trips {
		if existing.Alias == trip.Alias {
			return ErrDuplicateTrip
		}
	}

	cfg.Trips = append(cfg.Trips, trip)
	return q.Save(cfg)
}
