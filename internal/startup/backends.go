package startup

import (
	"fmt"
	"log/slog"
	"os"

	"github.com/MateEke/picture-frame/internal/config"
	displaypkg "github.com/MateEke/picture-frame/internal/display"
	displayadapter "github.com/MateEke/picture-frame/internal/display/adapter"
	"github.com/MateEke/picture-frame/internal/weather"
	weatheradapter "github.com/MateEke/picture-frame/internal/weather/adapter"
	weathermock "github.com/MateEke/picture-frame/internal/weather/mock"
)

// NewDisplayController builds the production controller: wlopm (default) or
// vcgencmd (legacy fkms).
func NewDisplayController(log *slog.Logger, cfg config.DisplayConfig) (displaypkg.Controller, error) {
	switch cfg.Backend {
	case "", config.DisplayBackendWlopm:
		if cfg.Output == "" {
			return nil, fmt.Errorf("display.output is required for the %s backend", config.DisplayBackendWlopm)
		}
		log.Info("display: using wlopm", "output", cfg.Output)
		return displayadapter.NewWlopm(cfg.Output, log), nil
	case config.DisplayBackendVcgencmd:
		log.Info("display: using vcgencmd (legacy fkms)")
		return displayadapter.NewVcgencmd(), nil
	default:
		return nil, fmt.Errorf("unknown display backend %q", cfg.Backend)
	}
}

// NewRotator builds the wlr-randr rotator; nil on vcgencmd (nothing to rotate).
func NewRotator(log *slog.Logger, cfg config.DisplayConfig) displaypkg.Rotator {
	if cfg.Backend != "" && cfg.Backend != config.DisplayBackendWlopm {
		return nil
	}
	return displayadapter.NewWlrRandr(cfg.Output, cfg.Rotation, os.Getenv("XDG_RUNTIME_DIR"), log)
}

// WeatherEnabled reports whether a weather fetcher runs: real OWM when an api_key
// is set, or the dev mock when weather is otherwise configured (a location is set).
func WeatherEnabled(cfg *config.Config, production bool) bool {
	// The switch keeps an unset provider byte-for-byte equivalent to the original
	// behaviour; new providers are strictly opt-in.
	switch cfg.Weather.Provider {
	case config.WeatherProviderOpenMeteo:
		return cfg.Weather.HasLocation()
	case "":
		if cfg.Weather.APIKey != "" {
			return true
		}
		return !production && cfg.Weather.HasLocation()
	default:
		return false
	}
}

// BuildWeatherFetcher returns the selected provider's client, the static dev
// mock when the legacy path is configured without a key, or nil to disable
// weather.
func BuildWeatherFetcher(log *slog.Logger, cfg *config.Config, production bool) weather.Fetcher {
	switch cfg.Weather.Provider {
	case config.WeatherProviderOpenMeteo:
		if !cfg.Weather.HasLocation() {
			log.Info("weather: disabled (openmeteo needs lat/lon)")
			return nil
		}
		log.Info("weather: using Open-Meteo", "lat", cfg.Weather.Lat, "lon", cfg.Weather.Lon, "units", cfg.Weather.Units)
		return weatheradapter.NewOpenMeteo(cfg.Weather.Lat, cfg.Weather.Lon, cfg.Weather.Units)
	case "":
		if !WeatherEnabled(cfg, production) {
			log.Info("weather: disabled (not configured)")
			return nil
		}
		if cfg.Weather.APIKey != "" {
			log.Info("weather: using OpenWeatherMap", "lat", cfg.Weather.Lat, "lon", cfg.Weather.Lon, "units", cfg.Weather.Units)
			return weatheradapter.NewOWM(cfg.Weather.APIKey, cfg.Weather.Lat, cfg.Weather.Lon, cfg.Weather.Units)
		}
		log.Info("weather: using static mock (development mode)")
		return weathermock.NewDefault()
	default:
		log.Error("weather: unknown provider; weather disabled", "provider", cfg.Weather.Provider)
		return nil
	}
}
