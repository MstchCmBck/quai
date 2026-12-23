package cmd

import (
	"fmt"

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

		fmt.Printf("Fetching next departures for station: %q", station)
		if direction != "" {
			fmt.Printf(" towards direction: %q", direction)
		}
		fmt.Println()

		// TODO: integrate IDFM API client and station resolver in subsequent PRs / modules
		fmt.Println("No departures data available yet (API client integration pending).")
		return nil
	},
}

func init() {
	departuresCmd.Flags().StringVarP(&station, "station", "s", "", "Departure station name or ID (required)")
	departuresCmd.Flags().StringVarP(&direction, "direction", "d", "", "Target direction (optional)")
	_ = departuresCmd.MarkFlagRequired("station")

	rootCmd.AddCommand(departuresCmd)
}
