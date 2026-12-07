package adapter

import (
	"context"
	"encoding/json"
	"fmt"
	"io"
	"math"
	"net/http"
	"net/url"
	"strconv"

	"github.com/MateEke/picture-frame/internal/state"
	"github.com/MateEke/picture-frame/internal/weather"
)

const openMeteoBaseURL = "https://api.open-meteo.com/v1/forecast"

// kelvinOffset converts the Celsius Open-Meteo returns into Kelvin for
// units = "standard".
const kelvinOffset = 273.15

// OpenMeteo fetches current conditions from Open-Meteo, which needs no API key.
// Coordinates are mandatory: unlike the keyed providers there is no notion of a
// default location, so startup only builds this once one is configured.
type OpenMeteo struct {
	lat     float64
	lon     float64
	units   string
	baseURL string
	client  *http.Client
}

// NewOpenMeteo builds an OpenMeteo fetcher; empty units defaults to "metric".
func NewOpenMeteo(lat, lon float64, units string) *OpenMeteo {
	if units == "" {
		units = defaultUnits
	}
	return &OpenMeteo{
		lat:     lat,
		lon:     lon,
		units:   units,
		baseURL: openMeteoBaseURL,
		client:  &http.Client{Timeout: requestTimeout},
	}
}

// openMeteoResponse is the subset of the /v1/forecast payload we use.
type openMeteoResponse struct {
	Current struct {
		Temperature float64 `json:"temperature_2m"`
		Humidity    float64 `json:"relative_humidity_2m"`
		WeatherCode int     `json:"weather_code"`
		IsDay       int     `json:"is_day"`
	} `json:"current"`
}

// Fetch retrieves current conditions for the configured coordinates.
func (o *OpenMeteo) Fetch(ctx context.Context) (state.WeatherPayload, error) {
	q := url.Values{}
	q.Set("latitude", strconv.FormatFloat(o.lat, 'f', -1, 64))
	q.Set("longitude", strconv.FormatFloat(o.lon, 'f', -1, 64))
	q.Set("current", "temperature_2m,relative_humidity_2m,weather_code,is_day")
	q.Set("timezone", "auto")
	// The API answers in Celsius by default; Fahrenheit is requested, Kelvin is
	// derived below because Open-Meteo does not serve it.
	if o.units == "imperial" {
		q.Set("temperature_unit", "fahrenheit")
	}

	req, err := http.NewRequestWithContext(ctx, http.MethodGet, o.baseURL+"?"+q.Encode(), nil)
	if err != nil {
		return state.WeatherPayload{}, fmt.Errorf("openmeteo: build request: %w", err)
	}

	resp, err := o.client.Do(req)
	if err != nil {
		return state.WeatherPayload{}, fmt.Errorf("openmeteo: request: %w", err)
	}
	defer func() { _ = resp.Body.Close() }()

	if resp.StatusCode != http.StatusOK {
		return state.WeatherPayload{}, fmt.Errorf("openmeteo: unexpected status %d", resp.StatusCode)
	}

	return parseOpenMeteo(resp.Body, o.units)
}

// parseOpenMeteo decodes a /v1/forecast response into a WeatherPayload. units
// only matters for Kelvin, which the API cannot serve directly.
func parseOpenMeteo(r io.Reader, units string) (state.WeatherPayload, error) {
	var body openMeteoResponse
	if err := json.NewDecoder(r).Decode(&body); err != nil {
		return state.WeatherPayload{}, fmt.Errorf("openmeteo: decode response: %w", err)
	}

	temp := body.Current.Temperature
	if units == "standard" {
		temp += kelvinOffset
	}
	return state.WeatherPayload{
		IconCode: weather.FromWMO(body.Current.WeatherCode, body.Current.IsDay == 1),
		Temp:     roundTemp(temp),
		Humidity: body.Current.Humidity,
	}, nil
}

// roundTemp rounds to one decimal so the kiosk overlay never renders
// "8.400000000000001".
func roundTemp(t float64) float64 {
	return math.Round(t*10) / 10
}
