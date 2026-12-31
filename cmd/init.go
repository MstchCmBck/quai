package cmd

import (
	"fmt"
	"strings"

	"github.com/MstchCmBck/quai/config"
	"github.com/MstchCmBck/quai/departures"
	"github.com/spf13/cobra"
)

var apiKey string

var initCmd = &cobra.Command{
	Use:   "init <provider>",
	Short: "Initialize quai configuration and warm the selected provider",
	Long:  `Initialize quai by storing your API key for a provider in ~/.config/quai/config.toml and downloading the data that provider needs.`,
	Args: func(cmd *cobra.Command, args []string) error {
		if len(args) == 0 || strings.TrimSpace(args[0]) == "" {
			return config.ErrProviderRequired
		}
		if len(args) > 1 {
			return fmt.Errorf("accepts 1 arg(s), received %d", len(args))
		}
		return nil
	},
	RunE: func(cmd *cobra.Command, args []string) error {
		provider := strings.TrimSpace(args[0])
		if apiKey == "" {
			return fmt.Errorf("API key is required. Use --api-key flag")
		}

		p, err := departures.Open(provider, departures.Settings{APIKey: apiKey})
		if err != nil {
			return err
		}
		warmup, ok := p.(departures.Warmup)
		if !ok {
			return fmt.Errorf("provider %q does not support warmup", p.Name())
		}

		store := config.NewFileStore(config.TOMLMarshaler{})
		configPath, err := store.Path()
		if err != nil {
			return fmt.Errorf("failed to resolve config path: %w", err)
		}

		if err := warmup.Warmup(cmd.Context()); err != nil {
			return err
		}
		if err := config.NewWithStore(store).SetApi(provider, apiKey); err != nil {
			return fmt.Errorf("failed to store API key: %w", err)
		}

		fmt.Fprintf(cmd.OutOrStdout(), "Successfully initialized quai! Configuration saved to %s\n", configPath)
		fmt.Fprintf(cmd.OutOrStdout(), "Station referential cached\n")
		fmt.Fprintf(cmd.OutOrStdout(), "Line referential cached\n")

		return nil
	},
}

func init() {
	initCmd.Flags().StringVar(&apiKey, "api-key", "", "Île-de-France Mobilités API key")
	_ = initCmd.MarkFlagRequired("api-key")
	rootCmd.AddCommand(initCmd)
}
