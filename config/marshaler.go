package config

// Marshaler serializes and deserializes configuration data.
type Marshaler interface {
	Marshal(*Config) ([]byte, error)
	Unmarshal([]byte) (*Config, error)
}
