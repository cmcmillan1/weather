package nws

import (
	"context"
	"errors"
	"net/http"
	"net/http/httptest"
	"sync/atomic"
	"testing"
	"time"
)

const ua = "weatherparser-test (test@example.com)"

func TestHeadersAndPointPath(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Header.Get("User-Agent") != ua {
			t.Errorf("User-Agent = %q", r.Header.Get("User-Agent"))
		}
		if r.Header.Get("Accept") != "application/geo+json" {
			t.Errorf("Accept = %q", r.Header.Get("Accept"))
		}
		if r.URL.Path != "/points/38.6270,-90.1994" {
			t.Errorf("path = %q", r.URL.Path)
		}
		w.Write([]byte(`{"properties":{"gridId":"LSX","gridX":90,"gridY":74}}`))
	}))
	defer srv.Close()

	c := NewClient(srv.URL, ua, time.Second)
	p, err := c.Point(context.Background(), 38.627, -90.19940001)
	if err != nil {
		t.Fatal(err)
	}
	if p.GridID != "LSX" || p.GridX != 90 || p.GridY != 74 {
		t.Errorf("point = %+v", p)
	}
}

func TestRetriesOn5xx(t *testing.T) {
	var calls atomic.Int32
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if calls.Add(1) < 3 {
			w.WriteHeader(http.StatusServiceUnavailable)
			return
		}
		w.Write([]byte(`{"features":[]}`))
	}))
	defer srv.Close()

	c := NewClient(srv.URL, ua, time.Second, WithBackoff(time.Millisecond))
	if _, err := c.ActiveAlerts(context.Background(), 38.627, -90.1994); err != nil {
		t.Fatal(err)
	}
	if calls.Load() != 3 {
		t.Errorf("calls = %d, want 3", calls.Load())
	}
}

func TestNoRetryOn404AndProblemDetail(t *testing.T) {
	var calls atomic.Int32
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		calls.Add(1)
		w.Header().Set("Content-Type", "application/problem+json")
		w.WriteHeader(http.StatusNotFound)
		w.Write([]byte(`{"title":"Not Found","detail":"Station ZZZZ not found","correlationId":"abc"}`))
	}))
	defer srv.Close()

	c := NewClient(srv.URL, ua, time.Second, WithBackoff(time.Millisecond))
	_, err := c.Station(context.Background(), "ZZZZ")
	var apiErr *APIError
	if !errors.As(err, &apiErr) {
		t.Fatalf("err = %v, want *APIError", err)
	}
	if apiErr.StatusCode != 404 || apiErr.Detail != "Station ZZZZ not found" || apiErr.CorrelationID != "abc" {
		t.Errorf("apiErr = %+v", apiErr)
	}
	if calls.Load() != 1 {
		t.Errorf("calls = %d, want 1 (no retry)", calls.Load())
	}
}

func TestGivesUpAfterMaxRetries(t *testing.T) {
	var calls atomic.Int32
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		calls.Add(1)
		w.WriteHeader(http.StatusBadGateway)
	}))
	defer srv.Close()

	c := NewClient(srv.URL, ua, time.Second, WithBackoff(time.Millisecond), WithRetries(2))
	if _, err := c.Forecast(context.Background(), "LSX", 90, 74, true); err == nil {
		t.Fatal("expected error")
	}
	if calls.Load() != 3 {
		t.Errorf("calls = %d, want 3", calls.Load())
	}
}

func TestObservationsQuery(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path != "/stations/KSTL/observations" {
			t.Errorf("path = %q", r.URL.Path)
		}
		if got := r.URL.Query().Get("start"); got != "2026-11-28T09:00:00Z" {
			t.Errorf("start = %q", got)
		}
		if r.URL.Query().Get("limit") != "500" {
			t.Errorf("limit = %q", r.URL.Query().Get("limit"))
		}
		w.Write([]byte(`{"features":[]}`))
	}))
	defer srv.Close()

	c := NewClient(srv.URL, ua, time.Second)
	start := time.Date(2026, 11, 28, 3, 0, 0, 0, time.FixedZone("CST", -6*3600))
	if _, err := c.Observations(context.Background(), "KSTL", start); err != nil {
		t.Fatal(err)
	}
}
