package idfm

import (
	"context"
	"errors"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"
)

func TestGetDepartures(t *testing.T) {
	const monitoringRef = "STIF:StopArea:SP:42587:"
	const lineRef = "STIF:Line::C01742:"

	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Method != http.MethodGet {
			t.Errorf("method = %s, want GET", r.Method)
		}
		if r.URL.Path != stopMonitoringPath {
			t.Errorf("path = %q, want %q", r.URL.Path, stopMonitoringPath)
		}
		if got := r.URL.Query().Get("MonitoringRef"); got != monitoringRef {
			t.Errorf("MonitoringRef = %q, want %q", got, monitoringRef)
		}
		if got := r.URL.Query().Get("LineRef"); got != lineRef {
			t.Errorf("LineRef = %q, want %q", got, lineRef)
		}
		if got := r.Header.Get("apikey"); got != "secret-key" {
			t.Errorf("apiKey = %q, want secret-key", got)
		}
		if got := r.Header.Get("Accept"); got != "application/json" {
			t.Errorf("Accept = %q, want application/json", got)
		}
		w.Header().Set("Content-Type", "application/json")
		_, _ = w.Write([]byte(`{
			"Siri": {
				"ServiceDelivery": {
					"ResponseTimestamp": "2026-12-24T10:00:00.000Z",
					"StopMonitoringDelivery": [{
						"Version": "2.0",
						"Status": "true",
						"MonitoredStopVisit": [{
							"RecordedAtTime": "2026-12-24T10:00:00.000Z",
							"MonitoringRef": {"value": "STIF:StopArea:SP:42587:"},
							"MonitoredVehicleJourney": {
								"LineRef": {"value": "STIF:Line::C01742:"},
								"PublishedLineName": [{"value": "RER A"}],
								"DestinationName": [{"value": "Marne-la-Vallée"}],
								"DirectionName": [{"value": "Est"}],
								"MonitoredCall": {
									"StopPointName": [{"value": "Châtelet"}],
									"ExpectedArrivalTime": "2026-12-24T10:05:00.000Z",
									"ExpectedDepartureTime": "2026-12-24T10:06:00.000Z",
									"AimedArrivalTime": "2026-12-24T10:04:00.000Z",
									"AimedDepartureTime": "2026-12-24T10:05:00.000Z",
									"ArrivalStatus": "ON_TIME",
									"DepartureStatus": "DELAYED",
									"ArrivalPlatformName": {"value": "1"},
									"DeparturePlatformName": {"value": "2"},
									"VehicleAtStop": true
								}
							}
						}]
					}]
				}
			}
		}`))
	}))
	defer server.Close()

	client := NewClient("secret-key", server.Client())
	client.BaseURL = server.URL
	departures, err := client.GetDepartures(context.Background(), monitoringRef, lineRef)
	if err != nil {
		t.Fatalf("GetDepartures() error = %v", err)
	}
	if len(departures) != 1 {
		t.Fatalf("len(departures) = %d, want 1", len(departures))
	}

	departure := departures[0]
	if departure.MonitoringRef != monitoringRef || departure.LineRef != lineRef {
		t.Errorf("references = %q, %q; want %q, %q", departure.MonitoringRef, departure.LineRef, monitoringRef, lineRef)
	}
	if departure.LineName != "RER A" || departure.Destination != "Marne-la-Vallée" || departure.Direction != "Est" {
		t.Errorf("journey labels = %q, %q, %q", departure.LineName, departure.Destination, departure.Direction)
	}
	if departure.StopName != "Châtelet" || departure.DeparturePlatform != "2" || departure.ArrivalPlatform != "1" {
		t.Errorf("call labels = %q, %q, %q", departure.StopName, departure.DeparturePlatform, departure.ArrivalPlatform)
	}
	if departure.DepartureStatus != "DELAYED" || departure.ArrivalStatus != "ON_TIME" || !departure.VehicleAtStop {
		t.Errorf("call status = %q, %q, %t", departure.DepartureStatus, departure.ArrivalStatus, departure.VehicleAtStop)
	}
	wantDeparture := time.Date(2026, 12, 24, 10, 6, 0, 0, time.UTC)
	if !departure.ExpectedDeparture.Equal(wantDeparture) {
		t.Errorf("ExpectedDeparture = %s, want %s", departure.ExpectedDeparture, wantDeparture)
	}
	wantArrival := time.Date(2026, 12, 24, 10, 5, 0, 0, time.UTC)
	if !departure.ExpectedArrival.Equal(wantArrival) {
		t.Errorf("ExpectedArrival = %s, want %s", departure.ExpectedArrival, wantArrival)
	}
}

func TestGetDeparturesEmptyResponse(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		_, _ = w.Write([]byte(`{"Siri":{"ServiceDelivery":{"StopMonitoringDelivery":[]}}}`))
	}))
	defer server.Close()

	client := NewClient("secret-key", server.Client())
	client.BaseURL = server.URL
	departures, err := client.GetDepartures(context.Background(), "STIF:StopArea:SP:42587:")
	if err != nil {
		t.Fatalf("GetDepartures() error = %v", err)
	}
	if departures == nil || len(departures) != 0 {
		t.Fatalf("departures = %#v, want non-nil empty slice", departures)
	}
}

func TestStopMonitoringAcceptsSingleValues(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		_, _ = w.Write([]byte(`{
			"Siri":{"ServiceDelivery":{"StopMonitoringDelivery":[{
				"Status":"true",
				"MonitoredStopVisit":[{
					"MonitoringRef":"STIF:StopArea:SP:42587:",
					"MonitoredVehicleJourney":{
						"LineRef":"STIF:Line::C01742:",
						"PublishedLineName":"RER A",
						"DestinationName":{"value":"Marne-la-Vallée"},
						"MonitoredCall":{"StopPointName":"Châtelet"}
					}
				}]
			}]}}
		}`))
	}))
	defer server.Close()

	client := NewClient("secret-key", server.Client())
	client.BaseURL = server.URL
	departures, err := client.Departures(context.Background(), "STIF:StopArea:SP:42587:")
	if err != nil {
		t.Fatalf("Departures() error = %v", err)
	}
	if len(departures) != 1 || departures[0].LineName != "RER A" || departures[0].Destination != "Marne-la-Vallée" {
		t.Fatalf("departures = %#v, want decoded single values", departures)
	}
}

func TestClientValidatesRequest(t *testing.T) {
	client := NewClient("")
	if _, err := client.GetDepartures(context.Background(), "ref"); !errors.Is(err, ErrAPIKeyRequired) {
		t.Fatalf("missing API key error = %v, want ErrAPIKeyRequired", err)
	}

	client = NewClient("key")
	if _, err := client.GetDepartures(context.Background(), " "); !errors.Is(err, ErrMonitoringRefRequired) {
		t.Fatalf("missing MonitoringRef error = %v, want ErrMonitoringRefRequired", err)
	}
	if _, err := client.GetDepartures(context.Background(), "ref", "one", "two"); err == nil {
		t.Fatal("expected an error for multiple LineRef values")
	}
}

func TestClientHTTPError(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		http.Error(w, "temporarily unavailable", http.StatusServiceUnavailable)
	}))
	defer server.Close()

	client := NewClient("secret-key", server.Client())
	client.BaseURL = server.URL
	_, err := client.GetDepartures(context.Background(), "ref")
	if err == nil || !strings.Contains(err.Error(), "503") || !strings.Contains(err.Error(), "temporarily unavailable") {
		t.Fatalf("GetDepartures() error = %v, want HTTP status and response body", err)
	}
}

func TestClientRejectsInvalidResponses(t *testing.T) {
	tests := []struct {
		name    string
		body    string
		wantErr string
	}{
		{name: "malformed JSON", body: `{`, wantErr: "decode IDFM"},
		{name: "missing delivery", body: `{}`, wantErr: "missing StopMonitoringDelivery"},
		{name: "SIRI error", body: `{"Siri":{"ServiceDelivery":{"StopMonitoringDelivery":[{"Status":"false","ErrorCondition":{"ErrorInformation":{"ErrorText":"bad stop"}}}]}}}`, wantErr: "bad stop"},
		{name: "invalid timestamp", body: `{"Siri":{"ServiceDelivery":{"StopMonitoringDelivery":[{"Status":"true","MonitoredStopVisit":[{"RecordedAtTime":"not-a-time"}]}]}}}`, wantErr: "RecordedAtTime"},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
				_, _ = w.Write([]byte(tt.body))
			}))
			defer server.Close()

			client := NewClient("secret-key", server.Client())
			client.BaseURL = server.URL
			_, err := client.GetDepartures(context.Background(), "ref")
			if err == nil || !strings.Contains(err.Error(), tt.wantErr) {
				t.Fatalf("GetDepartures() error = %v, want containing %q", err, tt.wantErr)
			}
		})
	}
}

func TestClientHonorsContext(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		_, _ = w.Write([]byte(`{"Siri":{"ServiceDelivery":{"StopMonitoringDelivery":[]}}}`))
	}))
	defer server.Close()

	ctx, cancel := context.WithCancel(context.Background())
	cancel()
	client := NewClient("secret-key", server.Client())
	client.BaseURL = server.URL
	_, err := client.GetDepartures(ctx, "ref")
	if !errors.Is(err, context.Canceled) {
		t.Fatalf("GetDepartures() error = %v, want context.Canceled", err)
	}
}
