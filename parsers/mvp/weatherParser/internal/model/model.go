// Package model defines the normalized documents stored in MongoDB.
//
// Canonical units: temperature °C, wind km/h, pressure Pa, distance m,
// precipitation mm, direction degrees, humidity/probability percent.
// Unit conversion for display belongs in the API/UI layer.
package model

import "time"

const SourceNWS = "nws"

// GeoPoint is a GeoJSON Point ([lon, lat]) suitable for a 2dsphere index.
type GeoPoint struct {
	Type        string     `bson:"type" json:"type"`
	Coordinates [2]float64 `bson:"coordinates" json:"coordinates"`
}

func NewPoint(lon, lat float64) *GeoPoint {
	return &GeoPoint{Type: "Point", Coordinates: [2]float64{lon, lat}}
}

// Station is one observation station. _id is the ICAO identifier.
type Station struct {
	ID           string    `bson:"_id" json:"id"`
	Name         string    `bson:"name" json:"name"`
	Location     *GeoPoint `bson:"location,omitempty" json:"location,omitempty"`
	ElevationM   *float64  `bson:"elevationM,omitempty" json:"elevationM,omitempty"`
	TimeZone     string    `bson:"timeZone,omitempty" json:"timeZone,omitempty"`
	ForecastZone string    `bson:"forecastZone,omitempty" json:"forecastZone,omitempty"`
	County       string    `bson:"county,omitempty" json:"county,omitempty"`
	Source       string    `bson:"source" json:"source"`
	UpdatedAt    time.Time `bson:"updatedAt" json:"updatedAt"`
}

type CloudLayer struct {
	Amount string   `bson:"amount" json:"amount"` // FEW, SCT, BKN, OVC, CLR, SKC, VV
	BaseM  *float64 `bson:"baseM,omitempty" json:"baseM,omitempty"`
}

// Observation is one surface observation (usually a METAR).
// _id is "<stationId>|<observedAt RFC3339 UTC>" so re-ingesting is idempotent.
type Observation struct {
	ID          string    `bson:"_id" json:"id"`
	StationID   string    `bson:"stationId" json:"stationId"`
	StationName string    `bson:"stationName,omitempty" json:"stationName,omitempty"`
	ObservedAt  time.Time `bson:"observedAt" json:"observedAt"`
	Location    *GeoPoint `bson:"location,omitempty" json:"location,omitempty"`
	ElevationM  *float64  `bson:"elevationM,omitempty" json:"elevationM,omitempty"`

	Description string `bson:"description,omitempty" json:"description,omitempty"`
	RawMETAR    string `bson:"rawMetar,omitempty" json:"rawMetar,omitempty"`

	TemperatureC        *float64 `bson:"temperatureC,omitempty" json:"temperatureC,omitempty"`
	DewpointC           *float64 `bson:"dewpointC,omitempty" json:"dewpointC,omitempty"`
	RelativeHumidityPct *float64 `bson:"relativeHumidityPct,omitempty" json:"relativeHumidityPct,omitempty"`
	WindChillC          *float64 `bson:"windChillC,omitempty" json:"windChillC,omitempty"`
	HeatIndexC          *float64 `bson:"heatIndexC,omitempty" json:"heatIndexC,omitempty"`
	WindDirectionDeg    *float64 `bson:"windDirectionDeg,omitempty" json:"windDirectionDeg,omitempty"`
	WindSpeedKph        *float64 `bson:"windSpeedKph,omitempty" json:"windSpeedKph,omitempty"`
	WindGustKph         *float64 `bson:"windGustKph,omitempty" json:"windGustKph,omitempty"`
	PressurePa          *float64 `bson:"pressurePa,omitempty" json:"pressurePa,omitempty"`
	SeaLevelPressurePa  *float64 `bson:"seaLevelPressurePa,omitempty" json:"seaLevelPressurePa,omitempty"`
	VisibilityM         *float64 `bson:"visibilityM,omitempty" json:"visibilityM,omitempty"`
	PrecipLast1hMM      *float64 `bson:"precipLast1hMM,omitempty" json:"precipLast1hMM,omitempty"`
	PrecipLast3hMM      *float64 `bson:"precipLast3hMM,omitempty" json:"precipLast3hMM,omitempty"`
	PrecipLast6hMM      *float64 `bson:"precipLast6hMM,omitempty" json:"precipLast6hMM,omitempty"`
	MaxTemp24hC         *float64 `bson:"maxTemp24hC,omitempty" json:"maxTemp24hC,omitempty"`
	MinTemp24hC         *float64 `bson:"minTemp24hC,omitempty" json:"minTemp24hC,omitempty"`

	CloudLayers    []CloudLayer `bson:"cloudLayers,omitempty" json:"cloudLayers,omitempty"`
	PresentWeather []string     `bson:"presentWeather,omitempty" json:"presentWeather,omitempty"` // raw METAR codes, e.g. "-RA", "BR"

	// Fields NWS quality control flagged as questionable ("Q"). Values it
	// rejected outright ("X") are dropped instead of stored.
	QCQuestioned []string `bson:"qcQuestioned,omitempty" json:"qcQuestioned,omitempty"`

	Source     string    `bson:"source" json:"source"`
	IngestedAt time.Time `bson:"ingestedAt" json:"ingestedAt"`
}

const (
	ForecastDaily  = "daily" // 12-hour day/night periods
	ForecastHourly = "hourly"
)

// ForecastPeriod is one period of a gridpoint forecast. _id is
// "<grid>|<kind>|<startTime UTC>", so each run overwrites the same period and
// past periods keep their final forecast (useful for forecast-vs-observed later).
type ForecastPeriod struct {
	ID     string `bson:"_id" json:"id"`
	Kind   string `bson:"kind" json:"kind"`
	GridID string `bson:"gridId" json:"gridId"`
	GridX  int    `bson:"gridX" json:"gridX"`
	GridY  int    `bson:"gridY" json:"gridY"`

	Number    int       `bson:"number" json:"number"`
	Name      string    `bson:"name,omitempty" json:"name,omitempty"`
	StartTime time.Time `bson:"startTime" json:"startTime"`
	EndTime   time.Time `bson:"endTime" json:"endTime"`
	IsDaytime bool      `bson:"isDaytime" json:"isDaytime"`

	TemperatureC         *float64 `bson:"temperatureC,omitempty" json:"temperatureC,omitempty"`
	TemperatureTrend     string   `bson:"temperatureTrend,omitempty" json:"temperatureTrend,omitempty"`
	PrecipProbabilityPct *float64 `bson:"precipProbabilityPct,omitempty" json:"precipProbabilityPct,omitempty"`
	DewpointC            *float64 `bson:"dewpointC,omitempty" json:"dewpointC,omitempty"`
	RelativeHumidityPct  *float64 `bson:"relativeHumidityPct,omitempty" json:"relativeHumidityPct,omitempty"`
	WindSpeedMinKph      *float64 `bson:"windSpeedMinKph,omitempty" json:"windSpeedMinKph,omitempty"`
	WindSpeedMaxKph      *float64 `bson:"windSpeedMaxKph,omitempty" json:"windSpeedMaxKph,omitempty"`
	WindGustKph          *float64 `bson:"windGustKph,omitempty" json:"windGustKph,omitempty"`
	WindDirection        string   `bson:"windDirection,omitempty" json:"windDirection,omitempty"` // compass, e.g. "NW"

	ShortForecast    string `bson:"shortForecast,omitempty" json:"shortForecast,omitempty"`
	DetailedForecast string `bson:"detailedForecast,omitempty" json:"detailedForecast,omitempty"`
	Icon             string `bson:"icon,omitempty" json:"icon,omitempty"`

	IssuedAt    time.Time `bson:"issuedAt" json:"issuedAt"`       // forecaster update time
	GeneratedAt time.Time `bson:"generatedAt" json:"generatedAt"` // API render time
	Source      string    `bson:"source" json:"source"`
	IngestedAt  time.Time `bson:"ingestedAt" json:"ingestedAt"`
}

// Alert is an NWS watch/warning/advisory. _id is the CAP identifier.
// The store also maintains firstSeenAt and lastSeenAt, and sets active=false
// once an alert stops appearing in /alerts/active.
type Alert struct {
	ID          string `bson:"_id" json:"id"`
	Event       string `bson:"event" json:"event"`
	Headline    string `bson:"headline,omitempty" json:"headline,omitempty"`
	Description string `bson:"description,omitempty" json:"description,omitempty"`
	Instruction string `bson:"instruction,omitempty" json:"instruction,omitempty"`

	Severity    string `bson:"severity" json:"severity"`
	Certainty   string `bson:"certainty" json:"certainty"`
	Urgency     string `bson:"urgency" json:"urgency"`
	Category    string `bson:"category" json:"category"`
	Status      string `bson:"status" json:"status"`
	MessageType string `bson:"messageType" json:"messageType"`
	Response    string `bson:"response,omitempty" json:"response,omitempty"`

	AreaDesc      string   `bson:"areaDesc" json:"areaDesc"`
	AffectedZones []string `bson:"affectedZones,omitempty" json:"affectedZones,omitempty"`
	UGC           []string `bson:"ugc,omitempty" json:"ugc,omitempty"`
	SAME          []string `bson:"same,omitempty" json:"same,omitempty"`
	References    []string `bson:"references,omitempty" json:"references,omitempty"` // alerts this one updates/cancels

	Sender     string `bson:"sender,omitempty" json:"sender,omitempty"`
	SenderName string `bson:"senderName,omitempty" json:"senderName,omitempty"`

	Sent      time.Time  `bson:"sent" json:"sent"`
	Effective time.Time  `bson:"effective" json:"effective"`
	Onset     *time.Time `bson:"onset,omitempty" json:"onset,omitempty"`
	Expires   *time.Time `bson:"expires,omitempty" json:"expires,omitempty"`
	Ends      *time.Time `bson:"ends,omitempty" json:"ends,omitempty"`

	// GeoJSON geometry when the alert is polygon-based (most warnings);
	// zone-based alerts have none and rely on AffectedZones.
	Geometry map[string]any `bson:"geometry,omitempty" json:"geometry,omitempty"`

	Parameters map[string][]string `bson:"parameters,omitempty" json:"parameters,omitempty"`

	Active bool   `bson:"active" json:"active"`
	Source string `bson:"source" json:"source"`
}
