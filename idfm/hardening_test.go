package idfm

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"
)

func TestStopMonitoringSingletonCollectionsAndWrappedValues(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		_, _ = w.Write([]byte(`{
			"Siri": {"ServiceDelivery": {
				"ResponseTimestamp": {"value": "2026-12-24T10:00:00.000Z"},
				"StopMonitoringDelivery": {
					"Version": {"value": "2.0"},
					"Status": {"value": "true"},
					"MonitoredStopVisit": {
						"RecordedAtTime": {"value": "2026-12-24T10:00:00.000Z"},
						"MonitoringRef": "STIF:StopArea:SP:42587:",
						"MonitoredVehicleJourney": {
							"LineRef": {"value": "STIF:Line::C01742:"},
							"PublishedLineName": "RER A",
							"DestinationName": {"value": "Marne-la-Vallée"},
							"DirectionName": ["Est"],
							"MonitoredCall": {
								"StopPointName": "Châtelet",
								"ExpectedArrivalTime": {"value": "2026-12-24T10:05:00.000Z"},
								"ExpectedDepartureTime": "2026-12-24T10:06:00.000Z",
								"AimedArrivalTime": null,
								"AimedDepartureTime": {"value": "2026-12-24T10:05:30.000Z"},
								"ArrivalStatus": {"value": "ON_TIME"},
								"DepartureStatus": "DELAYED",
								"ArrivalPlatformName": "1",
								"DeparturePlatformName": {"value": "2"},
								"VehicleAtStop": {"value": "true"}
							}
						}
					}
				}
			}}
		}`))
	}))
	defer server.Close()

	client := NewClient("secret-key", server.Client())
	client.BaseURL = server.URL
	departures, err := client.GetDepartures(context.Background(), "STIF:StopArea:SP:42587:")
	if err != nil {
		t.Fatalf("GetDepartures() error = %v", err)
	}
	if len(departures) != 1 {
		t.Fatalf("len(departures) = %d, want 1", len(departures))
	}
	departure := departures[0]
	if departure.LineName != "RER A" || departure.Destination != "Marne-la-Vallée" || departure.Direction != "Est" {
		t.Errorf("journey labels = %#v", departure)
	}
	if departure.StopName != "Châtelet" || departure.ArrivalPlatform != "1" || departure.DeparturePlatform != "2" {
		t.Errorf("call labels = %#v", departure)
	}
	if departure.ArrivalStatus != "ON_TIME" || departure.DepartureStatus != "DELAYED" || !departure.VehicleAtStop {
		t.Errorf("call status = %#v", departure)
	}
	if !departure.RecordedAt.Equal(time.Date(2026, 12, 24, 10, 0, 0, 0, time.UTC)) {
		t.Errorf("RecordedAt = %s", departure.RecordedAt)
	}
	if !departure.ExpectedArrival.Equal(time.Date(2026, 12, 24, 10, 5, 0, 0, time.UTC)) {
		t.Errorf("ExpectedArrival = %s", departure.ExpectedArrival)
	}
	if !departure.ExpectedDeparture.Equal(time.Date(2026, 12, 24, 10, 6, 0, 0, time.UTC)) {
		t.Errorf("ExpectedDeparture = %s", departure.ExpectedDeparture)
	}
	if !departure.AimedArrival.IsZero() {
		t.Errorf("AimedArrival = %s, want zero", departure.AimedArrival)
	}
	if !departure.AimedDeparture.Equal(time.Date(2026, 12, 24, 10, 5, 30, 0, time.UTC)) {
		t.Errorf("AimedDeparture = %s", departure.AimedDeparture)
	}
}

func TestStopMonitoringServiceErrors(t *testing.T) {
	tests := []struct {
		name string
		body string
		want string
	}{
		{
			name: "wrapped error text",
			body: `{"Siri":{"ServiceDelivery":{"StopMonitoringDelivery":{"Status":{"value":"false"},"ErrorCondition":{"ErrorInformation":{"ErrorText":{"value":"bad stop"}}}}}}}`,
			want: "bad stop",
		},
		{
			name: "plain error condition",
			body: `{"Siri":{"ServiceDelivery":{"StopMonitoringDelivery":{"ErrorCondition":"bad stop"}}}}`,
			want: "bad stop",
		},
		{
			name: "empty error condition",
			body: `{"Siri":{"ServiceDelivery":{"StopMonitoringDelivery":{"ErrorCondition":{}}}}}`,
			want: "SIRI service error",
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			var response StopMonitoringResponse
			if err := json.Unmarshal([]byte(tt.body), &response); err != nil {
				t.Fatalf("json.Unmarshal() error = %v", err)
			}
			_, err := response.Departures()
			if err == nil || !strings.Contains(err.Error(), tt.want) {
				t.Fatalf("Departures() error = %v, want containing %q", err, tt.want)
			}
		})
	}
}

func TestStopMonitoringRejectsInvalidRequestAndResponse(t *testing.T) {
	client := NewClient("secret-key")
	if _, err := client.StopMonitoring(context.TODO(), "ref"); err == nil {
		t.Fatal("StopMonitoring() with nil context returned no error")
	}
	client.BaseURL = "://invalid"
	if _, err := client.StopMonitoring(context.Background(), "ref"); err == nil {
		t.Fatal("StopMonitoring() with invalid base URL returned no error")
	}

	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		_, _ = w.Write([]byte(`{"Siri":{"ServiceDelivery":{"StopMonitoringDelivery":[]}}} {}`))
	}))
	defer server.Close()
	client = NewClient("secret-key", server.Client())
	client.BaseURL = server.URL
	if _, err := client.StopMonitoring(context.Background(), "ref"); err == nil || !strings.Contains(err.Error(), "multiple JSON values") {
		t.Fatalf("StopMonitoring() error = %v, want multiple JSON values error", err)
	}
}
