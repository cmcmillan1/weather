// Package ingest orchestrates fetching from NWS, parsing, and storing.
package ingest

import (
	"context"
	"errors"
	"fmt"
	"log/slog"
	"time"

	"github.com/chris/weatherparser/internal/config"
	"github.com/chris/weatherparser/internal/model"
	"github.com/chris/weatherparser/internal/nws"
	"github.com/chris/weatherparser/internal/parse"
	"github.com/chris/weatherparser/internal/store"
)

// Store is what the ingester needs from persistence (satisfied by *store.Mongo).
type Store interface {
	EnsureIndexes(ctx context.Context) error
	UpsertStations(ctx context.Context, s []model.Station) (store.WriteResult, error)
	UpsertObservations(ctx context.Context, o []model.Observation) (store.WriteResult, error)
	UpsertForecastPeriods(ctx context.Context, p []model.ForecastPeriod) (store.WriteResult, error)
	LatestObservationTime(ctx context.Context, stationID string) (time.Time, bool, error)
	SyncAlerts(ctx context.Context, a []model.Alert, now time.Time) (store.WriteResult, int64, error)
}

// Service runs the sync jobs.
type Service struct {
	cfg   config.Config
	nws   *nws.Client
	store Store
	log   *slog.Logger
	now   func() time.Time

	point nws.PointProperties
}

func New(cfg config.Config, client *nws.Client, st Store, log *slog.Logger) *Service {
	return &Service{cfg: cfg, nws: client, store: st, log: log, now: time.Now}
}

// Init ensures indexes, resolves the forecast grid for the configured point,
// and refreshes station metadata.
func (s *Service) Init(ctx context.Context) error {
	if err := s.store.EnsureIndexes(ctx); err != nil {
		return err
	}
	pt, err := s.nws.Point(ctx, s.cfg.Latitude, s.cfg.Longitude)
	if err != nil {
		return fmt.Errorf("resolve point: %w", err)
	}
	if pt.GridID == "" {
		return errors.New("resolve point: response had no gridId")
	}
	s.point = pt
	s.log.Info("resolved point",
		"grid", parse.GridKey(pt.GridID, pt.GridX, pt.GridY),
		"city", pt.RelativeLocation.Properties.City,
		"state", pt.RelativeLocation.Properties.State)

	var stations []model.Station
	for _, id := range s.cfg.Stations {
		r, err := s.nws.Station(ctx, id)
		if err != nil {
			s.log.Warn("station metadata", "station", id, "err", err)
			continue
		}
		st, err := parse.Station(r, s.now())
		if err != nil {
			s.log.Warn("station metadata", "station", id, "err", err)
			continue
		}
		stations = append(stations, st)
	}
	res, err := s.store.UpsertStations(ctx, stations)
	if err != nil {
		return fmt.Errorf("store stations: %w", err)
	}
	s.log.Info("stations synced", "count", len(stations), "inserted", res.Inserted, "modified", res.Modified)
	return nil
}

// SyncObservations pulls new observations for every configured station.
// Stations are independent: one failing doesn't stop the others.
func (s *Service) SyncObservations(ctx context.Context) error {
	var errs []error
	for _, id := range s.cfg.Stations {
		if err := s.syncStation(ctx, id); err != nil {
			errs = append(errs, fmt.Errorf("%s: %w", id, err))
		}
	}
	return errors.Join(errs...)
}

func (s *Service) syncStation(ctx context.Context, stationID string) error {
	now := s.now()
	start := now.Add(-s.cfg.ObservationBackfill)
	if latest, ok, err := s.store.LatestObservationTime(ctx, stationID); err != nil {
		return fmt.Errorf("latest observation: %w", err)
	} else if ok {
		// Re-read the last hour: NWS sometimes backfills or corrects recent obs.
		start = latest.Add(-time.Hour)
	}

	feats, err := s.nws.Observations(ctx, stationID, start)
	if err != nil {
		return err
	}

	docs := make([]model.Observation, 0, len(feats))
	for _, f := range feats {
		o, warns, err := parse.Observation(f, now)
		if err != nil {
			s.log.Warn("skip observation", "station", stationID, "err", err)
			continue
		}
		for _, w := range warns {
			s.log.Debug("observation field", "id", o.ID, "warning", w)
		}
		docs = append(docs, o)
	}
	res, err := s.store.UpsertObservations(ctx, docs)
	if err != nil {
		return fmt.Errorf("store observations: %w", err)
	}
	s.log.Info("observations synced", "station", stationID, "since", start.UTC().Format(time.RFC3339),
		"fetched", len(feats), "inserted", res.Inserted, "modified", res.Modified)
	return nil
}

// SyncForecasts stores both the 12-hour and hourly forecasts.
func (s *Service) SyncForecasts(ctx context.Context) error {
	p := s.point
	var errs []error
	for _, kind := range []string{model.ForecastDaily, model.ForecastHourly} {
		fp, err := s.nws.Forecast(ctx, p.GridID, p.GridX, p.GridY, kind == model.ForecastHourly)
		if err != nil {
			errs = append(errs, fmt.Errorf("%s forecast: %w", kind, err))
			continue
		}
		periods, warns := parse.Forecast(p.GridID, p.GridX, p.GridY, kind, fp, s.now())
		for _, w := range warns {
			s.log.Debug("forecast field", "kind", kind, "warning", w)
		}
		res, err := s.store.UpsertForecastPeriods(ctx, periods)
		if err != nil {
			errs = append(errs, fmt.Errorf("store %s forecast: %w", kind, err))
			continue
		}
		s.log.Info("forecast synced", "kind", kind, "issued", fp.UpdateTime.UTC().Format(time.RFC3339),
			"periods", len(periods), "inserted", res.Inserted, "modified", res.Modified)
	}
	return errors.Join(errs...)
}

// SyncAlerts stores alerts active for the configured point.
func (s *Service) SyncAlerts(ctx context.Context) error {
	feats, err := s.nws.ActiveAlerts(ctx, s.cfg.Latitude, s.cfg.Longitude)
	if err != nil {
		return err
	}
	alerts := make([]model.Alert, 0, len(feats))
	for _, f := range feats {
		a, err := parse.Alert(f)
		if err != nil {
			s.log.Warn("skip alert", "err", err)
			continue
		}
		alerts = append(alerts, a)
	}
	res, deactivated, err := s.store.SyncAlerts(ctx, alerts, s.now())
	if err != nil {
		return err
	}
	s.log.Info("alerts synced", "active", len(alerts), "inserted", res.Inserted,
		"modified", res.Modified, "deactivated", deactivated)
	return nil
}

// RunOnce runs every job a single time.
func (s *Service) RunOnce(ctx context.Context) error {
	return errors.Join(s.SyncObservations(ctx), s.SyncForecasts(ctx), s.SyncAlerts(ctx))
}

// Run runs every job immediately, then on its own interval until ctx is cancelled.
func (s *Service) Run(ctx context.Context) {
	type job struct {
		name  string
		every time.Duration
		fn    func(context.Context) error
	}
	jobs := []job{
		{"observations", s.cfg.ObservationInterval, s.SyncObservations},
		{"forecasts", s.cfg.ForecastInterval, s.SyncForecasts},
		{"alerts", s.cfg.AlertInterval, s.SyncAlerts},
	}
	done := make(chan struct{})
	for _, j := range jobs {
		go func() {
			defer func() { done <- struct{}{} }()
			t := time.NewTicker(j.every)
			defer t.Stop()
			for {
				if err := j.fn(ctx); err != nil && ctx.Err() == nil {
					s.log.Error("sync failed", "job", j.name, "err", err)
				}
				select {
				case <-ctx.Done():
					return
				case <-t.C:
				}
			}
		}()
	}
	for range jobs {
		<-done
	}
}
