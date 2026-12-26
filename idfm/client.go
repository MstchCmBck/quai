package idfm

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"strings"
	"time"
)

const (
	// DefaultBaseURL is the Île-de-France Mobilités PRIM API host.
	DefaultBaseURL     = "https://prim.iledefrance-mobilites.fr"
	stopMonitoringPath = "/marketplace/stop-monitoring"
	defaultHTTPTimeout = 30 * time.Second
)

var (
	// ErrAPIKeyRequired indicates that a request was attempted without an API key.
	ErrAPIKeyRequired = errors.New("IDFM API key is required")
	// ErrMonitoringRefRequired indicates that a request was attempted without a stop reference.
	ErrMonitoringRefRequired = errors.New("IDFM monitoring reference is required")
)

// Client calls the IDFM PRIM API. BaseURL and HTTPClient are exported so tests
// and applications can use a custom endpoint or transport.
type Client struct {
	APIKey     string
	BaseURL    string
	HTTPClient *http.Client
}

// NewClient creates an IDFM client. The optional HTTP client defaults to a
// client with a 30-second timeout. At most one HTTP client should be supplied.
func NewClient(apiKey string, httpClients ...*http.Client) *Client {
	var httpClient *http.Client
	if len(httpClients) > 0 {
		httpClient = httpClients[0]
	}
	return &Client{
		APIKey:     apiKey,
		BaseURL:    DefaultBaseURL,
		HTTPClient: httpClient,
	}
}

// withAPIKeyRedirectProtection returns a shallow client copy that does not
// forward the API key to a different host or scheme. It retains the standard
// redirect limit when the caller did not provide a CheckRedirect function.
func withAPIKeyRedirectProtection(client *http.Client) *http.Client {
	if client == nil {
		client = &http.Client{Timeout: defaultHTTPTimeout}
	}
	configured := *client
	checkRedirect := configured.CheckRedirect
	apiKeyAllowed := true
	configured.CheckRedirect = func(req *http.Request, via []*http.Request) error {
		stripAPIKey := false
		if len(via) > 0 {
			previous := via[len(via)-1]
			if req.URL.Host != via[0].URL.Host || req.URL.Scheme != via[0].URL.Scheme ||
				req.URL.Host != previous.URL.Host || req.URL.Scheme != previous.URL.Scheme {
				apiKeyAllowed = false
			}
			stripAPIKey = !apiKeyAllowed
		}
		if stripAPIKey {
			req.Header.Del("apikey")
		}
		if checkRedirect != nil {
			if err := checkRedirect(req, via); err != nil {
				return err
			}
		} else if len(via) >= 10 {
			return errors.New("stopped after 10 redirects")
		}
		// net/http copies initial headers on every redirect; do not let a
		// callback or a later hop restore the key after a cross-origin redirect.
		if stripAPIKey {
			req.Header.Del("apikey")
		}
		return nil
	}
	return &configured
}

// GetDepartures returns the next departures for monitoringRef. The optional
// lineRef restricts the response to one IDFM line reference.
func (c *Client) GetDepartures(ctx context.Context, monitoringRef string, lineRef ...string) ([]Departure, error) {
	response, err := c.StopMonitoring(ctx, monitoringRef, lineRef...)
	if err != nil {
		return nil, err
	}
	return response.Departures()
}

// Departures is an abbreviated form of GetDepartures.
func (c *Client) Departures(ctx context.Context, monitoringRef string, lineRef ...string) ([]Departure, error) {
	return c.GetDepartures(ctx, monitoringRef, lineRef...)
}

// StopMonitoring performs the IDFM IVTR Requête Unitaire request and returns
// the decoded SIRI Lite response. The optional lineRef is sent as LineRef.
func (c *Client) StopMonitoring(ctx context.Context, monitoringRef string, lineRef ...string) (*StopMonitoringResponse, error) {
	if c == nil {
		return nil, fmt.Errorf("IDFM client is nil")
	}
	if ctx == nil {
		return nil, fmt.Errorf("IDFM stop monitoring context is nil")
	}
	if strings.TrimSpace(c.APIKey) == "" {
		return nil, ErrAPIKeyRequired
	}
	monitoringRef = strings.TrimSpace(monitoringRef)
	if monitoringRef == "" {
		return nil, ErrMonitoringRefRequired
	}
	if len(lineRef) > 1 {
		return nil, fmt.Errorf("IDFM stop monitoring accepts at most one LineRef")
	}

	baseURL := c.BaseURL
	if baseURL == "" {
		baseURL = DefaultBaseURL
	}
	endpoint, err := url.Parse(baseURL)
	if err != nil {
		return nil, fmt.Errorf("parse IDFM base URL: %w", err)
	}
	if endpoint.Scheme == "" || endpoint.Host == "" {
		return nil, fmt.Errorf("invalid IDFM base URL %q", baseURL)
	}
	endpoint.Path = strings.TrimRight(endpoint.Path, "/") + stopMonitoringPath
	endpoint.RawPath = ""
	query := endpoint.Query()
	query.Set("MonitoringRef", monitoringRef)
	query.Del("LineRef")
	if len(lineRef) == 1 && strings.TrimSpace(lineRef[0]) != "" {
		query.Set("LineRef", strings.TrimSpace(lineRef[0]))
	}
	endpoint.RawQuery = query.Encode()

	req, err := http.NewRequestWithContext(ctx, http.MethodGet, endpoint.String(), nil)
	if err != nil {
		return nil, fmt.Errorf("create IDFM stop monitoring request: %w", err)
	}
	req.Header.Set("Accept", "application/json")
	req.Header.Set("apikey", strings.TrimSpace(c.APIKey))

	httpClient := withAPIKeyRedirectProtection(c.HTTPClient)
	resp, err := httpClient.Do(req)
	if err != nil {
		return nil, fmt.Errorf("IDFM stop monitoring request: %w", err)
	}
	defer resp.Body.Close()

	if resp.StatusCode < http.StatusOK || resp.StatusCode >= http.StatusMultipleChoices {
		status := resp.Status
		if status == "" {
			status = fmt.Sprintf("%d %s", resp.StatusCode, http.StatusText(resp.StatusCode))
		}
		body, _ := io.ReadAll(io.LimitReader(resp.Body, 4096))
		message := strings.TrimSpace(string(body))
		if message != "" {
			return nil, fmt.Errorf("IDFM stop monitoring: HTTP %s: %s", status, message)
		}
		return nil, fmt.Errorf("IDFM stop monitoring: HTTP %s", status)
	}

	decoder := json.NewDecoder(resp.Body)
	var response *StopMonitoringResponse
	if err := decoder.Decode(&response); err != nil {
		return nil, fmt.Errorf("decode IDFM stop monitoring response: %w", err)
	}
	if response == nil {
		return nil, fmt.Errorf("decode IDFM stop monitoring response: response is null")
	}
	var extra json.RawMessage
	if err := decoder.Decode(&extra); err != io.EOF {
		if err == nil {
			return nil, fmt.Errorf("decode IDFM stop monitoring response: multiple JSON values")
		}
		return nil, fmt.Errorf("decode IDFM stop monitoring response: %w", err)
	}
	return response, nil
}
