package ingest

import (
	"context"
	"io"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"sync"
	"testing"
	"time"

	"github.com/chris/weatherparser/internal/config"
	"github.com/chris/weatherparser/internal/model"
	"github.com/chris/weatherparser/internal/nws"
	"github.com/chris/weatherparser/internal/store"
)

// memStore is an in-memory Store keyed like the real one.
type memStore struct {
	mu        sync.Mutex
	stations  map[string]model.Station
	obs       map[string]model.Observation
	forecasts map[string]model.ForecastPeriod
	alerts    map[string]model.Alert
}

func newMem() *memStore {
	return &memStore{
		stations: map[string]model.Station{}, obs: map[string]model.Observation{},
		forecasts: map[string]model.ForecastPeriod{}, alerts: map[string]model.Alert{},
	}
}

func put[T any](m map[string]T, docs []T, id func(T) string) store.WriteResult {
	var r store.WriteResult
	for _, d := range docs {
		if _, ok := m[id(d)]; ok {
			r.Modified++
		} else {
			r.Inserted++
		}
		m[id(d)] = d
	}
	return r
}

func (m *memStore) EnsureIndexes(context.Context) error { return nil }
func (m *memStore) UpsertStations(_ context.Context, s []model.Station) (store.WriteResult, error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	return put(m.stations, s, func(x model.Station) string { return x.ID }), nil
}
func (m *memStore) UpsertObservations(_ context.Context, o []model.Observation) (store.WriteResult, error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	return put(m.obs, o, func(x model.Observation) string { return x.ID }), nil
}
func (m *memStore) UpsertForecastPeriods(_ context.Context, p []model.ForecastPeriod) (store.WriteResult, error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	return put(m.forecasts, p, func(x model.ForecastPeriod) string { return x.ID }), nil
}
func (m *memStore) LatestObservationTime(_ context.Context, id string) (time.Time, bool, error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	var latest time.Time
	for _, o := range m.obs {
		if o.StationID == id && o.ObservedAt.After(latest) {
			latest = o.ObservedAt
		}
	}
	return latest, !latest.IsZero(), nil
}
func (m *memStore) SyncAlerts(_ context.Context, a []model.Alert, _ time.Time) (store.WriteResult, int64, error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	seen := map[string]bool{}
	for _, x := range a {
		seen[x.ID] = true
	}
	var deact int64
	for id, x := range m.alerts {
		if x.Active && !seen[id] {
			x.Active = false
			m.alerts[id] = x
			deact++
		}
	}
	return put(m.alerts, a, func(x model.Alert) string { return x.ID }), deact, nil
}

func fixture(t *testing.T, name string) []byte {
	t.Helper()
	b, err := os.ReadFile(filepath.Join("..", "..", "testdata", name))
	if err != nil {
		t.Fatal(err)
	}
	return b
}

// fakeNWS serves the fixtures; alertsBody can be swapped between runs.
func fakeNWS(t *testing.T) (*httptest.Server, *[]byte, *[]string) {
	alerts := fixture(t, "alerts_active.json")
	var obsStarts []string
	var mu sync.Mutex
	routes := map[string][]byte{
		"/points/38.6270,-90.1994":              fixture(t, "points.json"),
		"/stations/KSTL":                        fixture(t, "station_KSTL.json"),
		"/stations/KSTL/observations":           fixture(t, "observations_KSTL.json"),
		"/gridpoints/LSX/90,74/forecast":        fixture(t, "forecast_daily.json"),
		"/gridpoints/LSX/90,74/forecast/hourly": fixture(t, "forecast_hourly.json"),
	}
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		mu.Lock()
		defer mu.Unlock()
		if r.URL.Path == "/alerts/active" {
			w.Write(alerts)
			return
		}
		if r.URL.Path == "/stations/KSTL/observations" {
			obsStarts = append(obsStarts, r.URL.Query().Get("start"))
		}
		b, ok := routes[r.URL.Path]
		if !ok {
			w.WriteHeader(http.StatusNotFound)
			w.Write([]byte(`{"title":"Not Found"}`))
			return
		}
		w.Write(b)
	}))
	t.Cleanup(srv.Close)
	return srv, &alerts, &obsStarts
}

func TestEndToEnd(t *testing.T) {
	srv, alerts, obsStarts := fakeNWS(t)
	cfg := config.Config{
		BaseURL: srv.URL, UserAgent: "test (t@example.com)",
		Latitude: 38.627, Longitude: -90.1994,
		Stations:            []string{"KSTL"},
		ObservationBackfill: 7 * 24 * time.Hour,
	}
	mem := newMem()
	log := slog.New(slog.NewTextHandler(io.Discard, nil))
	svc := New(cfg, nws.NewClient(srv.URL, cfg.UserAgent, time.Second, nws.WithBackoff(time.Millisecond)), mem, log)
	fixed := time.Date(2026, 11, 28, 10, 30, 0, 0, time.UTC)
	svc.now = func() time.Time { return fixed }

	ctx := context.Background()
	if err := svc.Init(ctx); err != nil {
		t.Fatal(err)
	}
	if err := svc.RunOnce(ctx); err != nil {
		t.Fatal(err)
	}

	if len(mem.stations) != 1 || len(mem.obs) != 2 || len(mem.forecasts) != 4 || len(mem.alerts) != 1 {
		t.Fatalf("stations=%d obs=%d forecasts=%d alerts=%d",
			len(mem.stations), len(mem.obs), len(mem.forecasts), len(mem.alerts))
	}
	if (*obsStarts)[0] != "2026-11-21T10:30:00Z" {
		t.Errorf("first run start = %q, want 7-day backfill", (*obsStarts)[0])
	}

	// Second run: incremental from latest stored obs minus 1h; alert expired from the feed.
	*alerts = []byte(`{"type":"FeatureCollection","features":[]}`)
	if err := svc.RunOnce(ctx); err != nil {
		t.Fatal(err)
	}
	if (*obsStarts)[1] != "2026-11-28T08:51:00Z" {
		t.Errorf("second run start = %q, want latest-1h", (*obsStarts)[1])
	}
	if len(mem.obs) != 2 {
		t.Errorf("re-ingest should be idempotent, obs = %d", len(mem.obs))
	}
	for _, a := range mem.alerts {
		if a.Active {
			t.Errorf("alert %s should be inactive", a.ID)
		}
	}
}

func TestOneBadStationDoesNotBlockOthers(t *testing.T) {
	srv, _, _ := fakeNWS(t)
	cfg := config.Config{
		BaseURL: srv.URL, UserAgent: "test", Latitude: 38.627, Longitude: -90.1994,
		Stations: []string{"ZZZZ", "KSTL"}, ObservationBackfill: time.Hour,
	}
	mem := newMem()
	svc := New(cfg, nws.NewClient(srv.URL, "test", time.Second), mem, slog.New(slog.NewTextHandler(io.Discard, nil)))
	err := svc.SyncObservations(context.Background())
	if err == nil {
		t.Error("expected error for ZZZZ")
	}
	if len(mem.obs) != 2 {
		t.Errorf("KSTL obs = %d, want 2", len(mem.obs))
	}
}
