package config

import (
	"errors"
	"fmt"

	"github.com/pelletier/go-toml/v2"
)

// TOMLMarshaler serializes configuration data as TOML.
type TOMLMarshaler struct{}

type tomlConfig struct {
	APIKey   string     `toml:"api_key"`
	Provider string     `toml:"provider,omitempty"`
	Trips    []tomlTrip `toml:"trips"`
}

type tomlTrip struct {
	Alias        string `toml:"alias"`
	StartStation string `toml:"start_station"`
	Direction    string `toml:"direction"`
}

// Marshal encodes cfg as TOML.
func (TOMLMarshaler) Marshal(cfg *Config) ([]byte, error) {
	if cfg == nil {
		return nil, errors.New("config must not be nil")
	}

	tomlCfg := tomlConfig{APIKey: cfg.APIKey, Provider: cfg.Provider}
	if cfg.Trips != nil {
		tomlCfg.Trips = make([]tomlTrip, len(cfg.Trips))
		for i, trip := range cfg.Trips {
			tomlCfg.Trips[i] = tomlTrip(trip)
		}
	}

	contents, err := toml.Marshal(tomlCfg)
	if err != nil {
		return nil, fmt.Errorf("encode TOML config: %w", err)
	}

	return contents, nil
}

// Unmarshal decodes TOML configuration data.
func (TOMLMarshaler) Unmarshal(contents []byte) (*Config, error) {
	var tomlCfg tomlConfig
	if err := toml.Unmarshal(contents, &tomlCfg); err != nil {
		return nil, fmt.Errorf("decode TOML config: %w", err)
	}

	cfg := &Config{APIKey: tomlCfg.APIKey, Provider: tomlCfg.Provider}
	if tomlCfg.Trips != nil {
		cfg.Trips = make([]Trip, len(tomlCfg.Trips))
		for i, trip := range tomlCfg.Trips {
			cfg.Trips[i] = Trip(trip)
		}
	}

	return cfg, nil
}
