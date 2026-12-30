package cmd

import (
	"github.com/MstchCmBck/quai/config"
	"github.com/spf13/cobra"
)

// Blank import registers the providers this binary ships with.
import _ "github.com/MstchCmBck/quai/provider/idfm"

const defaultProvider = "idfm"

var providerName string // --provider flag value

// resolveProviderName returns the --provider flag when set, else the
// configured provider, else "idfm".
func resolveProviderName(cmd *cobra.Command, cfg *config.Config) string {
	if cmd.Flags().Changed("provider") && providerName != "" {
		return providerName
	}
	if cfg.Provider != "" {
		return cfg.Provider
	}
	return defaultProvider
}

func addProviderFlag(cmd *cobra.Command) {
	cmd.Flags().StringVarP(
		&providerName,
		"provider",
		"p",
		"",
		`transit data provider (default "idfm")`)
}
