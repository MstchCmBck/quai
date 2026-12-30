package idfm

import (
	"context"
	"encoding/json/v2"
	"net/http"
	"strings"
	"testing"
	"time"

	"github.com/MstchCmBck/quai/departures"
)

func TestStopMonitoringUnknownLineRefFallback(t *testing.T) {
	p := newCharacterizationProvider(t)
	p.lines = characterizationLineRecords()
	body := strings.Replace(
		characterizationPrimStopMonitoringBody,
		"STIF:Line::line-1:",
		"STIF:Line::missing:",
		1,
	)
	requestCount := 0
	swapHTTPClientForTest(p, characterizationRoundTripFunc(func(r *http.Request) (*http.Response, error) {
		requestCount++
		return characterizationHTTPResponse(http.StatusOK, body), nil
	}))

	got, err := p.stopMonitoring(context.Background(), "STIF:StopArea:SP:42587:")
	if err != nil {
		t.Fatalf("stopMonitoring() error = %v", err)
	}
	if requestCount != 1 {
		t.Errorf("request count = %d, want 1", requestCount)
	}
	if len(got) != 1 {
		t.Fatalf("len(stopMonitoring()) = %d, want 1", len(got))
	}
	want := departures.Line{ID: "missing", Name: "unknown", Mode: "unknown"}
	if got[0].Line != want {
		t.Errorf("departure line = %#v, want unknown fallback %#v", got[0].Line, want)
	}
}

func TestParseTime(t *testing.T) {
	tests := []struct {
		name    string
		raw     string
		want    time.Time
		wantErr bool
	}{
		{
			name: "UTC",
			raw:  "2026-03-01T12:34:56Z",
			want: time.Date(2026, time.March, 1, 12, 34, 56, 0, time.UTC),
		},
		{
			name: "offset",
			raw:  "2026-03-01T12:34:56+02:00",
			want: time.Date(2026, time.March, 1, 10, 34, 56, 0, time.UTC),
		},
		{
			name: "fractional seconds",
			raw:  "2026-03-01T12:34:56.123456789Z",
			want: time.Date(2026, time.March, 1, 12, 34, 56, 123456789, time.UTC),
		},
		{
			name: "empty",
			raw:  "",
			want: time.Time{},
		},
		{
			name:    "garbage",
			raw:     "not-a-time",
			wantErr: true,
		},
		{
			name:    "invalid date and time",
			raw:     "2026-13-45T99:99:99Z",
			wantErr: true,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			got, err := parseTime(tt.raw)
			if tt.wantErr {
				if err == nil {
					t.Fatal("parseTime() error = nil, want error")
				}
				if !got.IsZero() {
					t.Errorf("parseTime() time = %v, want zero time", got)
				}
				if !strings.Contains(err.Error(), tt.raw) {
					t.Errorf("parseTime() error = %q, want offending value %q", err, tt.raw)
				}
				return
			}
			if err != nil {
				t.Fatalf("parseTime() error = %v", err)
			}
			if !got.Equal(tt.want) {
				t.Errorf("parseTime() time = %v, want %v", got, tt.want)
			}
		})
	}
}

func TestSiriCollectionUnmarshal(t *testing.T) {
	tests := []struct {
		name    string
		input   string
		want    []string
		wantNil bool
	}{
		{
			name:  "array",
			input: `[{"value":"A"},{"value":"B"}]`,
			want:  []string{"A", "B"},
		},
		{
			name:  "singleton object",
			input: `{"value":"A"}`,
			want:  []string{"A"},
		},
		{
			name:    "null",
			input:   `null`,
			wantNil: true,
		},
		{
			name:  "empty array",
			input: `[]`,
			want:  []string{},
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			var got siriCollection[reference]
			if err := json.Unmarshal([]byte(tt.input), &got); err != nil {
				t.Fatalf("json.Unmarshal() error = %v", err)
			}
			if tt.wantNil {
				if got != nil {
					t.Fatalf("json.Unmarshal() = %#v, want nil", got)
				}
				return
			}
			if len(got) != len(tt.want) {
				t.Fatalf("len(json.Unmarshal()) = %d, want %d", len(got), len(tt.want))
			}
			for i, want := range tt.want {
				if got[i].Value != want {
					t.Errorf("json.Unmarshal()[%d].Value = %q, want %q", i, got[i].Value, want)
				}
			}
		})
	}
}

func TestReferencesUnmarshal(t *testing.T) {
	tests := []struct {
		name    string
		input   string
		want    []string
		wantNil bool
	}{
		{name: "array", input: `["a","b"]`, want: []string{"a", "b"}},
		{name: "single value", input: `"a"`, want: []string{"a"}},
		{name: "null", input: `null`, wantNil: true},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			var got siriCollection[string]
			if err := json.Unmarshal([]byte(tt.input), &got); err != nil {
				t.Fatalf("json.Unmarshal() error = %v", err)
			}
			if tt.wantNil {
				if got != nil {
					t.Fatalf("json.Unmarshal() = %#v, want nil", got)
				}
				return
			}
			if len(got) != len(tt.want) {
				t.Fatalf("len(json.Unmarshal()) = %d, want %d", len(got), len(tt.want))
			}
			for i, want := range tt.want {
				if got[i] != want {
					t.Errorf("json.Unmarshal()[%d] = %q, want %q", i, got[i], want)
				}
			}
		})
	}
}

func TestUnmarshalSingleObjectStopMonitoringResponse(t *testing.T) {
	const payload = `{
		"Siri": {
			"ServiceDelivery": {
				"StopMonitoringDelivery": [
					{
						"MonitoredStopVisit": {
							"MonitoredVehicleJourney": {
								"DestinationName": {"value":"Melun"},
								"MonitoredCall": {
									"DestinationDisplay": {"value":"Melun"}
								},
								"VehicleFeatureRef": "MI09"
							}
						}
					}
				]
			}
		}
	}`

	var response stopMonitoringResponse
	if err := json.Unmarshal([]byte(payload), &response); err != nil {
		t.Fatalf("json.Unmarshal() error = %v", err)
	}
	deliveries := response.Siri.ServiceDelivery.StopMonitoringDelivery
	if len(deliveries) != 1 {
		t.Fatalf("len(StopMonitoringDelivery) = %d, want 1", len(deliveries))
	}
	visits := deliveries[0].MonitoredStopVisit
	if len(visits) != 1 {
		t.Fatalf("len(MonitoredStopVisit) = %d, want 1", len(visits))
	}
	journey := visits[0].MonitoredVehicleJourney
	if len(journey.DestinationName) == 0 {
		t.Fatal("destination name is unknown")
	}
	if got := journey.DestinationName[0].Value; got != "Melun" {
		t.Errorf("DestinationName[0].Value = %q, want %q", got, "Melun")
	}
	if len(journey.VehicleFeatureRef) == 0 {
		t.Fatal("vehicle feature is none")
	}
	if got := journey.VehicleFeatureRef[0]; got != "MI09" {
		t.Errorf("VehicleFeatureRef[0] = %q, want %q", got, "MI09")
	}
	if len(journey.MonitoredCall.DestinationDisplay) != 1 ||
		journey.MonitoredCall.DestinationDisplay[0].Value != "Melun" {
		t.Errorf("DestinationDisplay = %#v, want one Melun reference", journey.MonitoredCall.DestinationDisplay)
	}
}

func TestUnmarshalArrayStopMonitoringResponse(t *testing.T) {
	const payload = `{
		"Siri": {
			"ServiceDelivery": {
				"StopMonitoringDelivery": [
					{
						"MonitoredStopVisit": [
							{
								"MonitoredVehicleJourney": {
									"DestinationName": [{"value":"Melun"}],
									"MonitoredCall": {
										"DestinationDisplay": [{"value":"Melun"}]
									},
									"VehicleFeatureRef": ["MI09"]
								}
							},
							{
								"MonitoredVehicleJourney": {
									"DestinationName": [{"value":"Paris"}],
									"MonitoredCall": {
										"DestinationDisplay": [{"value":"Paris"}]
									},
									"VehicleFeatureRef": ["MI10"]
								}
							}
						]
					}
				]
			}
		}
	}`

	var response stopMonitoringResponse
	if err := json.Unmarshal([]byte(payload), &response); err != nil {
		t.Fatalf("json.Unmarshal() error = %v", err)
	}
	deliveries := response.Siri.ServiceDelivery.StopMonitoringDelivery
	if len(deliveries) != 1 {
		t.Fatalf("len(StopMonitoringDelivery) = %d, want 1", len(deliveries))
	}
	visits := deliveries[0].MonitoredStopVisit
	want := []struct {
		destination string
		feature     string
	}{
		{destination: "Melun", feature: "MI09"},
		{destination: "Paris", feature: "MI10"},
	}
	if len(visits) != len(want) {
		t.Fatalf("len(MonitoredStopVisit) = %d, want %d", len(visits), len(want))
	}
	for i, wantVisit := range want {
		journey := visits[i].MonitoredVehicleJourney
		if len(journey.DestinationName) != 1 || journey.DestinationName[0].Value != wantVisit.destination {
			t.Errorf("visit %d DestinationName = %#v, want %q", i, journey.DestinationName, wantVisit.destination)
		}
		if len(journey.VehicleFeatureRef) != 1 || journey.VehicleFeatureRef[0] != wantVisit.feature {
			t.Errorf("visit %d VehicleFeatureRef = %#v, want %q", i, journey.VehicleFeatureRef, wantVisit.feature)
		}
	}
}
