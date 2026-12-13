package httpapi_test

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/MateEke/picture-frame/internal/config"
	"github.com/MateEke/picture-frame/internal/httpapi"
	"github.com/MateEke/picture-frame/internal/plugins"
	"github.com/MateEke/picture-frame/internal/state"
	"github.com/MateEke/picture-frame/internal/testutil"
)

func TestPluginLifecycleRequiresInstallAndPersists(t *testing.T) {
	saved := defaultSaved()
	srv := httpapi.NewServer(httpapi.Config{
		Log:           testutil.NopLogger(),
		Screen:        &mockScreen{},
		Bus:           state.NewBus(),
		Store:         config.NewStore(saved, filepath.Join(t.TempDir(), "overrides.toml")),
		RunningConfig: saved,
	})

	enable := httptest.NewRecorder()
	srv.ServeHTTP(enable, httptest.NewRequest(http.MethodPost, "/api/plugins/layout/enable", nil))
	if enable.Code != http.StatusUnprocessableEntity {
		t.Fatalf("enable uninstalled plugin: got %d, want 422 (%s)", enable.Code, enable.Body.String())
	}

	install := httptest.NewRecorder()
	srv.ServeHTTP(install, httptest.NewRequest(http.MethodPost, "/api/plugins/layout/install", nil))
	if install.Code != http.StatusOK {
		t.Fatalf("install plugin: got %d, want 200 (%s)", install.Code, install.Body.String())
	}
	enable = httptest.NewRecorder()
	srv.ServeHTTP(enable, httptest.NewRequest(http.MethodPost, "/api/plugins/layout/enable", nil))
	if enable.Code != http.StatusOK {
		t.Fatalf("enable installed plugin: got %d, want 200 (%s)", enable.Code, enable.Body.String())
	}
	if !strings.Contains(enable.Body.String(), `"installed":true`) ||
		!strings.Contains(enable.Body.String(), `"enabled":true`) {
		t.Fatalf("lifecycle state was not returned: %s", enable.Body.String())
	}
}

func TestPluginActivationSwitchPersistsState(t *testing.T) {
	saved := defaultSaved()
	srv := httpapi.NewServer(httpapi.Config{
		Log:           testutil.NopLogger(),
		Screen:        &mockScreen{},
		Bus:           state.NewBus(),
		Store:         config.NewStore(saved, filepath.Join(t.TempDir(), "overrides.toml")),
		RunningConfig: saved,
	})

	activate := httptest.NewRecorder()
	srv.ServeHTTP(activate, httptest.NewRequest(http.MethodPost, "/api/plugins/layout/activate", nil))
	if activate.Code != http.StatusOK {
		t.Fatalf("activate plugin: got %d, want 200 (%s)", activate.Code, activate.Body.String())
	}
	if !strings.Contains(activate.Body.String(), `"installed":true`) ||
		!strings.Contains(activate.Body.String(), `"enabled":true`) {
		t.Fatalf("activation state was not returned: %s", activate.Body.String())
	}

	deactivate := httptest.NewRecorder()
	srv.ServeHTTP(deactivate, httptest.NewRequest(http.MethodPost, "/api/plugins/layout/deactivate", nil))
	if deactivate.Code != http.StatusOK {
		t.Fatalf("deactivate plugin: got %d, want 200 (%s)", deactivate.Code, deactivate.Body.String())
	}
	if !strings.Contains(deactivate.Body.String(), `"installed":true`) ||
		!strings.Contains(deactivate.Body.String(), `"enabled":false`) {
		t.Fatalf("deactivation state was not returned: %s", deactivate.Body.String())
	}
}

func TestPluginSettingsAndHistoryEndpoint(t *testing.T) {
	saved := defaultSaved()
	saved.Plugins.Layout.Installed = true
	saved.Plugins.Layout.Enabled = true
	saved.Plugins.History.Installed = true
	saved.Plugins.History.Enabled = true
	history, err := plugins.NewHistory(
		filepath.Join(t.TempDir(), "history.jsonl"),
		testutil.NopLogger(),
		saved.Plugins.History.RetentionDays,
		true,
	)
	if err != nil {
		t.Fatal(err)
	}
	if err := history.Record(plugins.Sample{
		Timestamp: time.Now(),
		Source:    "ble",
		Label:     "Bedroom",
		Value:     21.5,
	}); err != nil {
		t.Fatal(err)
	}
	if err := history.Record(plugins.Sample{
		Timestamp: time.Now().Add(time.Minute),
		Source:    "ble",
		Label:     "Bedroom",
		Value:     22.5,
	}); err != nil {
		t.Fatal(err)
	}
	if err := history.Record(plugins.Sample{
		Timestamp: time.Now().Add(time.Minute),
		Kind:      "humidity",
		Source:    "ble",
		Label:     "Bedroom",
		Value:     47,
	}); err != nil {
		t.Fatal(err)
	}
	srv := httpapi.NewServer(httpapi.Config{
		Log:           testutil.NopLogger(),
		Screen:        &mockScreen{},
		Bus:           state.NewBus(),
		Store:         config.NewStore(saved, filepath.Join(t.TempDir(), "overrides.toml")),
		RunningConfig: saved,
		History:       history,
	})

	settings := httptest.NewRecorder()
	settingsRequest := httptest.NewRequest(http.MethodPut, "/api/plugins/layout", strings.NewReader(
		`{"position":"custom","items":{"clock":{"x":14,"y":22},"readings":{"x":74,"y":73},"chart":{"x":90,"y":12}}}`,
	))
	settingsRequest.Header.Set("Content-Type", "application/json")
	srv.ServeHTTP(settings, settingsRequest)
	if settings.Code != http.StatusOK || !strings.Contains(settings.Body.String(), `"position":"custom"`) ||
		!strings.Contains(settings.Body.String(), `"clock":{"x":14,"y":22}`) {
		t.Fatalf("update plugin settings: got %d (%s)", settings.Code, settings.Body.String())
	}

	historySettings := httptest.NewRecorder()
	historySettingsRequest := httptest.NewRequest(http.MethodPut, "/api/plugins/temperature-history", strings.NewReader(`{"show_on_frame":true}`))
	historySettingsRequest.Header.Set("Content-Type", "application/json")
	srv.ServeHTTP(historySettings, historySettingsRequest)
	if historySettings.Code != http.StatusOK || !strings.Contains(historySettings.Body.String(), `"show_on_frame":true`) {
		t.Fatalf("enable frame chart: got %d (%s)", historySettings.Code, historySettings.Body.String())
	}

	readings := httptest.NewRecorder()
	srv.ServeHTTP(readings, httptest.NewRequest(
		http.MethodGet,
		"/api/plugins/temperature-history/history?hours=24&limit=1&kind=temperature",
		nil,
	))
	var result []plugins.Sample
	if readings.Code != http.StatusOK || json.Unmarshal(readings.Body.Bytes(), &result) != nil ||
		len(result) != 1 || result[0].Kind != "temperature" || result[0].Value != 22.5 {
		t.Fatalf("get downsampled history: got %d (%s)", readings.Code, readings.Body.String())
	}

	humidity := httptest.NewRecorder()
	srv.ServeHTTP(humidity, httptest.NewRequest(
		http.MethodGet,
		"/api/plugins/temperature-history/history?hours=24&kind=humidity",
		nil,
	))
	result = nil
	if humidity.Code != http.StatusOK || json.Unmarshal(humidity.Body.Bytes(), &result) != nil ||
		len(result) != 1 || result[0].Kind != "humidity" || result[0].Value != 47 {
		t.Fatalf("get humidity history: got %d (%s)", humidity.Code, humidity.Body.String())
	}
}

func TestPluginDesignEndpointUpdatesPositionsAndStylesTogether(t *testing.T) {
	saved := defaultSaved()
	saved.Plugins.Layout.Installed = true
	saved.Plugins.Quote.Installed = true
	store := config.NewStore(saved, filepath.Join(t.TempDir(), "overrides.toml"))
	srv := httpapi.NewServer(httpapi.Config{
		Log:           testutil.NopLogger(),
		Screen:        &mockScreen{},
		Bus:           state.NewBus(),
		Store:         store,
		RunningConfig: saved,
	})
	request := httptest.NewRequest(http.MethodPut, "/api/plugins/design", strings.NewReader(
		`{"position":"cinematic","items":{"clock":{"x":18,"y":18},"readings":{"x":80,"y":20},"chart":{"x":84,"y":83}},"styles":{"clock":{"color":"#e8d9ff","tone":"cool","shadow":"strong"},"readings":{"color":"#ffffff","tone":"dark","shadow":"soft"},"chart":{"color":"#fff8f0","tone":"warm","shadow":"none"}},"quote_position":{"x":50,"y":53},"quote_style":{"color":"#fff3d6","tone":"dark","shadow":"strong"}}`,
	))
	request.Header.Set("Content-Type", "application/json")
	response := httptest.NewRecorder()
	srv.ServeHTTP(response, request)
	if response.Code != http.StatusOK {
		t.Fatalf("save plugin design: got %d (%s)", response.Code, response.Body.String())
	}

	got := store.Snapshot()
	if got.Plugins.Layout.Position != "cinematic" ||
		got.Plugins.Layout.Items.Clock != (config.ElementPosition{X: 18, Y: 18}) ||
		got.Plugins.Layout.Styles.Clock.Tone != "cool" ||
		got.Plugins.Layout.Styles.Chart.Shadow != "none" ||
		got.Plugins.Quote.Position != (config.ElementPosition{X: 50, Y: 53}) ||
		got.Plugins.Quote.Tone != "dark" {
		t.Fatalf("design was not applied atomically: %+v", got.Plugins)
	}
}

func TestDailyQuoteFetchesConfiguredJSONField(t *testing.T) {
	quoteServer := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		_, _ = w.Write([]byte(`{"data":{"quote":"A little progress each day."}}`))
	}))
	defer quoteServer.Close()

	saved := defaultSaved()
	saved.Plugins.Quote = config.QuotePluginConfig{
		Installed: true,
		Enabled:   true,
		URL:       quoteServer.URL,
		JSONPath:  "data.quote",
		Refresh:   config.Duration{Duration: time.Hour},
	}
	srv := httpapi.NewServer(httpapi.Config{
		Log:           testutil.NopLogger(),
		Screen:        &mockScreen{},
		Bus:           state.NewBus(),
		Store:         config.NewStore(saved, filepath.Join(t.TempDir(), "overrides.toml")),
		RunningConfig: saved,
	})
	response := httptest.NewRecorder()
	srv.ServeHTTP(response, httptest.NewRequest(http.MethodGet, "/api/plugins/daily-quote/quote", nil))
	if response.Code != http.StatusOK {
		t.Fatalf("quote request: got %d, want 200 (%s)", response.Code, response.Body.String())
	}
	var result struct {
		Text string `json:"text"`
	}
	if err := json.Unmarshal(response.Body.Bytes(), &result); err != nil {
		t.Fatal(err)
	}
	if result.Text != "A little progress each day." {
		t.Fatalf("quote text = %q", result.Text)
	}
}

func TestDailyQuoteExtractsRSS2JSONArrayDescription(t *testing.T) {
	quoteServer := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		_, _ = w.Write([]byte(`{"items":[{"description":"<p>For God so loved the world &amp; gave.</p>"}]}`))
	}))
	defer quoteServer.Close()

	saved := defaultSaved()
	saved.Plugins.Quote = config.QuotePluginConfig{
		Installed:  true,
		Enabled:    true,
		URL:        quoteServer.URL,
		JSONPath:   "items.0.description",
		Refresh:    config.Duration{Duration: time.Hour},
		FontFamily: "sans",
		Color:      "#fff8f0",
		FontSize:   1.25,
		Position:   config.ElementPosition{X: 50, Y: 86},
	}
	srv := httpapi.NewServer(httpapi.Config{
		Log:           testutil.NopLogger(),
		Screen:        &mockScreen{},
		Bus:           state.NewBus(),
		Store:         config.NewStore(saved, filepath.Join(t.TempDir(), "overrides.toml")),
		RunningConfig: saved,
	})
	response := httptest.NewRecorder()
	srv.ServeHTTP(response, httptest.NewRequest(http.MethodGet, "/api/plugins/daily-quote/quote", nil))
	if response.Code != http.StatusOK {
		t.Fatalf("RSS2JSON quote request: got %d, want 200 (%s)", response.Code, response.Body.String())
	}
	var result struct {
		Text string `json:"text"`
	}
	if err := json.Unmarshal(response.Body.Bytes(), &result); err != nil {
		t.Fatal(err)
	}
	if result.Text != "For God so loved the world & gave." {
		t.Fatalf("quote text = %q", result.Text)
	}
}

func TestQuoteSettingsUpdateStyleAndPosition(t *testing.T) {
	saved := defaultSaved()
	saved.Plugins.Quote = config.QuotePluginConfig{
		Installed:  true,
		Enabled:    true,
		URL:        "https://quotes.example/api",
		Refresh:    config.Duration{Duration: time.Hour},
		FontFamily: "sans",
		Color:      "#fff8f0",
		FontSize:   1.25,
		Position:   config.ElementPosition{X: 50, Y: 86},
	}
	srv := httpapi.NewServer(httpapi.Config{
		Log:           testutil.NopLogger(),
		Screen:        &mockScreen{},
		Bus:           state.NewBus(),
		Store:         config.NewStore(saved, filepath.Join(t.TempDir(), "overrides.toml")),
		RunningConfig: saved,
	})
	request := httptest.NewRequest(http.MethodPut, "/api/plugins/daily-quote", strings.NewReader(
		`{"font_family":"serif","color":"#124578","font_size":2.5,"quote_position":{"x":35,"y":70}}`,
	))
	request.Header.Set("Content-Type", "application/json")
	response := httptest.NewRecorder()
	srv.ServeHTTP(response, request)
	if response.Code != http.StatusOK {
		t.Fatalf("update quote appearance: got %d (%s)", response.Code, response.Body.String())
	}
	var result []httpapi.PluginDTO
	if err := json.Unmarshal(response.Body.Bytes(), &result); err != nil {
		t.Fatal(err)
	}
	for _, plugin := range result {
		if plugin.ID == "daily-quote" {
			if plugin.FontFamily != "serif" || plugin.Color != "#124578" || plugin.FontSize != 2.5 ||
				plugin.QuotePosition == nil || *plugin.QuotePosition != (config.ElementPosition{X: 35, Y: 70}) {
				t.Fatalf("quote appearance not returned: %+v", plugin)
			}
			return
		}
	}
	t.Fatal("quote plugin missing from settings response")
}
