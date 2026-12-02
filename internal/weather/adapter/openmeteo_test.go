package adapter

import (
	"context"
	"net/http"
	"net/http/httptest"
	"net/url"
	"strings"
	"testing"

	"github.com/MateEke/picture-frame/internal/state"
)

const openMeteoSample = `{
	"latitude": 47.5, "longitude": 19.05,
	"current": {
		"time": "2026-11-28T10:15",
		"temperature_2m": 8.44,
		"relative_humidity_2m": 81,
		"weather_code": 2,
		"is_day": 1
	}
}`

// newTestOpenMeteo builds the fetcher against a stub server and returns the
// captured raw query of the last request.
func newTestOpenMeteo(t *testing.T, lat, lon float64, units, body string) (*OpenMeteo, *string) {
	t.Helper()
	var rawQuery string
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		rawQuery = r.URL.RawQuery
		_, _ = w.Write([]byte(body))
	}))
	t.Cleanup(srv.Close)

	om := NewOpenMeteo(lat, lon, units)
	om.baseURL = srv.URL
	om.client = srv.Client()
	return om, &rawQuery
}

func TestOpenMeteoFetchSuccess(t *testing.T) {
	om, rawQuery := newTestOpenMeteo(t, 47.5, 19.05, "", openMeteoSample)

	got, err := om.Fetch(context.Background())
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	// 8.44 is rounded to one decimal, like OWM's own precision.
	want := state.WeatherPayload{IconCode: "03d", Temp: 8.4, Humidity: 81}
	if got != want {
		t.Errorf("payload = %+v, want %+v", got, want)
	}

	q, err := url.ParseQuery(*rawQuery)
	if err != nil {
		t.Fatalf("parse query: %v", err)
	}
	checks := map[string]string{
		"latitude":  "47.5",
		"longitude": "19.05",
		"current":   "temperature_2m,relative_humidity_2m,weather_code,is_day",
		"timezone":  "auto",
	}
	for key, want := range checks {
		if q.Get(key) != want {
			t.Errorf("query %s = %q, want %q", key, q.Get(key), want)
		}
	}
	if q.Has("temperature_unit") {
		t.Error("metric requests must not ask for a temperature unit")
	}
}

func TestOpenMeteoNightIcon(t *testing.T) {
	body := `{"current":{"temperature_2m":3,"relative_humidity_2m":90,"weather_code":0,"is_day":0}}`
	om, _ := newTestOpenMeteo(t, 1, 2, "", body)

	got, err := om.Fetch(context.Background())
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if got.IconCode != "01n" {
		t.Errorf("icon = %q, want 01n", got.IconCode)
	}
}

func TestOpenMeteoUnknownCodeIsCloud(t *testing.T) {
	body := `{"current":{"temperature_2m":3,"relative_humidity_2m":90,"weather_code":42,"is_day":1}}`
	om, _ := newTestOpenMeteo(t, 1, 2, "", body)

	got, err := om.Fetch(context.Background())
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if got.IconCode != "03d" {
		t.Errorf("icon = %q, want 03d for an unmapped WMO code", got.IconCode)
	}
}

func TestOpenMeteoUnits(t *testing.T) {
	cases := []struct {
		units    string
		wantFahr bool
		wantTemp float64
	}{
		{"metric", false, 8.4},
		{"imperial", true, 8.4}, // the stub returns Celsius; only the request changes
		{"standard", false, 281.6},
		{"", false, 8.4},
	}
	for _, tc := range cases {
		t.Run(tc.units, func(t *testing.T) {
			om, rawQuery := newTestOpenMeteo(t, 1, 2, tc.units, openMeteoSample)
			got, err := om.Fetch(context.Background())
			if err != nil {
				t.Fatalf("unexpected error: %v", err)
			}
			if got.Temp != tc.wantTemp {
				t.Errorf("temp = %v, want %v", got.Temp, tc.wantTemp)
			}
			q, err := url.ParseQuery(*rawQuery)
			if err != nil {
				t.Fatalf("parse query: %v", err)
			}
			if got := q.Get("temperature_unit") == "fahrenheit"; got != tc.wantFahr {
				t.Errorf("temperature_unit=fahrenheit is %v, want %v", got, tc.wantFahr)
			}
		})
	}
}

func TestParseOpenMeteoConvertsToKelvin(t *testing.T) {
	got, err := parseOpenMeteo(strings.NewReader(openMeteoSample), "standard")
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if got.Temp != 281.6 {
		t.Errorf("temp = %v, want 281.6", got.Temp)
	}
	if got.IconCode != "03d" || got.Humidity != 81 {
		t.Errorf("payload = %+v, want icon 03d and humidity 81", got)
	}
}

func TestOpenMeteoNon200(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		w.WriteHeader(http.StatusBadRequest)
	}))
	defer srv.Close()

	om := NewOpenMeteo(1, 2, "")
	om.baseURL = srv.URL
	om.client = srv.Client()

	_, err := om.Fetch(context.Background())
	if err == nil {
		t.Fatal("expected an error for a 400 response")
	}
	if !strings.Contains(err.Error(), "400") {
		t.Errorf("error %q should carry the status", err)
	}
}

func TestOpenMeteoDecodeError(t *testing.T) {
	om, _ := newTestOpenMeteo(t, 1, 2, "", `{"current":`)

	_, err := om.Fetch(context.Background())
	if err == nil {
		t.Fatal("expected an error for a truncated body")
	}
	if !strings.Contains(err.Error(), "decode") {
		t.Errorf("error %q should mention decoding", err)
	}
}
