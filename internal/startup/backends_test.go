package startup_test

import (
	"bytes"
	"context"
	"log/slog"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/MateEke/picture-frame/internal/config"
	displaypkg "github.com/MateEke/picture-frame/internal/display"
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

func TestResolveDisplay(t *testing.T) {
	dsi := displaypkg.Connector{Name: "DSI-1", Connected: true}
	forcedHDMI := displaypkg.Connector{Name: "HDMI-A-1", Connected: true}
	cases := []struct {
		name, backend, output string
		conns                 []displaypkg.Connector
		wantOutput, wantLog   string
	}{
		{"auto picks the panel", "", "", []displaypkg.Connector{forcedHDMI, dsi}, "DSI-1", "auto-detected output"},
		{"configured and attached", config.DisplayBackendWlopm, "DSI-1", []displaypkg.Connector{dsi}, "DSI-1", ""},
		{"configured but phantom", "", "HDMI-A-1", []displaypkg.Connector{forcedHDMI, dsi}, "HDMI-A-1", "no display attached"},
		{"vcgencmd untouched", config.DisplayBackendVcgencmd, "", []displaypkg.Connector{dsi}, "", ""},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			var buf bytes.Buffer
			log := slog.New(slog.NewTextHandler(&buf, nil))
			got := startup.ResolveDisplay(log, config.DisplayConfig{Backend: tc.backend, Output: tc.output, Rotation: 90}, tc.conns)
			if got.Output != tc.wantOutput || got.Rotation != 90 {
				t.Errorf("got output %q rotation %d, want %q and 90 kept", got.Output, got.Rotation, tc.wantOutput)
			}
			if tc.wantLog == "" && buf.Len() > 0 {
				t.Errorf("unexpected log: %s", buf.String())
			}
			if !strings.Contains(buf.String(), tc.wantLog) {
				t.Errorf("log %q missing %q", buf.String(), tc.wantLog)
			}
		})
	}
}

func TestWaitForSocket(t *testing.T) {
	path := filepath.Join(t.TempDir(), "wayland-0")
	go func() {
		time.Sleep(20 * time.Millisecond)
		_ = os.WriteFile(path, nil, 0o600)
	}()
	if !startup.WaitForSocket(context.Background(), path, 5*time.Second, 5*time.Millisecond) {
		t.Error("WaitForSocket = false, want true once the socket appears")
	}
}

func TestWaitForSocketTimesOut(t *testing.T) {
	missing := filepath.Join(t.TempDir(), "never")
	start := time.Now()
	if startup.WaitForSocket(context.Background(), missing, 30*time.Millisecond, 5*time.Millisecond) {
		t.Error("WaitForSocket = true for a missing socket")
	}
	if elapsed := time.Since(start); elapsed > time.Second {
		t.Errorf("took %v, want about the 30ms timeout", elapsed)
	}
}
