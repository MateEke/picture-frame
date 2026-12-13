package plugins

import (
	"encoding/json"
	"os"
	"path/filepath"
	"testing"
	"time"

	"github.com/MateEke/picture-frame/internal/state"
	"github.com/MateEke/picture-frame/internal/testutil"
)

func TestHistoryPersistsAndPrunesSamples(t *testing.T) {
	path := filepath.Join(t.TempDir(), "history.jsonl")
	now := time.Now().UTC()
	history, err := NewHistory(path, testutil.NopLogger(), 2, true)
	if err != nil {
		t.Fatal(err)
	}
	history.now = func() time.Time { return now }

	if err := history.Record(Sample{Timestamp: now.Add(-72 * time.Hour), Source: "ble", Label: "Bedroom", Value: 19.5}); err != nil {
		t.Fatal(err)
	}
	if err := history.Record(Sample{Timestamp: now.Add(-time.Hour), Source: "internet", Label: "Internet", Value: 8.2}); err != nil {
		t.Fatal(err)
	}

	got := history.Query(now.Add(-48 * time.Hour))
	if len(got) != 1 || got[0].Source != "internet" || got[0].Value != 8.2 {
		t.Fatalf("Query() = %+v, want only the recent internet sample", got)
	}

	reloaded, err := NewHistory(path, testutil.NopLogger(), 2, true)
	if err != nil {
		t.Fatal(err)
	}
	got = reloaded.Query(now.Add(-48 * time.Hour))
	if len(got) != 1 || got[0].Label != "Internet" {
		t.Fatalf("reloaded Query() = %+v, want persisted recent sample", got)
	}
}

func TestDisabledHistoryDoesNotRecord(t *testing.T) {
	history, err := NewHistory(filepath.Join(t.TempDir(), "history.jsonl"), testutil.NopLogger(), 7, false)
	if err != nil {
		t.Fatal(err)
	}
	if err := history.Record(Sample{Timestamp: time.Now(), Source: "ble", Label: "Bedroom", Value: 20}); err != nil {
		t.Fatal(err)
	}
	if got := history.Query(time.Time{}); len(got) != 0 {
		t.Fatalf("disabled history stored samples: %+v", got)
	}
}

func TestHistoryQueryDownsampledKeepsSeriesEndpoints(t *testing.T) {
	now := time.Now().UTC()
	history, err := NewHistory(filepath.Join(t.TempDir(), "history.jsonl"), testutil.NopLogger(), 7, true)
	if err != nil {
		t.Fatal(err)
	}
	for i := range 5 {
		if err := history.Record(Sample{
			Timestamp: now.Add(time.Duration(i) * time.Minute),
			Source:    "ble",
			Label:     "Bedroom",
			Value:     float64(20 + i),
		}); err != nil {
			t.Fatal(err)
		}
	}

	got := history.QueryDownsampled(now.Add(-time.Hour), 3)
	if len(got) != 3 || got[0].Value != 20 || got[2].Value != 24 {
		t.Fatalf("QueryDownsampled() = %+v, want three points including first and last", got)
	}
}

func TestHistoryQueryDownsampledKeepsKindsAsSeparateSeries(t *testing.T) {
	now := time.Now().UTC()
	history, err := NewHistory(filepath.Join(t.TempDir(), "history.jsonl"), testutil.NopLogger(), 7, true)
	if err != nil {
		t.Fatal(err)
	}
	for _, sample := range []Sample{
		{Timestamp: now, Kind: "temperature", Source: "ble", Label: "Bedroom", Value: 20},
		{Timestamp: now.Add(time.Minute), Kind: "temperature", Source: "ble", Label: "Bedroom", Value: 21},
		{Timestamp: now, Kind: "humidity", Source: "ble", Label: "Bedroom", Value: 45},
		{Timestamp: now.Add(time.Minute), Kind: "humidity", Source: "ble", Label: "Bedroom", Value: 47},
	} {
		if err := history.Record(sample); err != nil {
			t.Fatal(err)
		}
	}

	got := history.QueryDownsampled(now.Add(-time.Hour), 1)
	if len(got) != 2 {
		t.Fatalf("QueryDownsampled() returned %d samples, want both kinds: %+v", len(got), got)
	}
	values := map[string]float64{}
	for _, sample := range got {
		values[sample.Kind] = sample.Value
	}
	if values["temperature"] != 21 || values["humidity"] != 47 {
		t.Fatalf("downsampled kinds = %v, want latest temperature and humidity values", values)
	}
}

func TestHistoryLoadsLegacySamplesAsTemperature(t *testing.T) {
	path := filepath.Join(t.TempDir(), "history.jsonl")
	legacy, err := json.Marshal(map[string]any{
		"timestamp": time.Now().UTC(),
		"source":    "ble",
		"label":     "Bedroom",
		"value":     21.5,
	})
	if err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(path, append(legacy, '\n'), 0o600); err != nil {
		t.Fatal(err)
	}
	history, err := NewHistory(path, testutil.NopLogger(), 7, true)
	if err != nil {
		t.Fatal(err)
	}
	got := history.Query(time.Now().Add(-time.Hour))
	if len(got) != 1 || got[0].Kind != "temperature" {
		t.Fatalf("legacy history sample = %+v, want temperature kind", got)
	}
}

func TestHistorySamplesFromSensorAndWeatherPayloads(t *testing.T) {
	now := time.Now().UTC()
	sensorSamples := historySamplesFromPayload(state.SensorPayload{
		DeviceID:  "ble-1",
		Source:    "ble",
		Role:      "Bedroom",
		Kind:      "humidity",
		Value:     47,
		Timestamp: now,
	}, now)
	if len(sensorSamples) != 1 || sensorSamples[0].Kind != "humidity" || sensorSamples[0].Value != 47 {
		t.Fatalf("sensor history samples = %+v, want humidity sample", sensorSamples)
	}

	weatherSamples := historySamplesFromPayload(state.WeatherPayload{
		IconCode: "01d",
		Temp:     68,
		Humidity: 52,
		Units:    "imperial",
	}, now)
	if len(weatherSamples) != 2 ||
		weatherSamples[0].Kind != "temperature" || weatherSamples[0].Value != 20 ||
		weatherSamples[1].Kind != "humidity" || weatherSamples[1].Value != 52 {
		t.Fatalf("weather history samples = %+v, want normalized temperature and humidity", weatherSamples)
	}
}

func TestWeatherTemperaturesNormalizeToCelsius(t *testing.T) {
	tests := []struct {
		units string
		value float64
		want  float64
	}{
		{units: "metric", value: 20, want: 20},
		{units: "imperial", value: 68, want: 20},
		{units: "standard", value: 293.15, want: 20},
		{units: "", value: 20, want: 20},
	}
	for _, tc := range tests {
		if got := weatherCelsius(tc.value, tc.units); got < tc.want-0.01 || got > tc.want+0.01 {
			t.Errorf("weatherCelsius(%v, %q) = %v, want %v", tc.value, tc.units, got, tc.want)
		}
	}
}
