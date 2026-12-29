package cmd

import (
	"errors"
	"fmt"

	"github.com/MstchCmBck/quai/config"
	"github.com/MstchCmBck/quai/departures"
	"github.com/spf13/cobra"
)

var (
	station   string
	line      string
	direction string
)

var departuresCmd = &cobra.Command{
	Use:   "departures",
	Short: "Show next departures for a station and direction",
	Long:  `Query real-time next departures for a specific departure station and direction in the Île-de-France network.`,
	RunE: func(cmd *cobra.Command, args []string) error {
		if station == "" {
			return fmt.Errorf("station is required. Use --station flag")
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
	departuresCmd.Flags().StringVarP(&station, "station", "s", "", "Departure station name or IDFM MonitoringRef (required)")
	departuresCmd.Flags().StringVarP(&line, "line", "l", "", "Line name or LineRef (optional)")
	departuresCmd.Flags().StringVarP(&direction, "direction", "d", "", "Destination/direction label; legacy line + destination accepted")
	addProviderFlag(departuresCmd)
	_ = departuresCmd.MarkFlagRequired("station")

	rootCmd.AddCommand(departuresCmd)
}
