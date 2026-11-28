package parse

import (
	"encoding/json"
	"os"
	"path/filepath"
	"reflect"
	"strings"
	"testing"
	"time"

	"github.com/chris/weatherparser/internal/model"
	"github.com/chris/weatherparser/internal/nws"
)

var now = time.Date(2026, 11, 28, 10, 30, 0, 0, time.UTC)

func load(t *testing.T, name string, v any) {
	t.Helper()
	b, err := os.ReadFile(filepath.Join("..", "..", "testdata", name))
	if err != nil {
		t.Fatal(err)
	}
	if err := json.Unmarshal(b, v); err != nil {
		t.Fatalf("%s: %v", name, err)
	}
}

func eq(t *testing.T, name string, got *float64, want float64) {
	t.Helper()
	if got == nil {
		t.Errorf("%s = nil, want %v", name, want)
		return
	}
	if *got != want {
		t.Errorf("%s = %v, want %v", name, *got, want)
	}
}

func isNil(t *testing.T, name string, got *float64) {
	t.Helper()
	if got != nil {
		t.Errorf("%s = %v, want nil", name, *got)
	}
}

func TestObservation(t *testing.T) {
	var c nws.ObservationCollection
	load(t, "observations_KSTL.json", &c)
	if len(c.Features) != 2 {
		t.Fatalf("features = %d", len(c.Features))
	}

	o, warns, err := Observation(c.Features[0], now)
	if err != nil {
		t.Fatal(err)
	}
	if len(warns) != 0 {
		t.Errorf("unexpected warnings: %v", warns)
	}
	if o.ID != "KSTL|2026-11-28T09:51:00Z" {
		t.Errorf("ID = %q", o.ID)
	}
	if o.StationID != "KSTL" || !strings.HasPrefix(o.StationName, "St. Louis") {
		t.Errorf("station = %q / %q", o.StationID, o.StationName)
	}
	if o.Location == nil || o.Location.Coordinates != [2]float64{-90.37, 38.75} {
		t.Errorf("location = %+v", o.Location)
	}
	eq(t, "elevation", o.ElevationM, 161)
	eq(t, "temperature", o.TemperatureC, 3.3)
	eq(t, "dewpoint", o.DewpointC, -1.1)
	eq(t, "windDirection", o.WindDirectionDeg, 310)
	eq(t, "windSpeed", o.WindSpeedKph, 22.22)
	eq(t, "windGust", o.WindGustKph, 40.74)
	eq(t, "pressure", o.PressurePa, 102000)
	eq(t, "seaLevelPressure", o.SeaLevelPressurePa, 102060)
	eq(t, "visibility", o.VisibilityM, 16090)
	eq(t, "precip1h", o.PrecipLast1hMM, 0.25)
	eq(t, "rh", o.RelativeHumidityPct, 72.81)
	eq(t, "windChill", o.WindChillC, -2.08)
	isNil(t, "heatIndex", o.HeatIndexC)
	isNil(t, "precip3h", o.PrecipLast3hMM)
	isNil(t, "maxTemp24h", o.MaxTemp24hC)
	if want := []string{"-RA", "BR"}; !reflect.DeepEqual(o.PresentWeather, want) {
		t.Errorf("presentWeather = %v, want %v", o.PresentWeather, want)
	}
	if len(o.CloudLayers) != 3 || o.CloudLayers[1].Amount != "BKN" || *o.CloudLayers[1].BaseM != 1370 {
		t.Errorf("cloudLayers = %+v", o.CloudLayers)
	}
	if !strings.HasPrefix(o.RawMETAR, "KSTL 280951Z") {
		t.Errorf("rawMetar = %q", o.RawMETAR)
	}
	if o.Source != model.SourceNWS || !o.IngestedAt.Equal(now) {
		t.Errorf("source/ingestedAt = %q / %v", o.Source, o.IngestedAt)
	}

	// Second feature: no stationId field, a QC-rejected dewpoint, a questioned
	// wind speed in m/s, and an unknown visibility unit.
	o2, warns, err := Observation(c.Features[1], now)
	if err != nil {
		t.Fatal(err)
	}
	if o2.StationID != "KSTL" {
		t.Errorf("stationId from URL = %q", o2.StationID)
	}
	isNil(t, "rejected dewpoint", o2.DewpointC)
	eq(t, "windSpeed m/s", o2.WindSpeedKph, 18)
	isNil(t, "unknown-unit visibility", o2.VisibilityM)
	if !reflect.DeepEqual(o2.QCQuestioned, []string{"windSpeed"}) {
		t.Errorf("qcQuestioned = %v", o2.QCQuestioned)
	}
	if len(warns) != 2 {
		t.Errorf("warnings = %v, want 2", warns)
	}
	if o2.RawMETAR != "" || o2.PresentWeather != nil {
		t.Errorf("expected empty raw/presentWeather, got %q %v", o2.RawMETAR, o2.PresentWeather)
	}
}

func TestObservationRequiresTimestampAndStation(t *testing.T) {
	if _, _, err := Observation(nws.ObservationFeature{}, now); err == nil {
		t.Error("expected error for missing station")
	}
	f := nws.ObservationFeature{Properties: nws.ObservationProperties{StationID: "KSTL"}}
	if _, _, err := Observation(f, now); err == nil {
		t.Error("expected error for missing timestamp")
	}
}

func TestForecastHourly(t *testing.T) {
	var r nws.ForecastResponse
	load(t, "forecast_hourly.json", &r)
	periods, warns := Forecast("LSX", 90, 74, model.ForecastHourly, r.Properties, now)
	if len(warns) != 0 {
		t.Errorf("warnings: %v", warns)
	}
	if len(periods) != 2 {
		t.Fatalf("periods = %d", len(periods))
	}

	p := periods[0]
	if p.ID != "LSX/90,74|hourly|2026-11-28T10:00:00Z" {
		t.Errorf("ID = %q", p.ID)
	}
	if !p.StartTime.Equal(time.Date(2026, 11, 28, 10, 0, 0, 0, time.UTC)) || p.StartTime.Location() != time.UTC {
		t.Errorf("startTime = %v", p.StartTime)
	}
	if !p.IssuedAt.Equal(time.Date(2026, 11, 28, 9, 40, 11, 0, time.UTC)) {
		t.Errorf("issuedAt = %v", p.IssuedAt)
	}
	eq(t, "temp", p.TemperatureC, 3.33) // 38°F
	eq(t, "pop", p.PrecipProbabilityPct, 70)
	eq(t, "dewpoint", p.DewpointC, -0.56)
	eq(t, "rh", p.RelativeHumidityPct, 76)
	eq(t, "windMin", p.WindSpeedMinKph, 22.53) // 14 mph
	eq(t, "windMax", p.WindSpeedMaxKph, 22.53)
	eq(t, "gust", p.WindGustKph, 40.23) // 25 mph
	if p.WindDirection != "NW" || p.ShortForecast != "Light Rain Likely" {
		t.Errorf("dir/short = %q / %q", p.WindDirection, p.ShortForecast)
	}

	// Period 2 uses the QuantitativeValue forms for temperature and wind.
	p2 := periods[1]
	eq(t, "temp QV", p2.TemperatureC, 2.78) // 37°F
	isNil(t, "pop null", p2.PrecipProbabilityPct)
	eq(t, "windMin QV", p2.WindSpeedMinKph, 16)
	eq(t, "windMax QV", p2.WindSpeedMaxKph, 24)
	isNil(t, "gust null", p2.WindGustKph)
}

func TestForecastDaily(t *testing.T) {
	var r nws.ForecastResponse
	load(t, "forecast_daily.json", &r)
	periods, warns := Forecast("LSX", 90, 74, model.ForecastDaily, r.Properties, now)
	if len(warns) != 0 || len(periods) != 2 {
		t.Fatalf("periods=%d warnings=%v", len(periods), warns)
	}
	p := periods[0]
	if p.Name != "Today" || !p.IsDaytime || p.TemperatureTrend != "falling" {
		t.Errorf("period = %+v", p)
	}
	eq(t, "high", p.TemperatureC, 6.67) // 44°F
	eq(t, "windMin", p.WindSpeedMinKph, 16.09)
	eq(t, "windMax", p.WindSpeedMaxKph, 24.14)
	if periods[1].TemperatureTrend != "" {
		t.Errorf("null trend = %q", periods[1].TemperatureTrend)
	}
}

func TestParseWindString(t *testing.T) {
	cases := []struct {
		in       string
		min, max float64
		err      bool
	}{
		{"5 mph", 8.05, 8.05, false},
		{"10 to 15 mph", 16.09, 24.14, false},
		{"0 mph", 0, 0, false},
		{"15 km/h", 15, 15, false},
		{"20 to 30 km/h", 20, 30, false},
		{"10 kt", 18.52, 18.52, false},
		{"12", 19.31, 19.31, false}, // bare number: NWS default is mph
		{"calm", 0, 0, true},
		{"", 0, 0, true},
	}
	for _, c := range cases {
		lo, hi, err := ParseWindString(c.in)
		if c.err {
			if err == nil {
				t.Errorf("%q: expected error", c.in)
			}
			continue
		}
		if err != nil {
			t.Errorf("%q: %v", c.in, err)
			continue
		}
		if *lo != c.min || *hi != c.max {
			t.Errorf("%q = %v..%v, want %v..%v", c.in, *lo, *hi, c.min, c.max)
		}
	}
}

func TestAlert(t *testing.T) {
	var c nws.AlertCollection
	load(t, "alerts_active.json", &c)
	a, err := Alert(c.Features[0])
	if err != nil {
		t.Fatal(err)
	}
	if a.ID != "urn:oid:2.49.0.1.840.0.5f1c6b1d1a5c2e7d.001.1" || a.Event != "Wind Advisory" {
		t.Errorf("id/event = %q / %q", a.ID, a.Event)
	}
	if !reflect.DeepEqual(a.UGC, []string{"MOZ064", "MOZ063", "MOZ062"}) || len(a.SAME) != 3 {
		t.Errorf("ugc/same = %v / %v", a.UGC, a.SAME)
	}
	if len(a.References) != 1 || a.References[0] != "urn:oid:2.49.0.1.840.0.aaaa.001.1" {
		t.Errorf("references = %v", a.References)
	}
	if a.Onset == nil || !a.Onset.Equal(time.Date(2026, 11, 28, 12, 0, 0, 0, time.UTC)) || a.Onset.Location() != time.UTC {
		t.Errorf("onset = %v", a.Onset)
	}
	if a.Ends == nil || a.Expires == nil {
		t.Error("ends/expires should be set")
	}
	if a.Geometry != nil {
		t.Errorf("geometry = %v, want nil for zone-based alert", a.Geometry)
	}
	if !strings.HasPrefix(a.Headline, "Wind Advisory") || !strings.HasPrefix(a.Instruction, "Use extra caution") {
		t.Errorf("headline/instruction = %q / %q", a.Headline, a.Instruction)
	}
	if !a.Active || a.Severity != "Moderate" || a.Parameters["AWIPSidentifier"][0] != "NPWLSX" {
		t.Errorf("alert = %+v", a)
	}
}

func TestAlertPolygonGeometry(t *testing.T) {
	raw := `{"id":"x","geometry":{"type":"Polygon","coordinates":[[[-90.5,38.5],[-90.1,38.5],[-90.1,38.8],[-90.5,38.5]]]},
	         "properties":{"id":"urn:test","event":"Severe Thunderstorm Warning"}}`
	var f nws.AlertFeature
	if err := json.Unmarshal([]byte(raw), &f); err != nil {
		t.Fatal(err)
	}
	a, err := Alert(f)
	if err != nil {
		t.Fatal(err)
	}
	if a.Geometry["type"] != "Polygon" {
		t.Errorf("geometry = %v", a.Geometry)
	}
	ring := a.Geometry["coordinates"].([]any)[0].([]any)
	if len(ring) != 4 {
		t.Errorf("ring len = %d", len(ring))
	}
}

func TestStation(t *testing.T) {
	var r nws.StationResponse
	load(t, "station_KSTL.json", &r)
	s, err := Station(r, now)
	if err != nil {
		t.Fatal(err)
	}
	if s.ID != "KSTL" || s.ForecastZone != "MOZ063" || s.County != "MOC189" || s.TimeZone != "America/Chicago" {
		t.Errorf("station = %+v", s)
	}
	eq(t, "elevation", s.ElevationM, 161.04)
	if s.Location == nil || s.Location.Coordinates[1] != 38.75 {
		t.Errorf("location = %+v", s.Location)
	}
}
