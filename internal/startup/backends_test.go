package startup_test

import (
	"testing"

	"github.com/MateEke/picture-frame/internal/config"
	"github.com/MateEke/picture-frame/internal/startup"
	"github.com/MateEke/picture-frame/internal/testutil"
	weatheradapter "github.com/MateEke/picture-frame/internal/weather/adapter"
)

func TestNewDisplayController(t *testing.T) {
	tests := []struct {
		name    string
		cfg     config.DisplayConfig
		wantErr bool
	}{
		{"wlopm default requires output", config.DisplayConfig{Backend: "", Output: ""}, true},
		{"wlopm default with output", config.DisplayConfig{Backend: "", Output: "HDMI-A-1"}, false},
		{"wlopm explicit", config.DisplayConfig{Backend: config.DisplayBackendWlopm, Output: "HDMI-A-1"}, false},
		{"vcgencmd", config.DisplayConfig{Backend: config.DisplayBackendVcgencmd}, false},
		{"unknown backend", config.DisplayConfig{Backend: "bogus"}, true},
	}
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			ctrl, err := startup.NewDisplayController(testutil.NopLogger(), tc.cfg)
			if tc.wantErr {
				if err == nil {
					t.Fatal("expected an error, got nil")
				}
				return
			}
			if err != nil {
				t.Fatalf("unexpected error: %v", err)
			}
			if ctrl == nil {
				t.Error("got a nil controller")
			}
		})
	}
}

func TestWeatherEnabled(t *testing.T) {
	tests := []struct {
		name       string
		weather    config.WeatherConfig
		production bool
		want       bool
	}{
		{"api key in prod", config.WeatherConfig{APIKey: "k"}, true, true},
		{"api key in dev", config.WeatherConfig{APIKey: "k"}, false, true},
		{"configured (lat) in dev uses mock", config.WeatherConfig{Lat: 47.5}, false, true},
		{"configured (lon) in dev uses mock", config.WeatherConfig{Lon: 19.0}, false, true},
		{"no key, no location in dev disabled", config.WeatherConfig{}, false, false},
		{"configured but no key in prod disabled", config.WeatherConfig{Lat: 47.5}, true, false},
		{"no key in prod disabled", config.WeatherConfig{}, true, false},
	}
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			got := startup.WeatherEnabled(&config.Config{Weather: tc.weather}, tc.production)
			if got != tc.want {
				t.Errorf("got %v, want %v", got, tc.want)
			}
		})
	}
}

func TestBuildWeatherFetcher(t *testing.T) {
	tests := []struct {
		name       string
		weather    config.WeatherConfig
		production bool
		wantNil    bool
		wantOWM    bool // non-nil result: true = real OWM client, false = dev mock
	}{
		{"api key uses owm", config.WeatherConfig{APIKey: "k", Units: "metric"}, true, false, true},
		{"dev with location uses mock", config.WeatherConfig{Lat: 47.5}, false, false, false},
		{"dev without location disables", config.WeatherConfig{}, false, true, false},
		{"prod without key disables", config.WeatherConfig{Lat: 47.5}, true, true, false},
	}
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			got := startup.BuildWeatherFetcher(testutil.NopLogger(), &config.Config{Weather: tc.weather}, tc.production)
			if (got == nil) != tc.wantNil {
				t.Errorf("got nil = %v, want nil = %v", got == nil, tc.wantNil)
			}
			if tc.wantNil {
				return
			}
			if _, isOWM := got.(*weatheradapter.OWM); isOWM != tc.wantOWM {
				t.Errorf("OWM client = %v, want %v (got %T)", isOWM, tc.wantOWM, got)
			}
		})
	}
}

func TestNewRotatorWlopm(t *testing.T) {
	t.Setenv("XDG_RUNTIME_DIR", t.TempDir()) // keep the intent file out of the real runtime dir
	if r := startup.NewRotator(testutil.NopLogger(), config.DisplayConfig{Backend: config.DisplayBackendWlopm, Output: "HDMI-A-1"}); r == nil {
		t.Error("wlopm: expected a rotator")
	}
	if r := startup.NewRotator(testutil.NopLogger(), config.DisplayConfig{Backend: "", Output: "HDMI-A-1"}); r == nil {
		t.Error("empty backend (defaults to wlopm): expected a rotator")
	}
}

func TestNewRotatorVcgencmdNil(t *testing.T) {
	if r := startup.NewRotator(testutil.NopLogger(), config.DisplayConfig{Backend: config.DisplayBackendVcgencmd}); r != nil {
		t.Error("vcgencmd: expected nil rotator")
	}
}

func TestWeatherEnabledByProvider(t *testing.T) {
	tests := []struct {
		name       string
		weather    config.WeatherConfig
		production bool
		want       bool
	}{
		{"openmeteo with location", config.WeatherConfig{Provider: config.WeatherProviderOpenMeteo, Lat: 47.5}, true, true},
		{"openmeteo with lon only", config.WeatherConfig{Provider: config.WeatherProviderOpenMeteo, Lon: 19.0}, false, true},
		{"openmeteo without location", config.WeatherConfig{Provider: config.WeatherProviderOpenMeteo}, false, false},
		{"openmeteo ignores an api key", config.WeatherConfig{Provider: config.WeatherProviderOpenMeteo, APIKey: "k"}, true, false},
		{"unknown provider disables", config.WeatherConfig{Provider: "bogus", APIKey: "k"}, false, false},
	}
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			if got := startup.WeatherEnabled(&config.Config{Weather: tc.weather}, tc.production); got != tc.want {
				t.Errorf("got %v, want %v", got, tc.want)
			}
		})
	}
}

func TestBuildWeatherFetcherByProvider(t *testing.T) {
	tests := []struct {
		name       string
		weather    config.WeatherConfig
		production bool
		wantNil    bool
		wantOpen   bool // true = *weatheradapter.OpenMeteo
	}{
		{"openmeteo with location", config.WeatherConfig{Provider: config.WeatherProviderOpenMeteo, Lat: 47.5, Lon: 19.0}, true, false, true},
		{"openmeteo without location", config.WeatherConfig{Provider: config.WeatherProviderOpenMeteo}, false, true, false},
		{"unknown provider", config.WeatherConfig{Provider: "bogus", Lat: 47.5}, false, true, false},
	}
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			got := startup.BuildWeatherFetcher(testutil.NopLogger(), &config.Config{Weather: tc.weather}, tc.production)
			if (got == nil) != tc.wantNil {
				t.Fatalf("got nil = %v, want nil = %v", got == nil, tc.wantNil)
			}
			if tc.wantNil {
				return
			}
			if _, isOpen := got.(*weatheradapter.OpenMeteo); isOpen != tc.wantOpen {
				t.Errorf("Open-Meteo client = %v, want %v (got %T)", isOpen, tc.wantOpen, got)
			}
		})
	}
}
