package startup

import (
	"context"
	"fmt"
	"log/slog"
	"os"
	"time"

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

// ResolveDisplay returns cfg with Output resolved against the attached connectors,
// warning when a configured output has nothing behind it. vcgencmd has no output.
func ResolveDisplay(log *slog.Logger, cfg config.DisplayConfig, conns []displaypkg.Connector) config.DisplayConfig {
	if cfg.Backend == config.DisplayBackendVcgencmd {
		return cfg
	}
	out := displaypkg.ResolveOutput(cfg.Output, conns)
	switch {
	case cfg.Output == "":
		log.Info("display: auto-detected output", "output", out)
	case !displaypkg.IsAttached(out, conns):
		log.Warn("display: no display attached to the configured output", "output", out, "attached", displaypkg.AttachedOutputs(conns))
	}
	cfg.Output = out
	return cfg
}

// WaitForSocket polls until path exists or timeout passes, reporting whether it
// appeared. Lets startup apply the output layout before the kiosk browser maps.
func WaitForSocket(ctx context.Context, path string, timeout, poll time.Duration) bool {
	ctx, cancel := context.WithTimeout(ctx, timeout)
	defer cancel()
	tick := time.NewTicker(poll)
	defer tick.Stop()
	for {
		if _, err := os.Stat(path); err == nil {
			return true
		}
		select {
		case <-ctx.Done():
			return false
		case <-tick.C:
		}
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
	if cfg.Weather.APIKey != "" {
		return true
	}
	return !production && weatherConfigured(cfg)
}

// weatherConfigured reports whether the [weather] block sets a location.
func weatherConfigured(cfg *config.Config) bool {
	return cfg.Weather.Lat != 0 || cfg.Weather.Lon != 0
}

// BuildWeatherFetcher returns the OWM client when an API key is set, the static
// dev mock when weather is configured without a key, or nil to disable weather.
func BuildWeatherFetcher(log *slog.Logger, cfg *config.Config, production bool) weather.Fetcher {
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
}
