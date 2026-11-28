// Package parse turns raw NWS API responses into normalized model documents.
// Parsers never fail on a single bad field: they drop it and return a warning,
// so one flaky sensor doesn't lose the whole observation.
package parse

import (
	"bytes"
	"encoding/json"
	"errors"
	"fmt"
	"path"
	"regexp"
	"strconv"
	"strings"
	"time"

	"github.com/chris/weatherparser/internal/model"
	"github.com/chris/weatherparser/internal/nws"
	"github.com/chris/weatherparser/internal/units"
)

// fields collects converted values plus any warnings/QC notes along the way.
type fields struct {
	warnings   []string
	questioned []string
}

func (f *fields) warn(format string, args ...any) {
	f.warnings = append(f.warnings, fmt.Sprintf(format, args...))
}

func (f *fields) qv(name string, d units.Dimension, q nws.QuantitativeValue) *float64 {
	if q.Value == nil {
		return nil
	}
	switch q.QualityControl {
	case "X": // rejected by NWS QC
		f.warn("%s: dropped, rejected by NWS quality control", name)
		return nil
	case "Q": // questioned
		f.questioned = append(f.questioned, name)
	}
	v, ok := units.Convert(d, q.UnitCode, *q.Value)
	if !ok {
		f.warn("%s: unknown %s unit %q", name, d, q.UnitCode)
		return nil
	}
	return &v
}

// ---- Stations ----

// Station normalizes /stations/{id}. zone/county come from the station
// properties when present.
func Station(r nws.StationResponse, now time.Time) (model.Station, error) {
	p := r.Properties
	if p.StationIdentifier == "" {
		return model.Station{}, errors.New("station: missing stationIdentifier")
	}
	var f fields
	s := model.Station{
		ID:           p.StationIdentifier,
		Name:         p.Name,
		ElevationM:   f.qv("elevation", units.Length, p.Elevation),
		TimeZone:     p.TimeZone,
		ForecastZone: lastSegment(p.Forecast),
		County:       lastSegment(p.County),
		Source:       model.SourceNWS,
		UpdatedAt:    now.UTC(),
	}
	if lon, lat, ok := r.Geometry.PointCoordinates(); ok {
		s.Location = model.NewPoint(lon, lat)
	}
	return s, nil
}

// ---- Observations ----

// ObservationID builds the deterministic document id.
func ObservationID(stationID string, t time.Time) string {
	return stationID + "|" + t.UTC().Format(time.RFC3339)
}

// Observation normalizes one feature from /stations/{id}/observations.
func Observation(feat nws.ObservationFeature, now time.Time) (model.Observation, []string, error) {
	p := feat.Properties
	stationID := p.StationID
	if stationID == "" {
		stationID = lastSegment(p.Station)
	}
	if stationID == "" {
		return model.Observation{}, nil, errors.New("observation: missing station id")
	}
	if p.Timestamp.IsZero() {
		return model.Observation{}, nil, fmt.Errorf("observation %s: missing timestamp", stationID)
	}

	var f fields
	o := model.Observation{
		ID:          ObservationID(stationID, p.Timestamp),
		StationID:   stationID,
		StationName: p.StationName,
		ObservedAt:  p.Timestamp.UTC(),
		ElevationM:  f.qv("elevation", units.Length, p.Elevation),
		Description: strings.TrimSpace(p.TextDescription),
		RawMETAR:    strings.TrimSpace(p.RawMessage),

		TemperatureC:        f.qv("temperature", units.Temperature, p.Temperature),
		DewpointC:           f.qv("dewpoint", units.Temperature, p.Dewpoint),
		RelativeHumidityPct: f.qv("relativeHumidity", units.Percent, p.RelativeHumidity),
		WindChillC:          f.qv("windChill", units.Temperature, p.WindChill),
		HeatIndexC:          f.qv("heatIndex", units.Temperature, p.HeatIndex),
		WindDirectionDeg:    f.qv("windDirection", units.Angle, p.WindDirection),
		WindSpeedKph:        f.qv("windSpeed", units.Speed, p.WindSpeed),
		WindGustKph:         f.qv("windGust", units.Speed, p.WindGust),
		PressurePa:          f.qv("barometricPressure", units.Pressure, p.BarometricPressure),
		SeaLevelPressurePa:  f.qv("seaLevelPressure", units.Pressure, p.SeaLevelPressure),
		VisibilityM:         f.qv("visibility", units.Length, p.Visibility),
		PrecipLast1hMM:      f.qv("precipitationLastHour", units.Precipitation, p.PrecipitationLastHour),
		PrecipLast3hMM:      f.qv("precipitationLast3Hours", units.Precipitation, p.PrecipitationLast3Hours),
		PrecipLast6hMM:      f.qv("precipitationLast6Hours", units.Precipitation, p.PrecipitationLast6Hours),
		MaxTemp24hC:         f.qv("maxTemperatureLast24Hours", units.Temperature, p.MaxTemperatureLast24Hours),
		MinTemp24hC:         f.qv("minTemperatureLast24Hours", units.Temperature, p.MinTemperatureLast24Hours),

		Source:     model.SourceNWS,
		IngestedAt: now.UTC(),
	}

	if lon, lat, ok := feat.Geometry.PointCoordinates(); ok {
		o.Location = model.NewPoint(lon, lat)
	}

	for i, cl := range p.CloudLayers {
		if cl.Amount == "" {
			continue
		}
		o.CloudLayers = append(o.CloudLayers, model.CloudLayer{
			Amount: cl.Amount,
			BaseM:  f.qv(fmt.Sprintf("cloudLayers[%d].base", i), units.Length, cl.Base),
		})
	}

	for _, w := range p.PresentWeather {
		code := strings.TrimSpace(w.RawString)
		if code == "" {
			code = w.Weather
			if w.Intensity != nil {
				switch *w.Intensity {
				case "light":
					code = "-" + code
				case "heavy":
					code = "+" + code
				}
			}
		}
		if code != "" {
			o.PresentWeather = append(o.PresentWeather, code)
		}
	}

	o.QCQuestioned = f.questioned
	return o, f.warnings, nil
}

// ---- Forecasts ----

// GridKey identifies a forecast grid cell, e.g. "LSX/90,74".
func GridKey(gridID string, x, y int) string {
	return fmt.Sprintf("%s/%d,%d", gridID, x, y)
}

// Forecast normalizes a /gridpoints/.../forecast[/hourly] response.
func Forecast(gridID string, x, y int, kind string, fp nws.ForecastProperties, now time.Time) ([]model.ForecastPeriod, []string) {
	issued := fp.UpdateTime
	if issued.IsZero() {
		issued = fp.Updated
	}
	grid := GridKey(gridID, x, y)

	var f fields
	out := make([]model.ForecastPeriod, 0, len(fp.Periods))
	for _, p := range fp.Periods {
		if p.StartTime.IsZero() {
			f.warn("forecast period %d: missing startTime", p.Number)
			continue
		}
		label := fmt.Sprintf("period %d", p.Number)
		fpd := model.ForecastPeriod{
			ID:               grid + "|" + kind + "|" + p.StartTime.UTC().Format(time.RFC3339),
			Kind:             kind,
			GridID:           gridID,
			GridX:            x,
			GridY:            y,
			Number:           p.Number,
			Name:             p.Name,
			StartTime:        p.StartTime.UTC(),
			EndTime:          p.EndTime.UTC(),
			IsDaytime:        p.IsDaytime,
			TemperatureC:     f.forecastTemperature(label, p.Temperature, p.TemperatureUnit),
			WindDirection:    p.WindDirection,
			ShortForecast:    p.ShortForecast,
			DetailedForecast: p.DetailedForecast,
			Icon:             p.Icon,
			IssuedAt:         issued.UTC(),
			GeneratedAt:      fp.GeneratedAt.UTC(),
			Source:           model.SourceNWS,
			IngestedAt:       now.UTC(),
		}
		if p.TemperatureTrend != nil {
			fpd.TemperatureTrend = *p.TemperatureTrend
		}
		if p.ProbabilityOfPrecipitation != nil {
			fpd.PrecipProbabilityPct = f.qv(label+" probabilityOfPrecipitation", units.Percent, *p.ProbabilityOfPrecipitation)
		}
		if p.Dewpoint != nil {
			fpd.DewpointC = f.qv(label+" dewpoint", units.Temperature, *p.Dewpoint)
		}
		if p.RelativeHumidity != nil {
			fpd.RelativeHumidityPct = f.qv(label+" relativeHumidity", units.Percent, *p.RelativeHumidity)
		}
		fpd.WindSpeedMinKph, fpd.WindSpeedMaxKph = f.forecastWind(label+" windSpeed", p.WindSpeed)
		_, fpd.WindGustKph = f.forecastWind(label+" windGust", p.WindGust)
		out = append(out, fpd)
	}
	return out, f.warnings
}

func isNull(raw json.RawMessage) bool {
	raw = bytes.TrimSpace(raw)
	return len(raw) == 0 || bytes.Equal(raw, []byte("null"))
}

func isObject(raw json.RawMessage) bool {
	raw = bytes.TrimSpace(raw)
	return len(raw) > 0 && raw[0] == '{'
}

// forecastTemperature handles both `"temperature": 41, "temperatureUnit": "F"`
// and the QuantitativeValue form NWS uses behind a feature flag.
func (f *fields) forecastTemperature(label string, raw json.RawMessage, unit string) *float64 {
	if isNull(raw) {
		return nil
	}
	if isObject(raw) {
		var q nws.QuantitativeValue
		if err := json.Unmarshal(raw, &q); err != nil {
			f.warn("%s temperature: %v", label, err)
			return nil
		}
		return f.qv(label+" temperature", units.Temperature, q)
	}
	var v float64
	if err := json.Unmarshal(raw, &v); err != nil {
		f.warn("%s temperature: %v", label, err)
		return nil
	}
	code := map[string]string{"F": "degF", "C": "degC"}[strings.ToUpper(unit)]
	if code == "" {
		f.warn("%s temperature: unknown unit %q", label, unit)
		return nil
	}
	c, _ := units.Convert(units.Temperature, code, v)
	return &c
}

var windRe = regexp.MustCompile(`(?i)^\s*(\d+(?:\.\d+)?)(?:\s*to\s*(\d+(?:\.\d+)?))?\s*(mph|km/h|kph|kt|kts|knots|m/s)?\s*$`)

var windUnits = map[string]string{
	"mph": "mi_h-1", "km/h": "km_h-1", "kph": "km_h-1",
	"kt": "kt", "kts": "kt", "knots": "kt", "m/s": "m_s-1",
}

// ParseWindString parses NWS wind text like "10 mph" or "5 to 15 mph" into
// min/max km/h. A single value sets both min and max.
func ParseWindString(s string) (minKph, maxKph *float64, err error) {
	m := windRe.FindStringSubmatch(s)
	if m == nil {
		return nil, nil, fmt.Errorf("unrecognized wind %q", s)
	}
	u := windUnits[strings.ToLower(m[3])]
	if u == "" {
		u = "mi_h-1" // NWS default units=us
	}
	lo, _ := strconv.ParseFloat(m[1], 64)
	hi := lo
	if m[2] != "" {
		hi, _ = strconv.ParseFloat(m[2], 64)
	}
	a, _ := units.Convert(units.Speed, u, lo)
	b, _ := units.Convert(units.Speed, u, hi)
	return &a, &b, nil
}

func (f *fields) forecastWind(label string, raw json.RawMessage) (minKph, maxKph *float64) {
	if isNull(raw) {
		return nil, nil
	}
	if isObject(raw) {
		var q nws.QuantitativeValue
		if err := json.Unmarshal(raw, &q); err != nil {
			f.warn("%s: %v", label, err)
			return nil, nil
		}
		conv := func(v *float64) *float64 {
			if v == nil {
				return nil
			}
			c, ok := units.Convert(units.Speed, q.UnitCode, *v)
			if !ok {
				f.warn("%s: unknown speed unit %q", label, q.UnitCode)
				return nil
			}
			return &c
		}
		if q.Value != nil {
			v := conv(q.Value)
			return v, v
		}
		return conv(q.MinValue), conv(q.MaxValue)
	}
	var s string
	if err := json.Unmarshal(raw, &s); err != nil {
		f.warn("%s: %v", label, err)
		return nil, nil
	}
	if strings.TrimSpace(s) == "" {
		return nil, nil
	}
	lo, hi, err := ParseWindString(s)
	if err != nil {
		f.warn("%s: %v", label, err)
	}
	return lo, hi
}

// ---- Alerts ----

// Alert normalizes one feature from /alerts/active.
func Alert(feat nws.AlertFeature) (model.Alert, error) {
	p := feat.Properties
	id := p.ID
	if id == "" {
		id = lastSegment(feat.ID)
	}
	if id == "" {
		return model.Alert{}, errors.New("alert: missing id")
	}
	a := model.Alert{
		ID:            id,
		Event:         p.Event,
		Description:   p.Description,
		Severity:      p.Severity,
		Certainty:     p.Certainty,
		Urgency:       p.Urgency,
		Category:      p.Category,
		Status:        p.Status,
		MessageType:   p.MessageType,
		Response:      p.Response,
		AreaDesc:      p.AreaDesc,
		AffectedZones: p.AffectedZones,
		UGC:           p.Geocode["UGC"],
		SAME:          p.Geocode["SAME"],
		Sender:        p.Sender,
		SenderName:    p.SenderName,
		Sent:          p.Sent.UTC(),
		Effective:     p.Effective.UTC(),
		Onset:         utcPtr(p.Onset),
		Expires:       utcPtr(p.Expires),
		Ends:          utcPtr(p.Ends),
		Parameters:    p.Parameters,
		Active:        true,
		Source:        model.SourceNWS,
	}
	if p.Headline != nil {
		a.Headline = *p.Headline
	}
	if p.Instruction != nil {
		a.Instruction = *p.Instruction
	}
	for _, r := range p.References {
		if r.Identifier != "" {
			a.References = append(a.References, r.Identifier)
		}
	}
	if g := feat.Geometry; g != nil && g.Type != "" {
		var coords any
		if err := json.Unmarshal(g.Coordinates, &coords); err == nil {
			a.Geometry = map[string]any{"type": g.Type, "coordinates": coords}
		}
	}
	return a, nil
}

// ---- helpers ----

func lastSegment(u string) string {
	u = strings.TrimRight(u, "/")
	if u == "" {
		return ""
	}
	return path.Base(u)
}

func utcPtr(t *time.Time) *time.Time {
	if t == nil || t.IsZero() {
		return nil
	}
	u := t.UTC()
	return &u
}
