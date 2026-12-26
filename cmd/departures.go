package cmd

import (
	"errors"
	"fmt"
	"os"
	"strings"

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

		resolution, err := resolveDeparture(station, direction)
		if err != nil {
			return err
		}

		fmt.Fprintf(cmd.OutOrStdout(), "Resolved station %q to %s\n", station, resolution.stationID)
		fmt.Fprintf(cmd.OutOrStdout(), "Fetching next departures for station: %q", station)
		if resolution.lineRef != "" {
			fmt.Fprintf(cmd.OutOrStdout(), " for line: %q", resolution.lineRef)
			if resolution.destination != "" {
				fmt.Fprintf(cmd.OutOrStdout(), " towards direction: %q", resolution.destination)
			}
		} else if direction != "" {
			fmt.Fprintf(cmd.OutOrStdout(), " towards direction: %q", direction)
		}
		fmt.Fprintln(cmd.OutOrStdout())

		// TODO: use storedAPIKey with the IDFM API client.
		fmt.Fprintln(cmd.OutOrStdout(), "No departures data available yet (API client integration pending).")
		return nil
	},
}

type departureResolution struct {
	stationID   string
	lineRef     string
	destination string
}

func resolveDeparture(value, direction string) (departureResolution, error) {
	resolution := departureResolution{}
	linePart, destination := stationref.ParseDirection(direction)

	var stations []stationref.Station
	stationsLoaded := false
	isPRIM := strings.HasPrefix(value, "STIF:StopPoint:Q:")
	if !isPRIM {
		loaded, err := loadStationReferential()
		if err != nil {
			return resolution, err
		}
		stations = loaded
		stationsLoaded = true
	} else if direction != "" {
		// A PRIM ID can be used without a station cache, but the cache still
		// provides useful line context for ambiguous short line names.
		if loaded, err := loadStationReferential(); err == nil {
			stations = loaded
			stationsLoaded = true
		}
	}

	if direction != "" {
		if canonical, ok := stationref.ParseLineRef(linePart); ok {
			resolution.lineRef = canonical
			resolution.destination = destination
		} else if strings.HasPrefix(linePart, "STIF:Line::") || strings.HasPrefix(linePart, "IDFM:") {
			return resolution, fmt.Errorf("invalid line reference %q", linePart)
		} else {
			lineLike := isLineLikeDirection(linePart)
			lines, linesErr := loadLineReferential()
			if linesErr == nil {
				var canonical string
				var err error
				if stationsLoaded {
					canonical, err = stationref.ResolveLineRefForStation(lines, stations, value, linePart)
				} else {
					canonical, err = stationref.ResolveLineRef(lines, linePart)
				}
				if err == nil {
					resolution.lineRef = canonical
					resolution.destination = destination
				} else if !errors.Is(err, stationref.ErrLineNotFound) || lineLike {
					return resolution, fmt.Errorf("failed to resolve direction: %w", err)
				}
			} else if lineLike {
				return resolution, linesErr
			}
		}
	}

	if isPRIM {
		resolution.stationID = value
		return resolution, nil
	}
	if !stationsLoaded {
		loaded, err := loadStationReferential()
		if err != nil {
			return resolution, err
		}
		stations = loaded
	}

	if resolution.lineRef != "" {
		resolved, err := stationref.ResolveStationNameForLine(stations, value, resolution.lineRef)
		if err != nil {
			return resolution, fmt.Errorf("failed to resolve station: %w", err)
		}
		resolution.stationID = resolved
		return resolution, nil
	}

	resolved, err := stationref.ResolveStationName(stations, value)
	if err != nil {
		return resolution, fmt.Errorf("failed to resolve station: %w", err)
	}
	resolution.stationID = resolved
	return resolution, nil
}

func loadStationReferential() ([]stationref.Station, error) {
	cache, err := stationref.NewCache()
	if err != nil {
		return nil, fmt.Errorf("failed to resolve station cache path: %w", err)
	}
	stations, err := cache.Load()
	if err != nil {
		if errors.Is(err, os.ErrNotExist) {
			return nil, fmt.Errorf("station referential is not cached; run 'quai init --api-key YOUR_API_KEY' first")
		}
		return nil, fmt.Errorf("failed to load station referential: %w", err)
	}
	return stations, nil
}

func loadLineReferential() ([]stationref.Line, error) {
	cache, err := stationref.NewLineCache()
	if err != nil {
		return nil, fmt.Errorf("failed to resolve line cache path: %w", err)
	}
	lines, err := cache.Load()
	if err != nil {
		if errors.Is(err, os.ErrNotExist) {
			return nil, fmt.Errorf("line referential is not cached; run 'quai init --api-key YOUR_API_KEY' first")
		}
		return nil, fmt.Errorf("failed to load line referential: %w", err)
	}
	return lines, nil
}

func isLineLikeDirection(value string) bool {
	linePart, _ := stationref.ParseDirection(value)
	if linePart != strings.TrimSpace(value) {
		return true
	}
	lower := strings.ToLower(linePart)
	for _, token := range []string{"rer", "metro", "métro", "tram", "bus", "ligne", "train", "transilien", "ter"} {
		if strings.Contains(lower, token) {
			return true
		}
	}
	return false
}

func resolveDepartureStation(value, lineRef string) (string, error) {
	resolution, err := resolveDeparture(value, lineRef)
	if err != nil {
		return "", err
	}
	return resolution.stationID, nil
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
	departuresCmd.Flags().StringVarP(&station, "station", "s", "", "Departure station name or PRIM Stop Point ID (required)")
	departuresCmd.Flags().StringVarP(&direction, "direction", "d", "", "Target direction, line name, or LineRef (optional)")
	_ = departuresCmd.MarkFlagRequired("station")
	_ = departuresCmd.RegisterFlagCompletionFunc("station", completeStationNames)
	_ = departuresCmd.RegisterFlagCompletionFunc("direction", completeStationNames)

	rootCmd.AddCommand(departuresCmd)
}
