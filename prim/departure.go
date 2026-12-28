package prim

import (
	"context"
	"errors"
	"net/http"
	"net/url"
	"strings"
	"time"

	"github.com/MstchCmBck/quai/config"
)

// Represents a single train stop/departure at a station on a given line.
type departure struct {
	line                  line
	destination           string
	platform              string
	status                string
	vehiculeFeature       string
	aimedArrivalTime      time.Time
	aimedDepartureTime    time.Time
	expectedArrivalTime   time.Time
	expectedDepartureTime time.Time
}

// Get all the departures for each line of the given station
func getAllDepartures(station station, ctx context.Context) ([]departure, error) {
	var departs []departure
	for _, line := range station.lines {
		d, err := getRequest(station.id, line.id)
		if err != nil {
			return nil, err
		}
		departs = append(departs, d...)
	}
	return nil, nil
}

// Retrieve the []departure from a GET REST request
func getRequest(stopAreaRef, lineRef string, ctx context.Context) ([]departure, error) {
	endpoint, err := url.JoinPath(
		"https://prim.iledefrance-mobilites.fr/marketplace",
		"stopMonitoring")
	if err != nil {
		return nil, err
	}

	parsed, err := url.Parse(endpoint)
	if err != nil {
		return nil, err
	}

	query := parsed.Query()
	query.Set("MonitoringRef", stopAreaRef)
	query.Set("LineRef", lineRef)
	parsed.RawQuery = query.Encode()

	req, err := http.NewRequestWithContext(
		ctx,
		http.MethodGet,
		parsed.String(),
		nil)

	config := config.New(config.TOMLMarshaler{})
	apiKey, err := config.GetApi()
	if err != nil {
		return nil, err
	}

	req.Header.Set("apiKey", apiKey)
	req.Header.Set("Accept", "application/json")

	client := http.Client{Timeout: 30 * time.Second}

	response, err := client.Do(req)
	if err != nil {
		return nil, err
	}
	defer response.Body.Close()
	if response.StatusCode != http.StatusOK {
		return nil, errors.New("Get request on endpoint StopMonitoring fails")
	}

	return nil, nil
}

// Formats a single departure's destination, platform, rolling-stock info,
// scheduled/expected times, and status as a single line.
func (d departure) String() string {
	var b strings.Builder

	b.WriteString("To: ")
	b.WriteString(d.destination)
	b.WriteString(" - ")

	b.WriteString("On Platform: ")
	b.WriteString(d.platform)
	b.WriteString(" - ")

	b.WriteString("Train length: ")
	b.WriteString(d.vehiculeFeature)
	b.WriteString(" - ")

	b.WriteString("Aimed Arrival Time: ")
	b.WriteString(resolveTime(d.aimedArrivalTime))
	b.WriteString(" - ")

	b.WriteString("Aimed Departure Time: ")
	b.WriteString(resolveTime(d.aimedDepartureTime))
	b.WriteString(" - ")

	b.WriteString("Expected Arrival Time: ")
	b.WriteString(resolveTime(d.expectedArrivalTime))
	b.WriteString(" - ")

	b.WriteString("Expected Departure Time: ")
	b.WriteString(resolveTime(d.expectedDepartureTime))
	b.WriteString(" - ")

	b.WriteString("Status: ")
	b.WriteString(d.status)

	return b.String()
}

// Converts a timestamp to the local timezone and formats it as HH:MM:SS.
func resolveTime(t time.Time) string {
	return t.Local().Format(time.TimeOnly)
}
