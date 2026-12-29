package config

// Config is the persisted application configuration.
type Config struct {
	APIKey string
	// Provider is the provider name; empty means the default provider.
	Provider string
	Trips    []Trip
}

// Trip describes a saved journey identified by an alias, starting station,
// and direction label.
type Trip struct {
	Alias        string
	StartStation string
	Direction    string
}
