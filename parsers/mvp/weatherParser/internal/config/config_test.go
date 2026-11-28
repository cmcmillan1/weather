package config

import (
	"reflect"
	"strings"
	"testing"
	"time"
)

func env(m map[string]string) func(string) string { return func(k string) string { return m[k] } }

func TestDefaults(t *testing.T) {
	c, err := load(env(map[string]string{"NWS_USER_AGENT": "wp (a@b.c)"}))
	if err != nil {
		t.Fatal(err)
	}
	if c.Latitude != 38.6270 || c.Longitude != -90.1994 {
		t.Errorf("point = %v,%v", c.Latitude, c.Longitude)
	}
	if !reflect.DeepEqual(c.Stations, []string{"KSTL", "KSUS", "KCPS"}) {
		t.Errorf("stations = %v", c.Stations)
	}
}

func TestOverrides(t *testing.T) {
	c, err := load(env(map[string]string{
		"NWS_USER_AGENT":  "wp (a@b.c)",
		"WP_STATIONS":     " kstl, ksus ,",
		"WP_OBS_INTERVAL": "2m",
		"NWS_BASE_URL":    "http://localhost:9999/",
	}))
	if err != nil {
		t.Fatal(err)
	}
	if !reflect.DeepEqual(c.Stations, []string{"KSTL", "KSUS"}) {
		t.Errorf("stations = %v", c.Stations)
	}
	if c.ObservationInterval != 2*time.Minute || c.BaseURL != "http://localhost:9999" {
		t.Errorf("interval/base = %v %q", c.ObservationInterval, c.BaseURL)
	}
}

func TestErrors(t *testing.T) {
	_, err := load(env(map[string]string{"WP_OBS_INTERVAL": "soon", "WP_LAT": "91"}))
	if err == nil {
		t.Fatal("expected error")
	}
	for _, want := range []string{"NWS_USER_AGENT", "WP_OBS_INTERVAL", "out of range"} {
		if !strings.Contains(err.Error(), want) {
			t.Errorf("error %q missing %q", err, want)
		}
	}
}
