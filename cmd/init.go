package cmd

import (
	"fmt"

	"github.com/MstchCmBck/quai/config"
	"github.com/MstchCmBck/quai/departures"
	"github.com/spf13/cobra"
)

var apiKey string

var initCmd = &cobra.Command{
	Use:   "init",
	Short: "Initialize quai configuration and warm the selected provider",
	Long:  `Initialize quai by providing your API key. The key is stored locally in ~/.config/quai/config.toml. The selected provider's station and line referentials are cached below os.UserCacheDir()/quai/<provider>/.`,
	RunE: func(cmd *cobra.Command, args []string) error {
		if apiKey == "" {
			return fmt.Errorf("API key is required. Use --api-key flag")
		}

		store := config.NewFileStore(config.TOMLMarshaler{})
		configPath, err := store.Path()
		if err != nil {
			return fmt.Errorf("failed to resolve config path: %w", err)
		}

		if err := config.NewWithStore(store).SetApi(apiKey); err != nil {
			return fmt.Errorf("failed to store API key: %w", err)
		}

		cfg, err := config.New(config.TOMLMarshaler{}).Load()
		if err != nil {
			return fmt.Errorf("failed to load config: %w", err)
		}

		fmt.Fprintf(cmd.OutOrStdout(), "Successfully initialized quai! Configuration saved to %s\n", configPath)

		p, err := departures.Open(resolveProviderName(cmd, cfg), departures.Settings{APIKey: cfg.APIKey})
		if err != nil {
			return err
		}
		warmup, ok := p.(departures.Warmup)
		if !ok {
			return fmt.Errorf("provider %q does not support warmup", p.Name())
		}
		if err := warmup.Warmup(cmd.Context()); err != nil {
			return err
		}
		fmt.Fprintf(cmd.OutOrStdout(), "Station referential cached\n")
		fmt.Fprintf(cmd.OutOrStdout(), "Line referential cached\n")

		return nil
	},
}

func init() {
	initCmd.Flags().StringVar(&apiKey, "api-key", "", "Île-de-France Mobilités API key")
	addProviderFlag(initCmd)
	_ = initCmd.MarkFlagRequired("api-key")
	rootCmd.AddCommand(initCmd)
}
