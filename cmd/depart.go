package cmd

import (
	"errors"
	"fmt"
	"strings"

	"github.com/MstchCmBck/quai/config"
	"github.com/MstchCmBck/quai/departures"
	"github.com/spf13/cobra"
)

var departCmd = &cobra.Command{
	Use:   "depart <station>",
	Short: "Show next departures for a station",
	Long:  `Query real-time next departures for a station in the Île-de-France network.`,
	Args:  cobra.ExactArgs(1),
	RunE: func(cmd *cobra.Command, args []string) error {
		station := args[0]
		if strings.TrimSpace(station) == "" {
			return fmt.Errorf("station cannot be empty")
		}

		cfg, err := config.New(config.TOMLMarshaler{}).Load()
		if err != nil {
			return fmt.Errorf("failed to load API key: %w", err)
		}
		provider := resolveProviderName(cfg)
		p, err := departures.Open(
			provider,
			departures.Settings{APIKey: cfg.APIKey(provider)})
		if err != nil {
			if errors.Is(err, departures.ErrMissingAPIKey) {
				return fmt.Errorf("API key is not configured. Run 'quai init %s --api-key YOUR_API_KEY' first", provider)
			}
			return err
		}
		board, err := departures.Fetch(cmd.Context(), p, station)
		if err != nil {
			return err
		}

		fmt.Fprint(cmd.OutOrStdout(), board.String())
		return nil
	},
}

func init() {
	rootCmd.AddCommand(departCmd)
}
