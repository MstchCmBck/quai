package cmd

import "github.com/MstchCmBck/quai/config"

// Blank import registers the providers this binary ships with.
import _ "github.com/MstchCmBck/quai/provider/idfm"

const defaultProvider = "idfm"

// resolveProviderName returns the configured provider, else "idfm".
func resolveProviderName(cfg *config.Config) string {
	if cfg.Provider != "" {
		return cfg.Provider
	}
	return defaultProvider
}
