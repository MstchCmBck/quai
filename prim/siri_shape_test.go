package prim

import (
	"context"
	"net/http"
	"net/http/httptest"
	"testing"
)

func TestStopMonitoringParsesSingletonCollections(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		_, _ = w.Write([]byte(`{
			"Siri": {"ServiceDelivery": {"StopMonitoringDelivery": {
				"MonitoredStopVisit": {"MonitoredVehicleJourney": {
					"LineRef": {"value": "STIF:Line::C01728:"}
				}}}
			}}}
		}`))
	}))
	defer server.Close()
	client := &Client{Client: server.Client(), BaseURL: server.URL}

	visits, err := client.StopMonitoring(context.Background(), "zone")
	if err != nil {
		t.Fatalf("StopMonitoring() error = %v", err)
	}
	if len(visits) != 1 || visits[0].MonitoredVehicleJourney.LineRef.Value != "STIF:Line::C01728:" {
		t.Fatalf("visits = %#v, want one singleton visit", visits)
	}
}

func TestResolveStopPointParsesSIRIValueObjects(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		_, _ = w.Write([]byte(`{
			"Siri": {"ServiceDelivery": {"StopMonitoringDelivery": [{
				"MonitoredStopVisit": [{"MonitoredVehicleJourney": {
					"LineRef": {"value": "STIF:Line::C01728:"},
					"DestinationName": [{"value": "Goussainville"}],
					"MonitoredCall": {
						"DestinationDisplay": [{"value": "Goussainville"}],
						"DepartureStopAssignment": {"ExpectedQuayRef": {"value": "STIF:StopPoint:Q:470739:"}}
					}
				}}]
			}]}}
		}`))
	}))
	defer server.Close()
	client := &Client{Client: server.Client(), BaseURL: server.URL}

	got, err := client.ResolveStopPoint(
		context.Background(),
		[]string{"STIF:StopArea:SP:47684:"},
		"STIF:Line::C01728:",
		"Goussainville",
		[]string{"STIF:StopPoint:Q:470739:", "STIF:StopPoint:Q:471656:"},
	)
	if err != nil {
		t.Fatalf("ResolveStopPoint() error = %v", err)
	}
	if got != "STIF:StopPoint:Q:470739:" {
		t.Fatalf("ResolveStopPoint() = %q, want Goussainville quay", got)
	}
}
