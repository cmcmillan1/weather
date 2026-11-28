// Command weatherparser ingests NWS weather data for St. Louis into MongoDB.
//
//	NWS_USER_AGENT="weatherparser (you@example.com)" go run ./cmd/weatherparser          # run continuously
//	NWS_USER_AGENT="weatherparser (you@example.com)" go run ./cmd/weatherparser -once    # one pass, then exit
package main

import (
	"context"
	"flag"
	"fmt"
	"log/slog"
	"os"
	"os/signal"
	"syscall"
	"time"

	"github.com/chris/weatherparser/internal/config"
	"github.com/chris/weatherparser/internal/ingest"
	"github.com/chris/weatherparser/internal/nws"
	"github.com/chris/weatherparser/internal/store"
)

func main() {
	once := flag.Bool("once", false, "run each sync once and exit")
	debug := flag.Bool("debug", false, "log per-field parse warnings")
	flag.Parse()

	level := slog.LevelInfo
	if *debug {
		level = slog.LevelDebug
	}
	log := slog.New(slog.NewJSONHandler(os.Stdout, &slog.HandlerOptions{Level: level}))

	if err := run(*once, log); err != nil {
		log.Error("fatal", "err", err)
		os.Exit(1)
	}
}

func run(once bool, log *slog.Logger) error {
	cfg, err := config.Load()
	if err != nil {
		return fmt.Errorf("config: %w", err)
	}

	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer stop()

	connectCtx, cancel := context.WithTimeout(ctx, 15*time.Second)
	defer cancel()
	db, err := store.Connect(connectCtx, cfg.MongoURI, cfg.MongoDB)
	if err != nil {
		return err
	}
	defer func() {
		closeCtx, c := context.WithTimeout(context.Background(), 5*time.Second)
		defer c()
		_ = db.Close(closeCtx)
	}()

	client := nws.NewClient(cfg.BaseURL, cfg.UserAgent, cfg.HTTPTimeout)
	svc := ingest.New(cfg, client, db, log)
	if err := svc.Init(ctx); err != nil {
		return err
	}

	if once {
		return svc.RunOnce(ctx)
	}
	log.Info("running", "stations", cfg.Stations,
		"obsEvery", cfg.ObservationInterval.String(),
		"forecastEvery", cfg.ForecastInterval.String(),
		"alertsEvery", cfg.AlertInterval.String())
	svc.Run(ctx)
	log.Info("shutdown")
	return nil
}
