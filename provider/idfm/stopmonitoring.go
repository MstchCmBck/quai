package idfm

import (
	"bytes"
	"context"
	"encoding/json/v2"
	"errors"
	"fmt"
	"net/http"
	"net/url"
	"strings"
	"time"

	"github.com/MstchCmBck/quai/departures"
)

type stopMonitoringResponse struct {
	Siri struct {
		ServiceDelivery struct {
			StopMonitoringDelivery siriCollection[stopMonitoringDelivery] `json:"StopMonitoringDelivery"`
		} `json:"ServiceDelivery"`
	} `json:"Siri"`
}

type stopMonitoringDelivery struct {
	MonitoredStopVisit siriCollection[visit] `json:"MonitoredStopVisit"`
}

// siriCollection accepts a single SIRI value or an array of values.
// Null and empty input unmarshal to nil.
type siriCollection[T any] []T

func (c *siriCollection[T]) UnmarshalJSON(data []byte) error {
	data = bytes.TrimSpace(data)
	if len(data) == 0 || bytes.Equal(data, []byte("null")) {
		*c = nil
		return nil
	}

	if data[0] == '[' {
		var items []T
		if err := json.Unmarshal(data, &items); err != nil {
			return err
		}
		*c = items
		return nil
	}

	var item T
	if err := json.Unmarshal(data, &item); err != nil {
		return err
	}
	*c = []T{item}
	return nil
}

// Monitored stop visit.
type visit struct {
	MonitoredVehicleJourney vehicleJourney `json:"MonitoredVehicleJourney"`
}

// Subset of a SIRI monitored journey used for StopPoint disambiguation.
type vehicleJourney struct {
	LineRef           reference                 `json:"LineRef"`
	DestinationName   siriCollection[reference] `json:"DestinationName"`
	MonitoredCall     monitoredCall             `json:"MonitoredCall"`
	VehicleFeatureRef siriCollection[string]    `json:"VehicleFeatureRef"`
}

// Destination and physical quay for a visit.
type monitoredCall struct {
	DestinationDisplay      siriCollection[reference] `json:"DestinationDisplay"`
	DepartureStopAssignment stopAssignment            `json:"DepartureStopAssignment"`
	ArrivalStopAssignment   stopAssignment            `json:"ArrivalStopAssignment"`
	ArrivalPlatformName     reference                 `json:"ArrivalPlatformName"`
	AimedArrivalTime        string                    `json:"AimedArrivalTime"`
	AimedDepartureTime      string                    `json:"AimedDepartureTime"`
	ExpectedArrivalTime     string                    `json:"ExpectedArrivalTime"`
	ExpectedDepartureTime   string                    `json:"ExpectedDepartureTime"`
	ArrivalStatus           string                    `json:"ArrivalStatus"`
}

// Quay assigned to a monitored call.
type stopAssignment struct {
	ExpectedQuayRef reference `json:"ExpectedQuayRef"`
}

// SIRI reference value.
type reference struct {
	Value string `json:"value"`
}

// normalizeArrivalStatus folds the casing and spacing differences of the PRIM
// ArrivalStatus values ("onTime", "OnTime", "On Time") into one comparable key.
func normalizeArrivalStatus(s string) string {
	return strings.ToLower(strings.ReplaceAll(strings.TrimSpace(s), " ", ""))
}

// stopMonitoring retrieves the []Departure from a GET REST request.
func (p *provider) stopMonitoring(ctx context.Context, stopAreaRef string) ([]departures.Departure, error) {
	endpoint, err := url.JoinPath(
		"https://prim.iledefrance-mobilites.fr/marketplace",
		"stop-monitoring")
	if err != nil {
		return nil, err
	}

	parsed, err := url.Parse(endpoint)
	if err != nil {
		return nil, err
	}

	query := parsed.Query()
	query.Set("MonitoringRef", stopAreaRef)
	parsed.RawQuery = query.Encode()

	req, err := http.NewRequestWithContext(ctx,
		http.MethodGet,
		parsed.String(),
		nil)
	if err != nil {
		return nil, err
	}

	req.Header.Set("apikey", p.apiKey)
	req.Header.Set("Accept", "application/json")

	response, err := p.client.Do(req)
	if err != nil {
		return nil, err
	}
	defer func() {
		_ = response.Body.Close()
	}()
	if response.StatusCode != http.StatusOK {
		return nil, errors.New("get request on endpoint StopMonitoring fails")
	}

	var delivery stopMonitoringResponse
	err = json.UnmarshalRead(response.Body, &delivery)
	if err != nil {
		return nil, err
	}

	var visits []visit
	for _, d := range delivery.Siri.ServiceDelivery.StopMonitoringDelivery {
		visits = append(visits, d.MonitoredStopVisit...)
	}

	var departs []departures.Departure
	for _, v := range visits {
		lineRef := v.MonitoredVehicleJourney.LineRef.Value
		line, isFound := p.findLine(lineRef)
		if !isFound {
			line = departures.Line{
				ID:          unwrapLineRef(lineRef),
				Name:        "unknown",
				VehicleType: departures.UnknownVehicleType,
			}
		}

		if len(v.MonitoredVehicleJourney.VehicleFeatureRef) > 0 {
			feature := v.MonitoredVehicleJourney.VehicleFeatureRef[0]
			switch feature {
			case "longTrain":
				line.VehicleType = departures.LongTrain
			case "shortTrain":
				line.VehicleType = departures.ShortTrain
			}
		}

		aimedArrivalTime, err := parseTime(
			v.MonitoredVehicleJourney.MonitoredCall.AimedArrivalTime)
		if err != nil {
			return nil, fmt.Errorf("parse departure times: %w", err)
		}

		aimedDepartureTime, err := parseTime(
			v.MonitoredVehicleJourney.MonitoredCall.AimedDepartureTime)
		if err != nil {
			return nil, fmt.Errorf("parse departure times: %w", err)
		}

		expectedArrivalTime, err := parseTime(
			v.MonitoredVehicleJourney.MonitoredCall.ExpectedArrivalTime)
		if err != nil {
			return nil, fmt.Errorf("parse departure times: %w", err)
		}

		expectedDepartureTime, err := parseTime(
			v.MonitoredVehicleJourney.MonitoredCall.ExpectedDepartureTime)
		if err != nil {
			return nil, fmt.Errorf("parse departure times: %w", err)
		}

		var destinationName string
		if len(v.MonitoredVehicleJourney.DestinationName) > 0 {
			destinationName = v.MonitoredVehicleJourney.DestinationName[0].Value
		} else {
			destinationName = "unknown"
		}

		// For BUS, IDFM PRIM doesn't provide the expected arrival time
		if line.VehicleType == departures.Bus {
			expectedArrivalTime = expectedDepartureTime
		}

		var status departures.DepartureStatus
		switch normalizeArrivalStatus(v.MonitoredVehicleJourney.MonitoredCall.ArrivalStatus) {
		case "ontime":
			status = departures.OnTime
		case "delayed":
			status = departures.Delayed
		case "canceled":
			status = departures.Canceled
		default:
			status = departures.UnknownStatus
		}

		d := departures.Departure{
			Line:                  line,
			Destination:           destinationName,
			Platform:              v.MonitoredVehicleJourney.MonitoredCall.ArrivalPlatformName.Value,
			Status:                status,
			AimedArrivalTime:      aimedArrivalTime,
			AimedDepartureTime:    aimedDepartureTime,
			ExpectedArrivalTime:   expectedArrivalTime,
			ExpectedDepartureTime: expectedDepartureTime,
		}
		departs = append(departs, d)
	}

	return departs, nil
}

// fetchDataset GETs url and decodes a JSON array of T.
func fetchDataset[T any](ctx context.Context, client *http.Client, url string) ([]T, error) {
	var records []T
	req, err := http.NewRequestWithContext(
		ctx,
		http.MethodGet,
		url,
		nil)
	if err != nil {
		return nil, err
	}

	response, err := client.Do(req)
	if err != nil {
		return nil, err
	}
	defer func() {
		_ = response.Body.Close()
	}()

	if response.StatusCode != http.StatusOK {
		err := fmt.Errorf("unexpected HTTP status: %d", response.StatusCode)
		return nil, err
	}

	err = json.UnmarshalRead(response.Body, &records)
	if err != nil {
		return nil, err
	}

	return records, nil
}

// Parses a SIRI timestamp, treating an empty value as an absent timestamp.
func parseTime(raw string) (time.Time, error) {
	if raw == "" {
		return time.Time{}, nil
	}

	t, err := time.Parse(time.RFC3339, raw)
	if err != nil {
		return time.Time{}, fmt.Errorf("invalid timestamp %q: %w", raw, err)
	}
	return t, nil
}
