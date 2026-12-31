package config

// Config is the persisted application configuration.
type Config struct {
	// Provider is the active provider name; empty means the default provider.
	Provider  string
	Providers map[string]ProviderConfig
	Trips     []Trip
}

// ProviderConfig contains the settings for one provider.
type ProviderConfig struct {
	APIKey string
}

// APIKey returns the API key configured for provider.
func (c *Config) APIKey(provider string) string {
	if c == nil {
		return ""
	}
	return c.Providers[provider].APIKey
}

// Trip describes a saved journey identified by an alias, starting station,
// and direction label.
type Trip struct {
	Alias        string
	StartStation string
	Direction    string
}
