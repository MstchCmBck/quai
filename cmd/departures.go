package cmd

import (
	"fmt"

	"github.com/MstchCmBck/quai/config"
	"github.com/MstchCmBck/quai/departures"
	"github.com/MstchCmBck/quai/provider/idfm"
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

		storedAPIKey, err := config.New(config.TOMLMarshaler{}).GetApi()
		if err != nil {
			return fmt.Errorf("failed to load API key: %w", err)
		}
		if storedAPIKey == "" {
			return fmt.Errorf("API key is not configured. Run 'quai init --api-key YOUR_API_KEY' first")
		}

		provider, err := idfm.New(departures.Settings{APIKey: storedAPIKey})
		if err != nil {
			return err
		}
		board, err := departures.Fetch(cmd.Context(), provider, station)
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
	_ = departuresCmd.MarkFlagRequired("station")

	rootCmd.AddCommand(departuresCmd)
}
