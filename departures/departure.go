package departures

import (
	"bytes"
	"context"
	"encoding/json/v2"
	"errors"
	"fmt"
	"net/http"
	"net/url"

	"github.com/MstchCmBck/quai/config"
)

// Get all the departures for each line of the given station.
func getAllDepartures(station Station, ctx context.Context) ([]Departure, error) {
	var departs []Departure
	for _, line := range station.Lines {
		d, err := getRequest(wrapStopArea(station.ID), wrapLineRef(line.ID), ctx)
		if err != nil {
			return nil, err
		}
		for i := range d {
			d[i].Line = line
		}
		departs = append(departs, d...)
	}
	return departs, nil
}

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

// Retrieve the []Departure from a GET REST request.
func getRequest(stopAreaRef, lineRef string, ctx context.Context) ([]Departure, error) {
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
	query.Set("LineRef", lineRef)
	parsed.RawQuery = query.Encode()

	req, err := http.NewRequestWithContext(ctx,
		http.MethodGet,
		parsed.String(),
		nil)
	if err != nil {
		return nil, err
	}

	config := config.New(config.TOMLMarshaler{})
	apiKey, err := config.GetApi()
	if err != nil {
		return nil, err
	}

	req.Header.Set("apikey", apiKey)
	req.Header.Set("Accept", "application/json")

	response, err := httpClient.Do(req)
	if err != nil {
		return nil, err
	}
	defer response.Body.Close()
	if response.StatusCode != http.StatusOK {
		return nil, errors.New("Get request on endpoint StopMonitoring fails")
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

	var departures []Departure
	for _, v := range visits {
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

		var vehicleFeatureName string
		if len(v.MonitoredVehicleJourney.VehicleFeatureRef) > 0 {
			vehicleFeatureName = v.MonitoredVehicleJourney.VehicleFeatureRef[0]
		} else {
			vehicleFeatureName = "none"
		}

		d := Departure{
			Line:                  Line{},
			Destination:           destinationName,
			Platform:              v.MonitoredVehicleJourney.MonitoredCall.ArrivalPlatformName.Value,
			Status:                v.MonitoredVehicleJourney.MonitoredCall.ArrivalStatus,
			VehicleFeature:        vehicleFeatureName,
			AimedArrivalTime:      aimedArrivalTime,
			AimedDepartureTime:    aimedDepartureTime,
			ExpectedArrivalTime:   expectedArrivalTime,
			ExpectedDepartureTime: expectedDepartureTime,
		}
		departures = append(departures, d)
	}

	return departures, nil
}
