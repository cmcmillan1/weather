// Package config loads runtime settings from environment variables.
package config

import (
	"errors"
	"fmt"
	"os"
	"strconv"
	"strings"
	"time"
)

// Config holds all runtime settings for the ingester.
type Config struct {
	MongoURI string
	MongoDB  string

	// NWS asks every client to send a User-Agent that identifies the app and
	// gives a contact, e.g. "weatherparser (you@example.com)".
	UserAgent string
	BaseURL   string

	// Point used to resolve the forecast grid and active alerts.
	Latitude  float64
	Longitude float64

	// Observation stations to ingest (ICAO ids).
	Stations []string

	ObservationInterval time.Duration
	ForecastInterval    time.Duration
	AlertInterval       time.Duration

	// How far back to pull observations for a station with nothing stored yet.
	// NWS keeps roughly the last 7 days.
	ObservationBackfill time.Duration

	HTTPTimeout time.Duration
}

// Defaults target downtown St. Louis and the three main metro airports:
// KSTL (Lambert), KSUS (Spirit of St. Louis, Chesterfield), KCPS (St. Louis Downtown, Cahokia).
func defaults() Config {
	return Config{
		MongoURI:            "mongodb://localhost:27017",
		MongoDB:             "weather",
		BaseURL:             "https://api.weather.gov",
		Latitude:            38.6270,
		Longitude:           -90.1994,
		Stations:            []string{"KSTL", "KSUS", "KCPS"},
		ObservationInterval: 10 * time.Minute,
		ForecastInterval:    time.Hour,
		AlertInterval:       5 * time.Minute,
		ObservationBackfill: 7 * 24 * time.Hour,
		HTTPTimeout:         30 * time.Second,
	}
}

// Load reads configuration from the environment, falling back to defaults.
func Load() (Config, error) {
	return load(os.Getenv)
}

func load(getenv func(string) string) (Config, error) {
	c := defaults()
	var errs []error

	str := func(key string, dst *string) {
		if v := strings.TrimSpace(getenv(key)); v != "" {
			*dst = v
		}
	}
	float := func(key string, dst *float64) {
		if v := strings.TrimSpace(getenv(key)); v != "" {
			f, err := strconv.ParseFloat(v, 64)
			if err != nil {
				errs = append(errs, fmt.Errorf("%s: %w", key, err))
				return
			}
			*dst = f
		}
	}
	dur := func(key string, dst *time.Duration) {
		if v := strings.TrimSpace(getenv(key)); v != "" {
			d, err := time.ParseDuration(v)
			if err != nil {
				errs = append(errs, fmt.Errorf("%s: %w", key, err))
				return
			}
			if d <= 0 {
				errs = append(errs, fmt.Errorf("%s: must be positive", key))
				return
			}
			*dst = d
		}
	}

	str("MONGO_URI", &c.MongoURI)
	str("MONGO_DB", &c.MongoDB)
	str("NWS_USER_AGENT", &c.UserAgent)
	str("NWS_BASE_URL", &c.BaseURL)
	float("WP_LAT", &c.Latitude)
	float("WP_LON", &c.Longitude)
	if v := strings.TrimSpace(getenv("WP_STATIONS")); v != "" {
		c.Stations = nil
		for _, s := range strings.Split(v, ",") {
			if s = strings.ToUpper(strings.TrimSpace(s)); s != "" {
				c.Stations = append(c.Stations, s)
			}
		}
	}
	dur("WP_OBS_INTERVAL", &c.ObservationInterval)
	dur("WP_FORECAST_INTERVAL", &c.ForecastInterval)
	dur("WP_ALERT_INTERVAL", &c.AlertInterval)
	dur("WP_OBS_BACKFILL", &c.ObservationBackfill)
	dur("WP_HTTP_TIMEOUT", &c.HTTPTimeout)

	c.BaseURL = strings.TrimRight(c.BaseURL, "/")

	if c.UserAgent == "" {
		errs = append(errs, errors.New(`NWS_USER_AGENT is required, e.g. "weatherparser (you@example.com)"`))
	}
	if c.Latitude < -90 || c.Latitude > 90 || c.Longitude < -180 || c.Longitude > 180 {
		errs = append(errs, errors.New("WP_LAT/WP_LON out of range"))
	}
	if len(c.Stations) == 0 {
		errs = append(errs, errors.New("WP_STATIONS must list at least one station"))
	}
	return c, errors.Join(errs...)
}
