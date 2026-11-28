// Package units converts NWS/WMO unit codes into the canonical units used in
// storage. NWS codes look like "wmoUnit:degC" (current) or "unit:degF" (older).
package units

import (
	"math"
	"strings"
)

// Dimension is a kind of physical quantity with one canonical unit.
type Dimension int

const (
	Temperature   Dimension = iota // °C
	Speed                          // km/h
	Pressure                       // Pa
	Length                         // m
	Precipitation                  // mm
	Angle                          // degrees
	Percent                        // %
)

func (d Dimension) String() string {
	return [...]string{"temperature", "speed", "pressure", "length", "precipitation", "angle", "percent"}[d]
}

// Normalize strips the "wmoUnit:" / "unit:" prefix.
func Normalize(code string) string {
	if i := strings.LastIndexByte(code, ':'); i >= 0 {
		code = code[i+1:]
	}
	return code
}

type conv func(float64) float64

func scale(f float64) conv { return func(v float64) float64 { return v * f } }

var identity = scale(1)

var table = map[Dimension]map[string]conv{
	Temperature: {
		"degC": identity,
		"degF": func(v float64) float64 { return (v - 32) * 5 / 9 },
		"K":    func(v float64) float64 { return v - 273.15 },
	},
	Speed: {
		"km_h-1": identity,
		"m_s-1":  scale(3.6),
		"mi_h-1": scale(1.609344),
		"kt":     scale(1.852),
		"[kn_i]": scale(1.852),
	},
	Pressure: {
		"Pa":        identity,
		"hPa":       scale(100),
		"mbar":      scale(100),
		"kPa":       scale(1000),
		"[in_i'Hg]": scale(3386.389),
	},
	Length: {
		"m":      identity,
		"km":     scale(1000),
		"cm":     scale(0.01),
		"mm":     scale(0.001),
		"ft":     scale(0.3048),
		"[ft_i]": scale(0.3048),
		"mi":     scale(1609.344),
		"[mi_i]": scale(1609.344),
	},
	Precipitation: {
		"mm":     identity,
		"cm":     scale(10),
		"m":      scale(1000),
		"in":     scale(25.4),
		"[in_i]": scale(25.4),
	},
	Angle: {
		"degree_(angle)": identity,
		"deg":            identity,
	},
	Percent: {
		"percent": identity,
		"%":       identity,
	},
}

// Convert turns value in unitCode into the canonical unit for d, rounded to
// 2 decimal places. ok is false if the unit isn't known for that dimension.
func Convert(d Dimension, unitCode string, value float64) (out float64, ok bool) {
	f, ok := table[d][Normalize(unitCode)]
	if !ok {
		return 0, false
	}
	return Round(f(value), 2), true
}

// Round rounds v to n decimal places.
func Round(v float64, n int) float64 {
	p := math.Pow(10, float64(n))
	return math.Round(v*p) / p
}
