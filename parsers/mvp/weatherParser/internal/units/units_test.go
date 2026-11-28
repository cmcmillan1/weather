package units

import "testing"

func TestConvert(t *testing.T) {
	cases := []struct {
		d    Dimension
		code string
		in   float64
		want float64
	}{
		{Temperature, "wmoUnit:degC", 3.3, 3.3},
		{Temperature, "wmoUnit:degF", 32, 0},
		{Temperature, "unit:degF", 212, 100},
		{Temperature, "wmoUnit:K", 273.15, 0},
		{Speed, "wmoUnit:km_h-1", 22.224, 22.22},
		{Speed, "wmoUnit:m_s-1", 10, 36},
		{Speed, "wmoUnit:kt", 10, 18.52},
		{Pressure, "wmoUnit:Pa", 101325, 101325},
		{Pressure, "wmoUnit:hPa", 1013.25, 101325},
		{Pressure, "[in_i'Hg]", 29.92, 101320.76},
		{Length, "wmoUnit:m", 16090, 16090},
		{Length, "wmoUnit:km", 16.09, 16090},
		{Length, "[mi_i]", 10, 16093.44},
		{Precipitation, "wmoUnit:mm", 0.254, 0.25},
		{Precipitation, "[in_i]", 1, 25.4},
		{Angle, "wmoUnit:degree_(angle)", 310, 310},
		{Percent, "wmoUnit:percent", 72.81, 72.81},
	}
	for _, c := range cases {
		got, ok := Convert(c.d, c.code, c.in)
		if !ok {
			t.Errorf("%s %s: not ok", c.d, c.code)
			continue
		}
		if got != c.want {
			t.Errorf("%s %s(%v) = %v, want %v", c.d, c.code, c.in, got, c.want)
		}
	}
}

func TestConvertUnknown(t *testing.T) {
	if _, ok := Convert(Length, "wmoUnit:furlong", 1); ok {
		t.Error("furlong should be unknown")
	}
	if _, ok := Convert(Temperature, "wmoUnit:Pa", 1); ok {
		t.Error("Pa is not a temperature")
	}
}

func TestNormalize(t *testing.T) {
	for in, want := range map[string]string{"wmoUnit:degC": "degC", "unit:degF": "degF", "degC": "degC"} {
		if got := Normalize(in); got != want {
			t.Errorf("Normalize(%q) = %q", in, got)
		}
	}
}
