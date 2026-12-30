package config

import (
	"errors"
	"fmt"
	"os"
	"path/filepath"
)

const configFileName = "config.toml"

// FileStore persists configuration in a file on Linux.
type FileStore struct {
	codec Marshaler
}

// NewFileStore creates a file store using codec for serialization.
func NewFileStore(codec Marshaler) *FileStore {
	return &FileStore{codec: codec}
}

// Path returns the Linux configuration file path: ~/.config/quai/config.toml.
func (s *FileStore) Path() (string, error) {
	homeDir, err := os.UserHomeDir()
	if err != nil {
		return "", fmt.Errorf("find home directory: %w", err)
	}

	return filepath.Join(homeDir, ".config", "quai", configFileName), nil
}

// Load reads and decodes the configuration. A missing file returns an empty config.
func (s *FileStore) Load() (*Config, error) {
	if s == nil || s.codec == nil {
		return nil, errors.New("config codec is not configured")
	}

	path, err := s.Path()
	if err != nil {
		return nil, err
	}

	contents, err := os.ReadFile(path)
	if errors.Is(err, os.ErrNotExist) {
		return &Config{}, nil
	}
	if err != nil {
		return nil, fmt.Errorf("read config: %w", err)
	}

	cfg, err := s.codec.Unmarshal(contents)
	if err != nil {
		return nil, fmt.Errorf("decode config %q: %w", path, err)
	}

	return cfg, nil
}

// Save encodes and writes the configuration with owner-only permissions.
func (s *FileStore) Save(cfg *Config) error {
	if s == nil || s.codec == nil {
		return errors.New("config codec is not configured")
	}
	if cfg == nil {
		return errors.New("config must not be nil")
	}

	path, err := s.Path()
	if err != nil {
		return err
	}

	dir := filepath.Dir(path)
	if err := os.MkdirAll(dir, 0o700); err != nil {
		return fmt.Errorf("create config directory: %w", err)
	}
	if err := os.Chmod(dir, 0o700); err != nil {
		return fmt.Errorf("set config directory permissions: %w", err)
	}

	contents, err := s.codec.Marshal(cfg)
	if err != nil {
		return fmt.Errorf("encode config: %w", err)
	}
	tmp, err := os.CreateTemp(dir, ".config-*.tmp")
	if err != nil {
		return fmt.Errorf("create temporary config: %w", err)
	}
	tmpPath := tmp.Name()
	defer func() {
		_ = os.Remove(tmpPath)
	}()

	if err := tmp.Chmod(0o600); err != nil {
		_ = tmp.Close()
		return fmt.Errorf("set config file permissions: %w", err)
	}
	if _, err := tmp.Write(contents); err != nil {
		_ = tmp.Close()
		return fmt.Errorf("write config: %w", err)
	}
	if err := tmp.Close(); err != nil {
		return fmt.Errorf("close config: %w", err)
	}
	if err := os.Rename(tmpPath, path); err != nil {
		return fmt.Errorf("replace config: %w", err)
	}

	return nil
}
