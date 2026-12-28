// Package prim resolves physical StopPoints using the live Île-de-France
// Mobilités PRIM StopMonitoring API.
package prim

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"net/url"
	"sort"
	"strings"
	"time"

	stationref "github.com/MstchCmBck/quai/station"
)

const (
	// DefaultBaseURL is the PRIM marketplace API base URL.
	DefaultBaseURL = "https://prim.iledefrance-mobilites.fr/marketplace"
)

// Reference is a SIRI reference value.
type Reference struct {
	Value string `json:"value"`
}

// UnmarshalJSON accepts both SIRI's {"value": ...} objects and plain strings.
func (r *Reference) UnmarshalJSON(data []byte) error {
	data = bytes.TrimSpace(data)
	if len(data) > 0 && data[0] == '{' {
		var object struct {
			Value string `json:"value"`
		}
		if err := json.Unmarshal(data, &object); err != nil {
			return err
		}
		r.Value = object.Value
		return nil
	}
	var value string
	if err := json.Unmarshal(data, &value); err != nil {
		return err
	}
	r.Value = value
	return nil
}

// References is a SIRI value-or-array-of-values field.
type References []string

// UnmarshalJSON accepts strings, value objects, and arrays of either form.
func (r *References) UnmarshalJSON(data []byte) error {
	var values []Reference
	if err := json.Unmarshal(data, &values); err == nil {
		result := make([]string, 0, len(values))
		for _, value := range values {
			result = append(result, value.Value)
		}
		*r = result
		return nil
	}
	var value Reference
	if err := json.Unmarshal(data, &value); err != nil {
		return err
	}
	*r = References{value.Value}
	return nil
}

// // StopAssignment contains the quay assigned to a monitored call.
// type StopAssignment struct {
// 	ExpectedQuayRef Reference `json:"ExpectedQuayRef"`
// }
//
// // MonitoredCall contains the destination and physical quay for a visit.
// type MonitoredCall struct {
// 	DestinationDisplay      References     `json:"DestinationDisplay"`
// 	DepartureStopAssignment StopAssignment `json:"DepartureStopAssignment"`
// 	ArrivalStopAssignment   StopAssignment `json:"ArrivalStopAssignment"`
// }
//
// VehicleJourney is the subset of a SIRI monitored journey used for
// StopPoint disambiguation.
// type VehicleJourney struct {
// 	LineRef         Reference     `json:"LineRef"`
// 	DestinationName References    `json:"DestinationName"`
// 	MonitoredCall   MonitoredCall `json:"MonitoredCall"`
// }

// Visit is a monitored stop visit.
type Visit struct {
	MonitoredVehicleJourney VehicleJourney `json:"MonitoredVehicleJourney"`
}

// Client calls the PRIM API. Client and BaseURL are injectable for tests.
type Client struct {
	Client  *http.Client
	BaseURL string
	APIKey  string
}

// NewClient creates a PRIM client using the configured API key.
func NewClient(apiKey string) *Client {
	return &Client{APIKey: apiKey}
}

// withAPIKeyRedirectProtection returns a shallow client copy that does not
// forward the API key to a different host or scheme. It retains the standard
// redirect limit when the caller did not provide a CheckRedirect function.
func withAPIKeyRedirectProtection(client *http.Client) *http.Client {
	if client == nil {
		client = &http.Client{Timeout: 30 * time.Second}
	}
	configured := *client
	checkRedirect := configured.CheckRedirect
	apiKeyAllowed := true
	configured.CheckRedirect = func(req *http.Request, via []*http.Request) error {
		stripAPIKey := false
		if len(via) > 0 {
			previous := via[len(via)-1]
			if req.URL.Host != via[0].URL.Host || req.URL.Scheme != via[0].URL.Scheme ||
				req.URL.Host != previous.URL.Host || req.URL.Scheme != previous.URL.Scheme {
				apiKeyAllowed = false
			}
			stripAPIKey = !apiKeyAllowed
		}
		if stripAPIKey {
			req.Header.Del("apikey")
		}
		if checkRedirect != nil {
			if err := checkRedirect(req, via); err != nil {
				return err
			}
		} else if len(via) >= 10 {
			return errors.New("stopped after 10 redirects")
		}
		// net/http copies initial headers on every redirect; do not let a
		// callback or a later hop restore the key after a cross-origin redirect.
		if stripAPIKey {
			req.Header.Del("apikey")
		}
		return nil
	}
	return &configured
}

// siriCollection accepts either one SIRI object or an array of objects.
// type siriCollection[T any] []T

func (c *siriCollection[T]) UnmarshalJSON(data []byte) error {
	data = bytes.TrimSpace(data)
	if len(data) == 0 {
		return fmt.Errorf("empty SIRI collection")
	}
	if bytes.Equal(data, []byte("null")) {
		*c = nil
		return nil
	}
	if data[0] == '[' {
		var values []T
		if err := json.Unmarshal(data, &values); err != nil {
			return err
		}
		*c = values
		return nil
	}
	var value T
	if err := json.Unmarshal(data, &value); err != nil {
		return err
	}
	*c = siriCollection[T]{value}
	return nil
}

// type stopMonitoringDelivery struct {
// 	MonitoredStopVisit siriCollection[Visit] `json:"MonitoredStopVisit"`
// }

// type stopMonitoringResponse struct {
// 	Siri struct {
// 		ServiceDelivery struct {
// 			StopMonitoringDelivery siriCollection[stopMonitoringDelivery] `json:"StopMonitoringDelivery"`
// 		} `json:"ServiceDelivery"`
// 	} `json:"Siri"`
// }

// StopMonitoring retrieves and decodes visits for one monitoring reference.
func (c *Client) StopMonitoring(ctx context.Context, monitoringRef string) ([]Visit, error) {
	if ctx == nil {
		ctx = context.Background()
	}
	if strings.TrimSpace(monitoringRef) == "" {
		return nil, fmt.Errorf("monitoring reference is empty")
	}

	client := c.httpClient()
	endpoint, err := c.stopMonitoringURL()
	if err != nil {
		return nil, err
	}
	parsed, err := url.Parse(endpoint)
	if err != nil {
		return nil, fmt.Errorf("parse StopMonitoring URL: %w", err)
	}
	query := parsed.Query()
	query.Set("MonitoringRef", monitoringRef)
	parsed.RawQuery = query.Encode()

	req, err := http.NewRequestWithContext(ctx, http.MethodGet, parsed.String(), nil)
	if err != nil {
		return nil, fmt.Errorf("create StopMonitoring request: %w", err)
	}
	req.Header.Set("apikey", c.apiKey())
	req.Header.Set("Accept", "application/json")

	resp, err := client.Do(req)
	if err != nil {
		return nil, fmt.Errorf("fetch StopMonitoring: %w", err)
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		return nil, fmt.Errorf("fetch StopMonitoring: unexpected HTTP status %s", resp.Status)
	}

	var delivery stopMonitoringResponse
	if err := json.NewDecoder(resp.Body).Decode(&delivery); err != nil {
		return nil, fmt.Errorf("decode StopMonitoring response: %w", err)
	}

	// var visits []Visit
	// for _, stopMonitoringDelivery := range delivery.Siri.ServiceDelivery.StopMonitoringDelivery {
	// 	visits = append(visits, stopMonitoringDelivery.MonitoredStopVisit...)
	// }
	return nil, nil
}

// ResolveStopPoint selects the unique cached StopPoint matching a line and
// destination in live StopMonitoring visits. It never chooses arbitrarily when
// more than one candidate matches.
func (c *Client) ResolveStopPoint(ctx context.Context, monitoringRefs []string, lineRef, destination string, candidateIDs []string) (string, error) {
	candidates := sortedUnique(candidateIDs)
	if len(candidates) == 0 {
		return "", fmt.Errorf("no StopPoint candidates supplied")
	}
	if strings.TrimSpace(destination) == "" {
		return "", fmt.Errorf("destination is required to disambiguate StopPoint candidates: %s", strings.Join(candidates, ", "))
	}

	refs := sortedUnique(monitoringRefs)
	if len(refs) == 0 {
		return "", fmt.Errorf("no monitoring references supplied for StopPoint candidates: %s", strings.Join(candidates, ", "))
	}

	candidateSet := make(map[string]struct{}, len(candidates))
	for _, id := range candidates {
		candidateSet[id] = struct{}{}
	}
	matches := make(map[string]struct{})
	for _, ref := range refs {
		visits, err := c.StopMonitoring(ctx, ref)
		if err != nil {
			return "", fmt.Errorf("query StopMonitoring %q: %w", ref, err)
		}
		for _, visit := range visits {
			journey := visit.MonitoredVehicleJourney
			if !lineMatches(journey.LineRef.Value, lineRef) || !destinationMatches(journey, destination) {
				continue
			}

			quayRef := journey.MonitoredCall.DepartureStopAssignment.ExpectedQuayRef.Value
			if strings.TrimSpace(quayRef) == "" {
				quayRef = journey.MonitoredCall.ArrivalStopAssignment.ExpectedQuayRef.Value
			}
			quayRef = strings.TrimSpace(quayRef)
			if _, ok := candidateSet[quayRef]; !ok {
				continue
			}
			matches[quayRef] = struct{}{}
		}
	}

	if len(matches) == 0 {
		return "", fmt.Errorf("no StopPoint matches line %q and destination %q; candidates: %s", lineRef, destination, strings.Join(candidates, ", "))
	}
	if len(matches) == 1 {
		for id := range matches {
			return id, nil
		}
	}

	ids := make([]string, 0, len(matches))
	for id := range matches {
		ids = append(ids, id)
	}
	sort.Strings(ids)
	return "", fmt.Errorf("StopPoint is ambiguous for line %q and destination %q; matching Stop Point IDs: %s", lineRef, destination, strings.Join(ids, ", "))
}

func (c *Client) httpClient() *http.Client {
	if c != nil && c.Client != nil {
		return withAPIKeyRedirectProtection(c.Client)
	}
	return withAPIKeyRedirectProtection(nil)
}

func (c *Client) apiKey() string {
	if c == nil {
		return ""
	}
	return c.APIKey
}

func (c *Client) stopMonitoringURL() (string, error) {
	baseURL := DefaultBaseURL
	if c != nil && strings.TrimSpace(c.BaseURL) != "" {
		baseURL = strings.TrimSpace(c.BaseURL)
	}
	baseURL = strings.TrimRight(baseURL, "/")
	if strings.HasSuffix(baseURL, "/stop-monitoring") {
		return baseURL, nil
	}
	if _, err := url.ParseRequestURI(baseURL); err != nil {
		return "", fmt.Errorf("parse PRIM base URL: %w", err)
	}
	return baseURL + "/stop-monitoring", nil
}

func lineMatches(got, want string) bool {
	if gotCanonical, ok := stationref.ParseLineRef(got); ok {
		if wantCanonical, ok := stationref.ParseLineRef(want); ok {
			return gotCanonical == wantCanonical
		}
	}
	return stationref.NormalizeName(got) == stationref.NormalizeName(want)
}

func destinationMatches(journey VehicleJourney, destination string) bool {
	labels := append([]string{}, journey.DestinationName...)
	labels = append(labels, journey.MonitoredCall.DestinationDisplay...)
	normalizedDestination := stationref.NormalizeName(destination)
	if normalizedDestination == "" {
		return false
	}
	for _, label := range labels {
		if stationref.NormalizeName(label) == normalizedDestination {
			return true
		}
	}
	return false
}

func sortedUnique(values []string) []string {
	seen := make(map[string]struct{}, len(values))
	result := make([]string, 0, len(values))
	for _, value := range values {
		value = strings.TrimSpace(value)
		if value == "" {
			continue
		}
		if _, ok := seen[value]; ok {
			continue
		}
		seen[value] = struct{}{}
		result = append(result, value)
	}
	sort.Strings(result)
	return result
}
