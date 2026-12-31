package config

import (
	"errors"
	"fmt"

	"github.com/pelletier/go-toml/v2"
)

// TOMLMarshaler serializes configuration data as TOML.
type TOMLMarshaler struct{}

type tomlConfig struct {
	Provider     string                  `toml:"provider,omitempty"`
	Providers    map[string]tomlProvider `toml:"providers,omitempty"`
	Trips        []tomlTrip              `toml:"trips,omitempty"`
	LegacyAPIKey string                  `toml:"api_key,omitempty"`
}

type tomlProvider struct {
	APIKey string `toml:"api_key"`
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

	tomlCfg := tomlConfig{Provider: cfg.Provider}
	if cfg.Providers != nil {
		tomlCfg.Providers = make(map[string]tomlProvider, len(cfg.Providers))
		for name, provider := range cfg.Providers {
			tomlCfg.Providers[name] = tomlProvider(provider)
		}
	}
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

	cfg := &Config{Provider: tomlCfg.Provider}
	if tomlCfg.Providers != nil {
		cfg.Providers = make(map[string]ProviderConfig, len(tomlCfg.Providers))
		for name, provider := range tomlCfg.Providers {
			cfg.Providers[name] = ProviderConfig(provider)
		}
	}
	if tomlCfg.Trips != nil {
		cfg.Trips = make([]Trip, len(tomlCfg.Trips))
		for i, trip := range tomlCfg.Trips {
			cfg.Trips[i] = Trip(trip)
		}
	}

	if tomlCfg.LegacyAPIKey != "" {
		provider := tomlCfg.Provider
		if provider == "" {
			provider = "idfm"
		}
		if _, ok := tomlCfg.Providers[provider]; !ok {
			if cfg.Providers == nil {
				cfg.Providers = make(map[string]ProviderConfig)
			}
			cfg.Providers[provider] = ProviderConfig{APIKey: tomlCfg.LegacyAPIKey}
		}
	}

	return cfg, nil
}
