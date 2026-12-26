package prim

import (
	"context"
	"net/http"
	"net/http/httptest"
	"testing"
)

func TestStopMonitoringStripsAPIKeyOnCrossHostRedirect(t *testing.T) {
	apiKeys := make(chan string, 1)
	target := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		apiKeys <- r.Header.Get("apikey")
		_, _ = w.Write([]byte(`{"Siri":{"ServiceDelivery":{"StopMonitoringDelivery":[]}}}`))
	}))
	defer target.Close()

	origin := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		http.Redirect(w, r, target.URL, http.StatusFound)
	}))
	defer origin.Close()

	client := &Client{Client: origin.Client(), BaseURL: origin.URL, APIKey: "test-key"}
	if _, err := client.StopMonitoring(context.Background(), "ref"); err != nil {
		t.Fatalf("StopMonitoring() error = %v", err)
	}
	if got := <-apiKeys; got != "" {
		t.Fatalf("redirected apikey = %q, want empty", got)
	}
}
