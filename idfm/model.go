// Package idfm provides a client for the Île-de-France Mobilités PRIM API.
package idfm

import (
	"bytes"
	"encoding/json"
	"fmt"
	"strconv"
	"strings"
	"time"
)

// Value is the SIRI Lite representation of a textual value.
type Value struct {
	Value string `json:"value"`
}

// UnmarshalJSON accepts both the usual {"value": "..."} representation and
// a plain JSON scalar. SIRI Lite responses use both forms, including for
// boolean and numeric values.
func (v *Value) UnmarshalJSON(data []byte) error {
	data = bytes.TrimSpace(data)
	if len(data) == 0 {
		return fmt.Errorf("empty SIRI value")
	}
	if bytes.Equal(data, []byte("null")) {
		v.Value = ""
		return nil
	}

	if data[0] == '{' {
		var wrapped struct {
			Value json.RawMessage `json:"value"`
		}
		if err := json.Unmarshal(data, &wrapped); err != nil {
			return err
		}
		if len(wrapped.Value) == 0 || bytes.Equal(bytes.TrimSpace(wrapped.Value), []byte("null")) {
			v.Value = ""
			return nil
		}
		var nested Value
		if err := json.Unmarshal(wrapped.Value, &nested); err != nil {
			return err
		}
		v.Value = nested.Value
		return nil
	}

	if data[0] == '"' {
		var value string
		if err := json.Unmarshal(data, &value); err != nil {
			return err
		}
		v.Value = value
		return nil
	}

	var scalar any
	if err := json.Unmarshal(data, &scalar); err != nil {
		return err
	}
	switch value := scalar.(type) {
	case bool:
		v.Value = strconv.FormatBool(value)
		return nil
	case float64:
		v.Value = strconv.FormatFloat(value, 'g', -1, 64)
		return nil
	default:
		return fmt.Errorf("IDFM SIRI value must be a string, object, or scalar")
	}
}

// Values is a list of SIRI Lite textual values. IDFM normally returns an
// array, but accepting a single value makes the client tolerant of responses
// from older SIRI Lite implementations.
type Values []Value

// UnmarshalJSON accepts either an array or a single SIRI value.
func (v *Values) UnmarshalJSON(data []byte) error {
	values, err := decodeSIRIList[Value](data)
	if err != nil {
		return err
	}
	*v = values
	return nil
}

// First returns the first textual value, or an empty string when none exists.
func (v Values) First() string {
	if len(v) == 0 {
		return ""
	}
	return v[0].Value
}

// decodeSIRIList decodes the array form used by SIRI and the singleton form
// emitted by some SIRI Lite implementations.
func decodeSIRIList[T any](data []byte) ([]T, error) {
	data = bytes.TrimSpace(data)
	if len(data) == 0 {
		return nil, fmt.Errorf("empty SIRI list")
	}
	if bytes.Equal(data, []byte("null")) {
		return nil, nil
	}
	if data[0] == '[' {
		var values []T
		if err := json.Unmarshal(data, &values); err != nil {
			return nil, err
		}
		if values == nil {
			values = make([]T, 0)
		}
		return values, nil
	}

	var value T
	if err := json.Unmarshal(data, &value); err != nil {
		return nil, err
	}
	return []T{value}, nil
}

// StopMonitoringResponse is the SIRI Lite response returned by the
// stop-monitoring endpoint.
type StopMonitoringResponse struct {
	Siri Siri `json:"Siri"`
}

// Siri is the root SIRI envelope.
type Siri struct {
	ServiceDelivery ServiceDelivery `json:"ServiceDelivery"`
}

// ServiceDelivery contains the stop-monitoring deliveries.
type ServiceDelivery struct {
	ResponseTimestamp      string                   `json:"ResponseTimestamp"`
	StopMonitoringDelivery []StopMonitoringDelivery `json:"StopMonitoringDelivery"`
}

// UnmarshalJSON accepts wrapped response timestamps and both array and
// singleton StopMonitoringDelivery values.
func (d *ServiceDelivery) UnmarshalJSON(data []byte) error {
	var decoded struct {
		ResponseTimestamp      Value           `json:"ResponseTimestamp"`
		StopMonitoringDelivery json.RawMessage `json:"StopMonitoringDelivery"`
	}
	if err := json.Unmarshal(data, &decoded); err != nil {
		return err
	}

	var deliveries []StopMonitoringDelivery
	if raw := bytes.TrimSpace(decoded.StopMonitoringDelivery); len(raw) > 0 {
		var err error
		deliveries, err = decodeSIRIList[StopMonitoringDelivery](raw)
		if err != nil {
			return fmt.Errorf("decode StopMonitoringDelivery: %w", err)
		}
	}
	d.ResponseTimestamp = decoded.ResponseTimestamp.Value
	d.StopMonitoringDelivery = deliveries
	return nil
}

// StopMonitoringDelivery contains the visits for one delivery.
type StopMonitoringDelivery struct {
	Version            string               `json:"Version"`
	Status             string               `json:"Status"`
	MonitoredStopVisit []MonitoredStopVisit `json:"MonitoredStopVisit"`
	ErrorCondition     *ErrorCondition      `json:"ErrorCondition"`
}

// UnmarshalJSON accepts wrapped scalar fields and both array and singleton
// MonitoredStopVisit values.
func (d *StopMonitoringDelivery) UnmarshalJSON(data []byte) error {
	var decoded struct {
		Version            Value           `json:"Version"`
		Status             Value           `json:"Status"`
		MonitoredStopVisit json.RawMessage `json:"MonitoredStopVisit"`
		ErrorCondition     *ErrorCondition `json:"ErrorCondition"`
	}
	if err := json.Unmarshal(data, &decoded); err != nil {
		return err
	}

	var visits []MonitoredStopVisit
	if raw := bytes.TrimSpace(decoded.MonitoredStopVisit); len(raw) > 0 {
		var err error
		visits, err = decodeSIRIList[MonitoredStopVisit](raw)
		if err != nil {
			return fmt.Errorf("decode MonitoredStopVisit: %w", err)
		}
	}
	d.Version = decoded.Version.Value
	d.Status = decoded.Status.Value
	d.MonitoredStopVisit = visits
	d.ErrorCondition = decoded.ErrorCondition
	return nil
}

// ErrorCondition describes a SIRI service-level error.
type ErrorCondition struct {
	ErrorInformation ErrorInformation `json:"ErrorInformation"`
}

// UnmarshalJSON also accepts a plain or wrapped error value in place of the
// usual ErrorInformation object.
func (e *ErrorCondition) UnmarshalJSON(data []byte) error {
	var decoded struct {
		ErrorInformation json.RawMessage `json:"ErrorInformation"`
	}
	if err := json.Unmarshal(data, &decoded); err == nil && len(decoded.ErrorInformation) > 0 {
		var information ErrorInformation
		if err := json.Unmarshal(decoded.ErrorInformation, &information); err != nil {
			return err
		}
		e.ErrorInformation = information
		return nil
	}

	var values Values
	if err := json.Unmarshal(data, &values); err != nil {
		return err
	}
	e.ErrorInformation.ErrorText = joinSIRIValues(values)
	return nil
}

// ErrorInformation contains the human-readable SIRI error text.
type ErrorInformation struct {
	ErrorText string `json:"ErrorText"`
}

// UnmarshalJSON accepts ErrorText as a plain value, a wrapped value, or a
// list of values.
func (e *ErrorInformation) UnmarshalJSON(data []byte) error {
	var decoded struct {
		ErrorText json.RawMessage `json:"ErrorText"`
	}
	if err := json.Unmarshal(data, &decoded); err == nil && len(decoded.ErrorText) > 0 {
		values, err := decodeSIRIList[Value](decoded.ErrorText)
		if err != nil {
			return err
		}
		e.ErrorText = joinSIRIValues(values)
		return nil
	}

	var values Values
	if err := json.Unmarshal(data, &values); err != nil {
		return err
	}
	e.ErrorText = joinSIRIValues(values)
	return nil
}

func joinSIRIValues(values []Value) string {
	parts := make([]string, 0, len(values))
	for _, value := range values {
		if text := strings.TrimSpace(value.Value); text != "" {
			parts = append(parts, text)
		}
	}
	return strings.Join(parts, "; ")
}

// MonitoredStopVisit describes one vehicle's visit to a stop.
type MonitoredStopVisit struct {
	RecordedAtTime          string                  `json:"RecordedAtTime"`
	MonitoringRef           Value                   `json:"MonitoringRef"`
	MonitoredVehicleJourney MonitoredVehicleJourney `json:"MonitoredVehicleJourney"`
}

// UnmarshalJSON accepts a wrapped RecordedAtTime value.
func (v *MonitoredStopVisit) UnmarshalJSON(data []byte) error {
	var decoded struct {
		RecordedAtTime          Value                   `json:"RecordedAtTime"`
		MonitoringRef           Value                   `json:"MonitoringRef"`
		MonitoredVehicleJourney MonitoredVehicleJourney `json:"MonitoredVehicleJourney"`
	}
	if err := json.Unmarshal(data, &decoded); err != nil {
		return err
	}
	v.RecordedAtTime = decoded.RecordedAtTime.Value
	v.MonitoringRef = decoded.MonitoringRef
	v.MonitoredVehicleJourney = decoded.MonitoredVehicleJourney
	return nil
}

// MonitoredVehicleJourney contains the line and call information for a visit.
type MonitoredVehicleJourney struct {
	LineRef           Value         `json:"LineRef"`
	PublishedLineName Values        `json:"PublishedLineName"`
	DestinationName   Values        `json:"DestinationName"`
	DirectionName     Values        `json:"DirectionName"`
	MonitoredCall     MonitoredCall `json:"MonitoredCall"`
}

// MonitoredCall contains the times and other details for a stop call.
type MonitoredCall struct {
	StopPointName         Values `json:"StopPointName"`
	ExpectedArrivalTime   string `json:"ExpectedArrivalTime"`
	ExpectedDepartureTime string `json:"ExpectedDepartureTime"`
	AimedArrivalTime      string `json:"AimedArrivalTime"`
	AimedDepartureTime    string `json:"AimedDepartureTime"`
	ArrivalStatus         string `json:"ArrivalStatus"`
	DepartureStatus       string `json:"DepartureStatus"`
	ArrivalPlatformName   Value  `json:"ArrivalPlatformName"`
	DeparturePlatformName Value  `json:"DeparturePlatformName"`
	VehicleAtStop         bool   `json:"VehicleAtStop"`
}

// UnmarshalJSON accepts wrapped SIRI scalar values, including VehicleAtStop.
func (c *MonitoredCall) UnmarshalJSON(data []byte) error {
	var decoded struct {
		StopPointName         Values   `json:"StopPointName"`
		ExpectedArrivalTime   Value    `json:"ExpectedArrivalTime"`
		ExpectedDepartureTime Value    `json:"ExpectedDepartureTime"`
		AimedArrivalTime      Value    `json:"AimedArrivalTime"`
		AimedDepartureTime    Value    `json:"AimedDepartureTime"`
		ArrivalStatus         Value    `json:"ArrivalStatus"`
		DepartureStatus       Value    `json:"DepartureStatus"`
		ArrivalPlatformName   Value    `json:"ArrivalPlatformName"`
		DeparturePlatformName Value    `json:"DeparturePlatformName"`
		VehicleAtStop         siriBool `json:"VehicleAtStop"`
	}
	if err := json.Unmarshal(data, &decoded); err != nil {
		return err
	}
	c.StopPointName = decoded.StopPointName
	c.ExpectedArrivalTime = decoded.ExpectedArrivalTime.Value
	c.ExpectedDepartureTime = decoded.ExpectedDepartureTime.Value
	c.AimedArrivalTime = decoded.AimedArrivalTime.Value
	c.AimedDepartureTime = decoded.AimedDepartureTime.Value
	c.ArrivalStatus = decoded.ArrivalStatus.Value
	c.DepartureStatus = decoded.DepartureStatus.Value
	c.ArrivalPlatformName = decoded.ArrivalPlatformName
	c.DeparturePlatformName = decoded.DeparturePlatformName
	c.VehicleAtStop = bool(decoded.VehicleAtStop)
	return nil
}

type siriBool bool

func (b *siriBool) UnmarshalJSON(data []byte) error {
	var value Value
	if err := json.Unmarshal(data, &value); err != nil {
		return err
	}
	text := strings.TrimSpace(value.Value)
	if text == "" {
		*b = false
		return nil
	}
	parsed, err := strconv.ParseBool(text)
	if err != nil {
		return fmt.Errorf("invalid SIRI boolean %q: %w", text, err)
	}
	*b = siriBool(parsed)
	return nil
}

// Departure is a normalized stop visit for use by quai's user interfaces.
// A zero time means that the corresponding timestamp was absent from the
// response.
type Departure struct {
	MonitoringRef     string
	LineRef           string
	LineName          string
	Destination       string
	Direction         string
	StopName          string
	RecordedAt        time.Time
	ExpectedArrival   time.Time
	ExpectedDeparture time.Time
	AimedArrival      time.Time
	AimedDeparture    time.Time
	ArrivalPlatform   string
	DeparturePlatform string
	ArrivalStatus     string
	DepartureStatus   string
	VehicleAtStop     bool
}

// Departures converts all deliveries in a stop-monitoring response into
// normalized departures. It returns an error for a SIRI service error or an
// invalid timestamp instead of silently presenting bad data as an empty board.
func (r *StopMonitoringResponse) Departures() ([]Departure, error) {
	if r == nil {
		return nil, fmt.Errorf("IDFM stop monitoring response is nil")
	}
	if r.Siri.ServiceDelivery.StopMonitoringDelivery == nil {
		return nil, fmt.Errorf("IDFM stop monitoring response is missing StopMonitoringDelivery")
	}

	departures := make([]Departure, 0)
	for deliveryIndex, delivery := range r.Siri.ServiceDelivery.StopMonitoringDelivery {
		if delivery.ErrorCondition != nil {
			message := strings.TrimSpace(delivery.ErrorCondition.ErrorInformation.ErrorText)
			if message == "" {
				message = "SIRI service error"
			}
			return nil, fmt.Errorf("IDFM stop monitoring delivery %d: %s", deliveryIndex, message)
		}
		if status := strings.TrimSpace(delivery.Status); strings.EqualFold(status, "false") || status == "0" {
			return nil, fmt.Errorf("IDFM stop monitoring delivery %d failed", deliveryIndex)
		}

		for visitIndex, visit := range delivery.MonitoredStopVisit {
			departure, err := normalizeDeparture(visit)
			if err != nil {
				return nil, fmt.Errorf("IDFM stop monitoring delivery %d visit %d: %w", deliveryIndex, visitIndex, err)
			}
			departures = append(departures, departure)
		}
	}
	return departures, nil
}

func normalizeDeparture(visit MonitoredStopVisit) (Departure, error) {
	journey := visit.MonitoredVehicleJourney
	call := journey.MonitoredCall

	recordedAt, err := parseOptionalTime("RecordedAtTime", visit.RecordedAtTime)
	if err != nil {
		return Departure{}, err
	}
	expectedArrival, err := parseOptionalTime("ExpectedArrivalTime", call.ExpectedArrivalTime)
	if err != nil {
		return Departure{}, err
	}
	expectedDeparture, err := parseOptionalTime("ExpectedDepartureTime", call.ExpectedDepartureTime)
	if err != nil {
		return Departure{}, err
	}
	aimedArrival, err := parseOptionalTime("AimedArrivalTime", call.AimedArrivalTime)
	if err != nil {
		return Departure{}, err
	}
	aimedDeparture, err := parseOptionalTime("AimedDepartureTime", call.AimedDepartureTime)
	if err != nil {
		return Departure{}, err
	}

	return Departure{
		MonitoringRef:     visit.MonitoringRef.Value,
		LineRef:           journey.LineRef.Value,
		LineName:          journey.PublishedLineName.First(),
		Destination:       journey.DestinationName.First(),
		Direction:         journey.DirectionName.First(),
		StopName:          call.StopPointName.First(),
		RecordedAt:        recordedAt,
		ExpectedArrival:   expectedArrival,
		ExpectedDeparture: expectedDeparture,
		AimedArrival:      aimedArrival,
		AimedDeparture:    aimedDeparture,
		ArrivalPlatform:   call.ArrivalPlatformName.Value,
		DeparturePlatform: call.DeparturePlatformName.Value,
		ArrivalStatus:     call.ArrivalStatus,
		DepartureStatus:   call.DepartureStatus,
		VehicleAtStop:     call.VehicleAtStop,
	}, nil
}

func parseOptionalTime(field, value string) (time.Time, error) {
	value = strings.TrimSpace(value)
	if value == "" {
		return time.Time{}, nil
	}
	parsed, err := time.Parse(time.RFC3339Nano, value)
	if err != nil {
		return time.Time{}, fmt.Errorf("parse %s %q: %w", field, value, err)
	}
	return parsed, nil
}
