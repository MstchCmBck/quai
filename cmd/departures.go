package cmd

import (
	"context"
	"errors"
	"fmt"
	"io"
	"os"
	"slices"
	"sort"
	"strings"
	"time"

	"github.com/MstchCmBck/quai/config"
	"github.com/MstchCmBck/quai/idfm"
	"github.com/MstchCmBck/quai/prim"
	stationref "github.com/MstchCmBck/quai/station"
	"github.com/spf13/cobra"
)

var (
	station   string
	line      string
	direction string
)

// stopPointResolver is the live PRIM operation used when cached candidates
// need direction-based disambiguation. The factory is replaceable in tests.
type stopPointResolver interface {
	ResolveStopPoint(ctx context.Context, monitoringRefs []string, lineRef, destination string, candidateIDs []string) (string, error)
}

var newPRIMResolver = func(apiKey string) stopPointResolver {
	return prim.NewClient(apiKey)
}

// fetchDepartures is replaceable in tests so command tests never need a live
// IDFM connection. An empty lineRef leaves the API request unfiltered by line.
var fetchDepartures = func(ctx context.Context, apiKey, monitoringRef, lineRef string) ([]idfm.Departure, error) {
	client := idfm.NewClient(apiKey)
	if lineRef != "" {
		return client.GetDepartures(ctx, monitoringRef, lineRef)
	}
	return client.GetDepartures(ctx, monitoringRef)
}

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

		resolution, err := resolveDepartureWithOptions(cmd.Context(), station, direction, line, storedAPIKey)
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

		departures, err := fetchDepartures(cmd.Context(), storedAPIKey, resolution.stationID, resolution.lineRef)
		if err != nil {
			return fmt.Errorf("failed to fetch departures: %w", err)
		}

		// An explicit line makes direction a literal destination. Without an
		// explicit line, a resolved line means direction used the legacy
		// line + destination syntax; otherwise it is an ordinary direction label.
		directionFilter := direction
		if strings.TrimSpace(line) != "" || resolution.lineRef != "" {
			directionFilter = resolution.destination
		}
		if strings.TrimSpace(directionFilter) != "" {
			departures = filterDeparturesByDirection(departures, directionFilter)
		}
		if err := writeDepartures(cmd.OutOrStdout(), departures); err != nil {
			return fmt.Errorf("write departures: %w", err)
		}
		return nil
	},
}

type departureResolution struct {
	stationID   string
	lineRef     string
	destination string
}

// resolveDeparture retains the legacy direction-only entry point used by the
// existing station resolver tests and callers.
func resolveDeparture(value, direction string) (departureResolution, error) {
	return resolveDepartureWithOptions(context.Background(), value, direction, "", "")
}

// resolveDepartureWithOptions resolves a departure station. When lineValue is
// non-empty, it is the explicit line and direction is the literal destination;
// otherwise direction retains the legacy combined line/destination syntax.
func resolveDepartureWithOptions(ctx context.Context, value, direction, lineValue, apiKey string) (departureResolution, error) {
	if ctx == nil {
		ctx = context.Background()
	}
	resolution := departureResolution{}
	explicitLine := strings.TrimSpace(lineValue) != ""
	linePart, destination := stationref.ParseDirection(direction)
	if explicitLine {
		linePart = strings.TrimSpace(lineValue)
		destination = strings.TrimSpace(direction)
	}

	var stations []stationref.Station
	stationsLoaded := false
	isMonitoringRef := strings.HasPrefix(value, "STIF:StopPoint:Q:") || strings.HasPrefix(value, "STIF:StopArea:SP:")
	if !isMonitoringRef {
		loaded, err := loadStationReferential()
		if err != nil {
			return resolution, err
		}
		stations = loaded
		stationsLoaded = true
	} else if direction != "" || explicitLine {
		// A monitoring ref can be used without a station cache, but the cache
		// still provides useful line context for ambiguous short line names.
		// Only a missing cache is optional; other cache errors are propagated.
		loaded, err := loadStationReferential()
		if err == nil {
			stations = loaded
			stationsLoaded = true
		} else if !errors.Is(err, os.ErrNotExist) {
			return resolution, err
		}
	}

	if linePart != "" {
		if canonical, ok := stationref.ParseLineRef(linePart); ok {
			resolution.lineRef = canonical
			resolution.destination = destination
		} else if strings.HasPrefix(strings.ToUpper(linePart), "STIF:LINE::") || strings.HasPrefix(strings.ToUpper(linePart), "IDFM:") {
			return resolution, fmt.Errorf("invalid line reference %q", linePart)
		} else {
			lineLike := explicitLine || isLineLikeDirection(linePart)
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
				} else if explicitLine || !errors.Is(err, stationref.ErrLineNotFound) || lineLike {
					if explicitLine {
						return resolution, fmt.Errorf("failed to resolve line: %w", err)
					}
					return resolution, fmt.Errorf("failed to resolve direction: %w", err)
				}
			} else if explicitLine || lineLike {
				if explicitLine {
					return resolution, fmt.Errorf("failed to resolve line: %w", linesErr)
				}
				return resolution, linesErr
			} else if !errors.Is(linesErr, os.ErrNotExist) {
				return resolution, linesErr
			}
		}
	}

	if isMonitoringRef {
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
		candidates, err := stationref.StationCandidatesForLine(stations, value, resolution.lineRef)
		if err != nil {
			return resolution, fmt.Errorf("failed to resolve station: %w", err)
		}
		if len(candidates) == 1 {
			resolution.stationID = candidates[0].StopPointID()
			return resolution, nil
		}
		if sharedStopArea := sharedStopAreaForCandidates(candidates); sharedStopArea != "" {
			resolution.stationID = sharedStopArea
			return resolution, nil
		}

		candidateIDs := stopPointCandidateIDs(candidates)
		if resolution.destination == "" {
			return resolution, fmt.Errorf("line %q: station %q is ambiguous; matching Stop Point IDs: %s", resolution.lineRef, value, strings.Join(candidateIDs, ", "))
		}

		resolver := newPRIMResolver(apiKey)
		if resolver == nil {
			return resolution, fmt.Errorf("PRIM StopPoint resolver is not configured")
		}
		resolved, err := resolver.ResolveStopPoint(ctx, monitoringRefsForCandidates(candidates), resolution.lineRef, resolution.destination, candidateIDs)
		if err != nil {
			return resolution, fmt.Errorf("failed to resolve StopPoint for line %q and destination %q: %w", resolution.lineRef, resolution.destination, err)
		}
		if resolved == "" {
			return resolution, fmt.Errorf("PRIM StopPoint resolver returned an empty StopPoint")
		}
		validCandidate := slices.Contains(candidateIDs, resolved)
		if !validCandidate {
			return resolution, fmt.Errorf("PRIM StopPoint resolver returned unexpected StopPoint %q", resolved)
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

// filterDeparturesByDirection matches the human-readable direction or
// destination labels returned by SIRI. A direction label is not a LineRef.
func filterDeparturesByDirection(departures []idfm.Departure, direction string) []idfm.Departure {
	wanted := strings.ToLower(strings.TrimSpace(direction))
	if wanted == "" {
		return departures
	}

	filtered := make([]idfm.Departure, 0)
	for _, departure := range departures {
		if strings.Contains(strings.ToLower(departure.Direction), wanted) ||
			strings.Contains(strings.ToLower(departure.Destination), wanted) {
			filtered = append(filtered, departure)
		}
	}
	return filtered
}

func writeDepartures(w io.Writer, departures []idfm.Departure) error {
	if len(departures) == 0 {
		_, err := fmt.Fprintln(w, "No departures found.")
		return err
	}

	for _, departure := range departures {
		line := departure.LineName
		if line == "" {
			line = departure.LineRef
		}
		if line == "" {
			line = "Unknown line"
		}

		destination := departure.Destination
		if destination == "" {
			destination = departure.Direction
		}
		if destination != "" {
			line += " → " + destination
		}
		if departure.Direction != "" && departure.Destination != "" {
			line += " (" + departure.Direction + ")"
		}
		if departureTime := nextDepartureTime(departure); !departureTime.IsZero() {
			line += " — " + departureTime.Format(time.RFC3339)
		}
		if departure.DeparturePlatform != "" {
			line += " — platform " + departure.DeparturePlatform
		}
		if departure.DepartureStatus != "" {
			line += " — " + departure.DepartureStatus
		}
		if _, err := fmt.Fprintln(w, line); err != nil {
			return err
		}
	}
	return nil
}

// nextDepartureTime follows the IDFM fallback order: expected departure,
// expected arrival, aimed departure, then aimed arrival.
func nextDepartureTime(departure idfm.Departure) time.Time {
	for _, value := range []time.Time{
		departure.ExpectedDeparture,
		departure.ExpectedArrival,
		departure.AimedDeparture,
		departure.AimedArrival,
	} {
		if !value.IsZero() {
			return value
		}
	}
	return time.Time{}
}

// cacheNotExistError preserves the user-facing missing-cache message while
// retaining os.ErrNotExist for callers that optionally ignore a missing cache.
type cacheNotExistError struct {
	message string
	cause   error
}

func (e *cacheNotExistError) Error() string { return e.message }
func (e *cacheNotExistError) Unwrap() error { return e.cause }

func loadStationReferential() ([]stationref.Station, error) {
	cache, err := stationref.NewCache()
	if err != nil {
		return nil, fmt.Errorf("failed to resolve station cache path: %w", err)
	}
	stations, err := cache.Load()
	if err != nil {
		if errors.Is(err, os.ErrNotExist) {
			return nil, &cacheNotExistError{
				message: "station referential is not cached; run 'quai init --api-key YOUR_API_KEY' first",
				cause:   err,
			}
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
			return nil, &cacheNotExistError{
				message: "line referential is not cached; run 'quai init --api-key YOUR_API_KEY' first",
				cause:   err,
			}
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
	if linePart == "" {
		return false
	}
	// Bare short line names such as D or 12 are not ordinary direction labels.
	if len(linePart) <= 2 {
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

func stopPointCandidateIDs(candidates []stationref.Station) []string {
	seen := make(map[string]struct{}, len(candidates))
	ids := make([]string, 0, len(candidates))
	for _, candidate := range candidates {
		id := candidate.StopPointID()
		if _, ok := seen[id]; ok {
			continue
		}
		seen[id] = struct{}{}
		ids = append(ids, id)
	}
	sort.Strings(ids)
	return ids
}

// sharedStopAreaForCandidates returns the common StopArea only when every
// candidate has a non-empty ZoneID that normalizes to the same monitoring ref.
func sharedStopAreaForCandidates(candidates []stationref.Station) string {
	const stopAreaPrefix = "STIF:StopArea:SP:"

	var shared string
	for _, candidate := range candidates {
		zoneID := strings.TrimSpace(candidate.ZoneID)
		if zoneID == "" {
			return ""
		}
		if strings.HasPrefix(zoneID, stopAreaPrefix) {
			zoneID = strings.TrimPrefix(zoneID, stopAreaPrefix)
		} else if strings.HasPrefix(zoneID, "STIF:StopArea:") {
			return ""
		}
		zoneID = strings.Trim(zoneID, ":")
		if zoneID == "" {
			return ""
		}

		ref := stopAreaPrefix + zoneID + ":"
		if shared == "" {
			shared = ref
		} else if shared != ref {
			return ""
		}
	}
	return shared
}

func monitoringRefsForCandidates(candidates []stationref.Station) []string {
	seen := make(map[string]struct{}, len(candidates))
	refs := make([]string, 0, len(candidates))
	for _, candidate := range candidates {
		ref := candidate.StopPointID()
		if zoneID := strings.TrimSpace(candidate.ZoneID); zoneID != "" {
			if strings.HasPrefix(zoneID, "STIF:StopArea:") {
				ref = zoneID
				if !strings.HasSuffix(ref, ":") {
					ref += ":"
				}
			} else {
				ref = "STIF:StopArea:SP:" + strings.Trim(zoneID, ":") + ":"
			}
		}
		if _, ok := seen[ref]; ok {
			continue
		}
		seen[ref] = struct{}{}
		refs = append(refs, ref)
	}
	sort.Strings(refs)
	return refs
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
	departuresCmd.Flags().StringVarP(&station, "station", "s", "", "Departure station name or IDFM MonitoringRef (required)")
	departuresCmd.Flags().StringVarP(&line, "line", "l", "", "Line name or LineRef (optional)")
	departuresCmd.Flags().StringVarP(&direction, "direction", "d", "", "Destination/direction label; legacy line + destination accepted")
	_ = departuresCmd.MarkFlagRequired("station")
	_ = departuresCmd.RegisterFlagCompletionFunc("station", completeStationNames)
	_ = departuresCmd.RegisterFlagCompletionFunc("direction", completeStationNames)

	rootCmd.AddCommand(departuresCmd)
}
