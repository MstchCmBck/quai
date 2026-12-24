package cmd

import (
	"errors"
	"fmt"
	"os"

	"github.com/MstchCmBck/quai/config"
	stationref "github.com/MstchCmBck/quai/station"
	"github.com/spf13/cobra"
)

var (
	station   string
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

		fmt.Fprintf(cmd.OutOrStdout(), "Fetching next departures for station: %q", station)
		if direction != "" {
			fmt.Fprintf(cmd.OutOrStdout(), " towards direction: %q", direction)
		}
		fmt.Fprintln(cmd.OutOrStdout())

		// TODO: use storedAPIKey with the IDFM API client and station resolver.
		fmt.Fprintln(cmd.OutOrStdout(), "No departures data available yet (API client integration pending).")
		return nil
	},
}

func completeStationNames(_ *cobra.Command, _ []string, toComplete string) ([]string, cobra.ShellCompDirective) {
	cache, err := stationref.NewCache()
	if err != nil {
		return nil, cobra.ShellCompDirectiveError
	}
	stations, err := cache.Load()
	if err != nil {
		if errors.Is(err, os.ErrNotExist) {
			return nil, cobra.ShellCompDirectiveNoFileComp
		}
		return nil, cobra.ShellCompDirectiveError
	}
	return stationref.Completions(stations, toComplete), cobra.ShellCompDirectiveNoFileComp
}

func init() {
	departuresCmd.Flags().StringVarP(&station, "station", "s", "", "Departure station name or ID (required)")
	departuresCmd.Flags().StringVarP(&direction, "direction", "d", "", "Target direction (optional)")
	_ = departuresCmd.MarkFlagRequired("station")
	_ = departuresCmd.RegisterFlagCompletionFunc("station", completeStationNames)
	_ = departuresCmd.RegisterFlagCompletionFunc("direction", completeStationNames)

	rootCmd.AddCommand(departuresCmd)
}
