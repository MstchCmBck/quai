package idfm

import (
	"context"
	"net/http"
	"net/http/httptest"
	"testing"
)

const emptyStopMonitoringResponse = `{"Siri":{"ServiceDelivery":{"StopMonitoringDelivery":[]}}}`

func TestStopMonitoringStripsAPIKeyOnCrossHostRedirect(t *testing.T) {
	apiKeys := make(chan string, 1)
	target := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		apiKeys <- r.Header.Get("apikey")
		_, _ = w.Write([]byte(emptyStopMonitoringResponse))
	}))
	defer target.Close()

	origin := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		http.Redirect(w, r, target.URL, http.StatusFound)
	}))
	defer origin.Close()

	client := NewClient("secret-key", origin.Client())
	client.BaseURL = origin.URL
	if _, err := client.StopMonitoring(context.Background(), "ref"); err != nil {
		t.Fatalf("StopMonitoring() error = %v", err)
	}
	if got := <-apiKeys; got != "" {
		t.Fatalf("redirected apikey = %q, want empty", got)
	}
}

func TestStopMonitoringKeepsAPIKeyOnSameHostRedirect(t *testing.T) {
	apiKeys := make(chan string, 1)
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path == stopMonitoringPath {
			http.Redirect(w, r, "/final", http.StatusFound)
			return
		}
		apiKeys <- r.Header.Get("apikey")
		_, _ = w.Write([]byte(emptyStopMonitoringResponse))
	}))
	defer server.Close()

	client := NewClient("secret-key", server.Client())
	client.BaseURL = server.URL
	if _, err := client.StopMonitoring(context.Background(), "ref"); err != nil {
		t.Fatalf("StopMonitoring() error = %v", err)
	}
	if got := <-apiKeys; got != "secret-key" {
		t.Fatalf("same-host redirected apikey = %q, want secret-key", got)
	}
}
