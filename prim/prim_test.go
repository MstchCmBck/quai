package prim

import (
	"context"
	"fmt"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync"
	"testing"
)

const testStopMonitoringResponse = `{
  "Siri": {
    "ServiceDelivery": {
      "StopMonitoringDelivery": [
        {
          "MonitoredStopVisit": [
            {
              "MonitoredVehicleJourney": {
                "LineRef": {"value": "STIF:Line::C01728:"},
                "DestinationName": ["Goussainville"],
                "MonitoredCall": {
                  "DepartureStopAssignment": {
                    "ExpectedQuayRef": {"value": "STIF:StopPoint:Q:470739:"}
                  }
                }
              }
            },
            {
              "MonitoredVehicleJourney": {
                "LineRef": {"value": "IDFM:C01728"},
                "DestinationName": [],
                "MonitoredCall": {
                  "DestinationDisplay": ["MÉLÜN"],
                  "ArrivalStopAssignment": {
                    "ExpectedQuayRef": {"value": "STIF:StopPoint:Q:471656:"}
                  }
                }
              }
            }
          ]
        },
        {
          "MonitoredStopVisit": [
            {
              "MonitoredVehicleJourney": {
                "LineRef": {"value": "STIF:Line::C01728:"},
                "DestinationName": ["Goussainville"],
                "MonitoredCall": {
                  "DepartureStopAssignment": {
                    "ExpectedQuayRef": {"value": "STIF:StopPoint:Q:470739:"}
                  }
                }
              }
            }
          ]
        }
      ]
    }
  }
}`

func TestStopMonitoringRequestAndSIRIParsing(t *testing.T) {
	var requestCount int
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		requestCount++
		if r.Method != http.MethodGet {
			t.Errorf("method = %s, want GET", r.Method)
		}
		if r.URL.Path != "/marketplace/stop-monitoring" {
			t.Errorf("path = %s, want /marketplace/stop-monitoring", r.URL.Path)
		}
		if got := r.URL.Query().Get("MonitoringRef"); got != "STIF:StopArea:SP:47684:" {
			t.Errorf("MonitoringRef = %q", got)
		}
		if got := r.Header.Get("apikey"); got != "test-key" {
			t.Errorf("apikey = %q, want test-key", got)
		}
		if got := r.Header.Get("Accept"); got != "application/json" {
			t.Errorf("Accept = %q", got)
		}
		w.Header().Set("Content-Type", "application/json")
		_, _ = w.Write([]byte(testStopMonitoringResponse))
	}))
	defer server.Close()

	client := &Client{Client: server.Client(), BaseURL: server.URL + "/marketplace", APIKey: "test-key"}
	visits, err := client.StopMonitoring(context.Background(), "STIF:StopArea:SP:47684:")
	if err != nil {
		t.Fatalf("StopMonitoring() error = %v", err)
	}
	if requestCount != 1 {
		t.Fatalf("request count = %d, want 1", requestCount)
	}
	if len(visits) != 3 {
		t.Fatalf("visit count = %d, want 3", len(visits))
	}
	if got := visits[1].MonitoredVehicleJourney.MonitoredCall.DestinationDisplay[0]; got != "MÉLÜN" {
		t.Fatalf("fallback destination = %q", got)
	}
}

func TestResolveStopPointUniqueMatchNormalizesAndDeduplicates(t *testing.T) {
	requestCount := 0
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		requestCount++
		_, _ = w.Write([]byte(testStopMonitoringResponse))
	}))
	defer server.Close()
	client := &Client{Client: server.Client(), BaseURL: server.URL}

	got, err := client.ResolveStopPoint(
		context.Background(),
		[]string{"STIF:StopArea:SP:47684:", "STIF:StopArea:SP:47684:"},
		"stif:line::c01728:",
		"goussainville!",
		[]string{"STIF:StopPoint:Q:471656:", "STIF:StopPoint:Q:470739:", "STIF:StopPoint:Q:470739:"},
	)
	if err != nil {
		t.Fatalf("ResolveStopPoint() error = %v", err)
	}
	// Both destinations are present in the fixture. Requesting Goussainville
	// must select only its quay, despite the repeated visit and Melun visit.
	if got != "STIF:StopPoint:Q:470739:" {
		t.Fatalf("ResolveStopPoint() = %q, want Goussainville quay", got)
	}
	if requestCount != 1 {
		t.Fatalf("request count = %d, want 1 after ref deduplication", requestCount)
	}
}

func TestResolveStopPointUsesDestinationDisplayFallback(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		_, _ = w.Write([]byte(testStopMonitoringResponse))
	}))
	defer server.Close()
	client := &Client{Client: server.Client(), BaseURL: server.URL}

	got, err := client.ResolveStopPoint(context.Background(), []string{"zone"}, "C01728", "melun", []string{"STIF:StopPoint:Q:471656:"})
	if err != nil {
		t.Fatalf("ResolveStopPoint() error = %v", err)
	}
	if got != "STIF:StopPoint:Q:471656:" {
		t.Fatalf("ResolveStopPoint() = %q, want arrival quay fallback", got)
	}
}

func TestResolveStopPointNoMatchListsCandidates(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		_, _ = w.Write([]byte(`{"Siri":{"ServiceDelivery":{"StopMonitoringDelivery":[]}}}`))
	}))
	defer server.Close()
	client := &Client{Client: server.Client(), BaseURL: server.URL}

	_, err := client.ResolveStopPoint(context.Background(), []string{"zone"}, "C01728", "Unknown", []string{"STIF:StopPoint:Q:2:", "STIF:StopPoint:Q:1:"})
	if err == nil || !strings.Contains(err.Error(), "no StopPoint matches") || !strings.Contains(err.Error(), "STIF:StopPoint:Q:1:") || !strings.Contains(err.Error(), "STIF:StopPoint:Q:2:") {
		t.Fatalf("ResolveStopPoint() error = %v, want not-found with sorted candidates", err)
	}
}

func TestResolveStopPointRejectsMultipleMatches(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		_, _ = fmt.Fprint(w, `{
			"Siri": {
				"ServiceDelivery": {
					"StopMonitoringDelivery": [{
						"MonitoredStopVisit": [
							{"MonitoredVehicleJourney": {
								"LineRef": {"value": "C01728"},
								"DestinationName": ["Same"],
								"MonitoredCall": {"DepartureStopAssignment": {"ExpectedQuayRef": {"value": "STIF:StopPoint:Q:2:"}}}
							}},
							{"MonitoredVehicleJourney": {
								"LineRef": {"value": "C01728"},
								"DestinationName": ["Same"],
								"MonitoredCall": {"DepartureStopAssignment": {"ExpectedQuayRef": {"value": "STIF:StopPoint:Q:1:"}}}
							}}
						]
					}]
				}
			}
		}`)
	}))
	defer server.Close()
	client := &Client{Client: server.Client(), BaseURL: server.URL}

	_, err := client.ResolveStopPoint(context.Background(), []string{"zone"}, "C01728", "Same", []string{"STIF:StopPoint:Q:1:", "STIF:StopPoint:Q:2:"})
	if err == nil || !strings.Contains(err.Error(), "ambiguous") || !strings.Contains(err.Error(), "STIF:StopPoint:Q:1:") || !strings.Contains(err.Error(), "STIF:StopPoint:Q:2:") {
		t.Fatalf("ResolveStopPoint() error = %v, want ambiguity with matching IDs", err)
	}
}

func TestResolveStopPointRequiresDestinationWithoutRequest(t *testing.T) {
	var mu sync.Mutex
	requestCount := 0
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		mu.Lock()
		requestCount++
		mu.Unlock()
		_, _ = w.Write([]byte(testStopMonitoringResponse))
	}))
	defer server.Close()
	client := &Client{Client: server.Client(), BaseURL: server.URL}

	_, err := client.ResolveStopPoint(context.Background(), []string{"zone"}, "C01728", "", []string{"STIF:StopPoint:Q:1:"})
	if err == nil || !strings.Contains(err.Error(), "destination is required") {
		t.Fatalf("ResolveStopPoint() error = %v, want destination error", err)
	}
	if requestCount != 0 {
		t.Fatalf("request count = %d, want 0", requestCount)
	}
}

func TestStopMonitoringHTTPError(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		http.Error(w, "unavailable", http.StatusServiceUnavailable)
	}))
	defer server.Close()
	client := &Client{Client: server.Client(), BaseURL: server.URL}

	_, err := client.StopMonitoring(context.Background(), "zone")
	if err == nil || !strings.Contains(err.Error(), "503") {
		t.Fatalf("StopMonitoring() error = %v, want HTTP status", err)
	}
}
