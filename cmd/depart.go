package cmd

import (
	"errors"
	"fmt"

	"github.com/MstchCmBck/quai/config"
	"github.com/MstchCmBck/quai/departures"
	"github.com/spf13/cobra"
)

var departCmd = &cobra.Command{
	Use:   "depart <station>",
	Short: "Show next departures for a station and direction",
	Long:  `Query real-time next departures for a specific departure station and direction in the Île-de-France network.`,
	RunE: func(cmd *cobra.Command, args []string) error {
		if len(args) == 0 {
			return fmt.Errorf("station cannot be empty")
		}
		station := args[0]
		if station == "" {
			return fmt.Errorf("station cannot be empty")
		}

		cfg, err := config.New(config.TOMLMarshaler{}).Load()
		if err != nil {
			return fmt.Errorf("failed to load API key: %w", err)
		}
		p, err := departures.Open(resolveProviderName(cmd, cfg), departures.Settings{APIKey: cfg.APIKey})
		if err != nil {
			if errors.Is(err, departures.ErrMissingAPIKey) {
				return fmt.Errorf("API key is not configured. Run 'quai init --api-key YOUR_API_KEY' first")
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
	addProviderFlag(departCmd)

	rootCmd.AddCommand(departCmd)
}
