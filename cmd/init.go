package cmd

import (
	"fmt"

	"github.com/MstchCmBck/quai/config"
	stationref "github.com/MstchCmBck/quai/station"
	"github.com/spf13/cobra"
)

var apiKey string

// fetchStationReferential is replaceable in tests so init never needs a live
// network connection. It fetches both the station and line referentials.
var fetchStationReferential = stationref.FetchAndCache

var initCmd = &cobra.Command{
	Use:   "init",
	Short: "Initialize quai configuration and store API key",
	Long:  `Initialize quai by providing your Île-de-France Mobilités API key. The key is stored locally in ~/.config/quai/config.toml. The station and line referentials are cached below ~/.local/cache/quai/.`,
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

		if err := fetchStationReferential(cmd.Context(), nil); err != nil {
			return fmt.Errorf("configuration saved, but failed to cache station referential and line referential: %w", err)
		}
		cache, err := stationref.NewCache()
		if err != nil {
			return fmt.Errorf("failed to resolve station cache path: %w", err)
		}

		fmt.Fprintf(cmd.OutOrStdout(), "Successfully initialized quai! Configuration saved to %s\n", configPath)
		fmt.Fprintf(cmd.OutOrStdout(), "Station referential cached at %s\n", cache.Path())
		return nil
	},
}

func init() {
	initCmd.Flags().StringVar(&apiKey, "api-key", "", "Île-de-France Mobilités API key")
	_ = initCmd.MarkFlagRequired("api-key")
	rootCmd.AddCommand(initCmd)
}
