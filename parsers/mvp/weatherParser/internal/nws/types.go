// Package nws is a small client for the National Weather Service API
// (https://www.weather.gov/documentation/services-web-api). The types here
// mirror the raw GeoJSON responses; normalization lives in package parse.
package nws

import (
	"encoding/json"
	"time"
)

// QuantitativeValue is the NWS {unitCode, value} shape. Value is nil when the
// sensor reported nothing.
type QuantitativeValue struct {
	UnitCode       string   `json:"unitCode"`
	Value          *float64 `json:"value"`
	MinValue       *float64 `json:"minValue,omitempty"`
	MaxValue       *float64 `json:"maxValue,omitempty"`
	QualityControl string   `json:"qualityControl,omitempty"`
}

// Geometry is kept raw because alerts can carry Polygon/MultiPolygon or null.
type Geometry struct {
	Type        string          `json:"type"`
	Coordinates json.RawMessage `json:"coordinates"`
}

// PointCoordinates returns lon, lat for a Point geometry.
func (g *Geometry) PointCoordinates() (lon, lat float64, ok bool) {
	if g == nil || g.Type != "Point" {
		return 0, 0, false
	}
	var c []float64
	if err := json.Unmarshal(g.Coordinates, &c); err != nil || len(c) < 2 {
		return 0, 0, false
	}
	return c[0], c[1], true
}

// ---- /points/{lat},{lon} ----

type PointResponse struct {
	Properties PointProperties `json:"properties"`
}

type PointProperties struct {
	GridID              string `json:"gridId"`
	GridX               int    `json:"gridX"`
	GridY               int    `json:"gridY"`
	Forecast            string `json:"forecast"`
	ForecastHourly      string `json:"forecastHourly"`
	ObservationStations string `json:"observationStations"`
	ForecastZone        string `json:"forecastZone"`
	County              string `json:"county"`
	TimeZone            string `json:"timeZone"`
	RelativeLocation    struct {
		Properties struct {
			City  string `json:"city"`
			State string `json:"state"`
		} `json:"properties"`
	} `json:"relativeLocation"`
}

// ---- /stations/{id} ----

type StationResponse struct {
	Geometry   *Geometry         `json:"geometry"`
	Properties StationProperties `json:"properties"`
}

type StationProperties struct {
	StationIdentifier string            `json:"stationIdentifier"`
	Name              string            `json:"name"`
	TimeZone          string            `json:"timeZone"`
	Elevation         QuantitativeValue `json:"elevation"`
	Forecast          string            `json:"forecast"`
	County            string            `json:"county"`
}

// ---- /stations/{id}/observations ----

type ObservationCollection struct {
	Features []ObservationFeature `json:"features"`
}

type ObservationFeature struct {
	Geometry   *Geometry             `json:"geometry"`
	Properties ObservationProperties `json:"properties"`
}

type ObservationProperties struct {
	ID              string    `json:"@id"`
	Station         string    `json:"station"` // URL, e.g. https://api.weather.gov/stations/KSTL
	StationID       string    `json:"stationId"`
	StationName     string    `json:"stationName"`
	Timestamp       time.Time `json:"timestamp"`
	RawMessage      string    `json:"rawMessage"`
	TextDescription string    `json:"textDescription"`

	Elevation                 QuantitativeValue `json:"elevation"`
	Temperature               QuantitativeValue `json:"temperature"`
	Dewpoint                  QuantitativeValue `json:"dewpoint"`
	WindDirection             QuantitativeValue `json:"windDirection"`
	WindSpeed                 QuantitativeValue `json:"windSpeed"`
	WindGust                  QuantitativeValue `json:"windGust"`
	BarometricPressure        QuantitativeValue `json:"barometricPressure"`
	SeaLevelPressure          QuantitativeValue `json:"seaLevelPressure"`
	Visibility                QuantitativeValue `json:"visibility"`
	MaxTemperatureLast24Hours QuantitativeValue `json:"maxTemperatureLast24Hours"`
	MinTemperatureLast24Hours QuantitativeValue `json:"minTemperatureLast24Hours"`
	PrecipitationLastHour     QuantitativeValue `json:"precipitationLastHour"`
	PrecipitationLast3Hours   QuantitativeValue `json:"precipitationLast3Hours"`
	PrecipitationLast6Hours   QuantitativeValue `json:"precipitationLast6Hours"`
	RelativeHumidity          QuantitativeValue `json:"relativeHumidity"`
	WindChill                 QuantitativeValue `json:"windChill"`
	HeatIndex                 QuantitativeValue `json:"heatIndex"`

	CloudLayers []struct {
		Base   QuantitativeValue `json:"base"`
		Amount string            `json:"amount"`
	} `json:"cloudLayers"`

	PresentWeather []struct {
		Intensity  *string `json:"intensity"`
		Modifier   *string `json:"modifier"`
		Weather    string  `json:"weather"`
		RawString  string  `json:"rawString"`
		InVicinity *bool   `json:"inVicinity"`
	} `json:"presentWeather"`
}

// ---- /gridpoints/{wfo}/{x},{y}/forecast[/hourly] ----

type ForecastResponse struct {
	Properties ForecastProperties `json:"properties"`
}

type ForecastProperties struct {
	Units       string           `json:"units"`
	GeneratedAt time.Time        `json:"generatedAt"`
	UpdateTime  time.Time        `json:"updateTime"`
	Updated     time.Time        `json:"updated"` // older field name
	Periods     []ForecastPeriod `json:"periods"`
}

// ForecastPeriod: temperature and windSpeed are plain values by default but
// become QuantitativeValues when NWS feature flags are on, so they stay raw.
type ForecastPeriod struct {
	Number                     int                `json:"number"`
	Name                       string             `json:"name"`
	StartTime                  time.Time          `json:"startTime"`
	EndTime                    time.Time          `json:"endTime"`
	IsDaytime                  bool               `json:"isDaytime"`
	Temperature                json.RawMessage    `json:"temperature"`
	TemperatureUnit            string             `json:"temperatureUnit"`
	TemperatureTrend           *string            `json:"temperatureTrend"`
	ProbabilityOfPrecipitation *QuantitativeValue `json:"probabilityOfPrecipitation"`
	Dewpoint                   *QuantitativeValue `json:"dewpoint"`
	RelativeHumidity           *QuantitativeValue `json:"relativeHumidity"`
	WindSpeed                  json.RawMessage    `json:"windSpeed"`
	WindGust                   json.RawMessage    `json:"windGust"`
	WindDirection              string             `json:"windDirection"`
	Icon                       string             `json:"icon"`
	ShortForecast              string             `json:"shortForecast"`
	DetailedForecast           string             `json:"detailedForecast"`
}

// ---- /alerts/active ----

type AlertCollection struct {
	Features []AlertFeature `json:"features"`
}

type AlertFeature struct {
	ID         string          `json:"id"`
	Geometry   *Geometry       `json:"geometry"`
	Properties AlertProperties `json:"properties"`
}

type AlertProperties struct {
	ID            string              `json:"id"`
	AreaDesc      string              `json:"areaDesc"`
	Geocode       map[string][]string `json:"geocode"`
	AffectedZones []string            `json:"affectedZones"`
	References    []struct {
		Identifier string `json:"identifier"`
	} `json:"references"`
	Sent        time.Time           `json:"sent"`
	Effective   time.Time           `json:"effective"`
	Onset       *time.Time          `json:"onset"`
	Expires     *time.Time          `json:"expires"`
	Ends        *time.Time          `json:"ends"`
	Status      string              `json:"status"`
	MessageType string              `json:"messageType"`
	Category    string              `json:"category"`
	Severity    string              `json:"severity"`
	Certainty   string              `json:"certainty"`
	Urgency     string              `json:"urgency"`
	Event       string              `json:"event"`
	Sender      string              `json:"sender"`
	SenderName  string              `json:"senderName"`
	Headline    *string             `json:"headline"`
	Description string              `json:"description"`
	Instruction *string             `json:"instruction"`
	Response    string              `json:"response"`
	Parameters  map[string][]string `json:"parameters"`
}
