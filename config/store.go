package config

// Store persists configuration data.
type Store interface {
	Load() (*Config, error)
	Save(*Config) error
}
