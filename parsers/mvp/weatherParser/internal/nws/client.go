package nws

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"strconv"
	"strings"
	"time"
)

// Client talks to api.weather.gov.
type Client struct {
	baseURL    string
	userAgent  string
	http       *http.Client
	maxRetries int
	backoff    time.Duration // base delay; doubles each retry
}

// Option customizes a Client.
type Option func(*Client)

func WithHTTPClient(h *http.Client) Option { return func(c *Client) { c.http = h } }
func WithRetries(n int) Option             { return func(c *Client) { c.maxRetries = n } }
func WithBackoff(d time.Duration) Option   { return func(c *Client) { c.backoff = d } }

// NewClient builds a client. userAgent must identify the app and a contact.
func NewClient(baseURL, userAgent string, timeout time.Duration, opts ...Option) *Client {
	c := &Client{
		baseURL:    strings.TrimRight(baseURL, "/"),
		userAgent:  userAgent,
		http:       &http.Client{Timeout: timeout},
		maxRetries: 3,
		backoff:    2 * time.Second,
	}
	for _, o := range opts {
		o(c)
	}
	return c
}

// APIError is returned for non-2xx responses. NWS sends application/problem+json.
type APIError struct {
	StatusCode    int
	URL           string
	Title         string `json:"title"`
	Detail        string `json:"detail"`
	CorrelationID string `json:"correlationId"`
}

func (e *APIError) Error() string {
	msg := fmt.Sprintf("nws: %s: HTTP %d", e.URL, e.StatusCode)
	if e.Title != "" {
		msg += ": " + e.Title
	}
	if e.Detail != "" {
		msg += " (" + e.Detail + ")"
	}
	return msg
}

func retryable(status int) bool {
	return status == http.StatusTooManyRequests || status >= 500
}

// get fetches path (relative to baseURL, or an absolute api URL) into out.
func (c *Client) get(ctx context.Context, path string, q url.Values, out any) error {
	u := path
	if !strings.HasPrefix(path, "http://") && !strings.HasPrefix(path, "https://") {
		u = c.baseURL + path
	}
	if len(q) > 0 {
		u += "?" + q.Encode()
	}

	var lastErr error
	for attempt := 0; attempt <= c.maxRetries; attempt++ {
		if attempt > 0 {
			delay := c.backoff << (attempt - 1)
			var apiErr *APIError
			if errors.As(lastErr, &apiErr) && apiErr.StatusCode == http.StatusTooManyRequests {
				delay = max(delay, 5*time.Second)
			}
			select {
			case <-ctx.Done():
				return ctx.Err()
			case <-time.After(delay):
			}
		}

		retry, err := c.do(ctx, u, out)
		if err == nil {
			return nil
		}
		lastErr = err
		if !retry {
			return err
		}
	}
	return fmt.Errorf("after %d retries: %w", c.maxRetries, lastErr)
}

func (c *Client) do(ctx context.Context, u string, out any) (retry bool, err error) {
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, u, nil)
	if err != nil {
		return false, err
	}
	req.Header.Set("User-Agent", c.userAgent)
	req.Header.Set("Accept", "application/geo+json")

	resp, err := c.http.Do(req)
	if err != nil {
		if ctx.Err() != nil {
			return false, ctx.Err()
		}
		return true, fmt.Errorf("nws: %s: %w", u, err) // network errors are worth retrying
	}
	defer resp.Body.Close()

	body, err := io.ReadAll(io.LimitReader(resp.Body, 32<<20))
	if err != nil {
		return true, fmt.Errorf("nws: reading %s: %w", u, err)
	}

	if resp.StatusCode < 200 || resp.StatusCode > 299 {
		apiErr := &APIError{StatusCode: resp.StatusCode, URL: u}
		_ = json.Unmarshal(body, apiErr)
		apiErr.StatusCode, apiErr.URL = resp.StatusCode, u
		return retryable(resp.StatusCode), apiErr
	}

	if err := json.Unmarshal(body, out); err != nil {
		return false, fmt.Errorf("nws: decoding %s: %w", u, err)
	}
	return false, nil
}

// Point resolves a lat/lon to its forecast office grid. NWS rejects more than
// 4 decimal places (it redirects), so coordinates are rounded.
func (c *Client) Point(ctx context.Context, lat, lon float64) (PointProperties, error) {
	var r PointResponse
	err := c.get(ctx, fmt.Sprintf("/points/%.4f,%.4f", lat, lon), nil, &r)
	return r.Properties, err
}

// Station returns metadata for one observation station.
func (c *Client) Station(ctx context.Context, id string) (StationResponse, error) {
	var r StationResponse
	err := c.get(ctx, "/stations/"+url.PathEscape(id), nil, &r)
	return r, err
}

// Observations returns observations for a station at or after start, newest first.
func (c *Client) Observations(ctx context.Context, stationID string, start time.Time) ([]ObservationFeature, error) {
	q := url.Values{}
	if !start.IsZero() {
		q.Set("start", start.UTC().Format(time.RFC3339))
	}
	q.Set("limit", strconv.Itoa(500)) // API maximum
	var r ObservationCollection
	err := c.get(ctx, "/stations/"+url.PathEscape(stationID)+"/observations", q, &r)
	return r.Features, err
}

// Forecast returns the 12-hour (hourly=false) or hourly forecast for a grid cell.
func (c *Client) Forecast(ctx context.Context, gridID string, x, y int, hourly bool) (ForecastProperties, error) {
	path := fmt.Sprintf("/gridpoints/%s/%d,%d/forecast", url.PathEscape(gridID), x, y)
	if hourly {
		path += "/hourly"
	}
	var r ForecastResponse
	err := c.get(ctx, path, nil, &r)
	return r.Properties, err
}

// ActiveAlerts returns alerts currently in effect for a point.
func (c *Client) ActiveAlerts(ctx context.Context, lat, lon float64) ([]AlertFeature, error) {
	q := url.Values{}
	q.Set("point", fmt.Sprintf("%.4f,%.4f", lat, lon))
	var r AlertCollection
	err := c.get(ctx, "/alerts/active", q, &r)
	return r.Features, err
}
