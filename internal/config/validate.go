package config

import (
	"fmt"
	"net/url"
	"slices"
	"strconv"
	"strings"
	"time"
)

// Validate checks structural invariants; backends validate external references
// (e.g. decoder names) at startup.
func (c *Config) Validate() error {
	seenID := map[string]bool{}
	// A reused overlay key means two sensors would clobber each other on the kiosk.
	keyOwner := map[string]string{}
	hasSubscriber := false
	for _, sensor := range c.Sensors {
		if sensor.ID == "" {
			return fmt.Errorf("sensor missing id")
		}
		if seenID[sensor.ID] {
			return fmt.Errorf("duplicate sensor id %q", sensor.ID)
		}
		seenID[sensor.ID] = true
		if err := sensor.validate(); err != nil {
			return fmt.Errorf("sensor %q: %w", sensor.ID, err)
		}
		if sensor.Type == "mqtt-subscriber" {
			hasSubscriber = true
		}
		roleKey := sensor.roleKey()
		for _, kind := range sensor.kinds() {
			key := overlayKey(roleKey, kind)
			if prior, ok := keyOwner[key]; ok {
				return fmt.Errorf(
					"sensors %q and %q both publish (role=%q, kind=%q); they would collide on the overlay",
					prior, sensor.ID, roleKey, kind)
			}
			keyOwner[key] = sensor.ID
		}
	}
	if err := c.Weather.validate(); err != nil {
		return fmt.Errorf("weather: %w", err)
	}
	if err := c.Mqtt.validate(hasSubscriber); err != nil {
		return fmt.Errorf("mqtt: %w", err)
	}
	if err := c.Library.validate(); err != nil {
		return fmt.Errorf("library: %w", err)
	}
	if err := c.Display.validate(); err != nil {
		return fmt.Errorf("display: %w", err)
	}
	if err := c.WiFi.validate(); err != nil {
		return fmt.Errorf("wifi: %w", err)
	}
	if err := c.Updater.validate(); err != nil {
		return fmt.Errorf("updater: %w", err)
	}
	if err := c.Slideshow.validate(); err != nil {
		return fmt.Errorf("slideshow: %w", err)
	}
	if err := c.Plugins.validate(); err != nil {
		return fmt.Errorf("plugins: %w", err)
	}
	return nil
}

func (s SlideshowConfig) validate() error {
	// A factor <= 1 would classify every image as an outlier, pairing everything.
	if s.SplitScreen && s.PairThreshold <= 1.0 {
		return fmt.Errorf("pair_threshold must be > 1 when split_screen is enabled, got %v", s.PairThreshold)
	}
	return nil
}

func (u UpdaterConfig) validate() error {
	if u.UpdateHour < 0 || u.UpdateHour > 23 {
		return fmt.Errorf("update_hour %d out of range 0–23", u.UpdateHour)
	}
	return nil
}

func (s SensorConfig) validate() error {
	switch s.Type {
	case "ble":
		if s.MAC == "" {
			return fmt.Errorf("ble sensor missing mac")
		}
		for i, char := range s.Characteristics {
			if char.UUID == "" {
				return fmt.Errorf("characteristic[%d] missing uuid", i)
			}
			if char.Kind == "" {
				return fmt.Errorf("characteristic[%d] missing kind", i)
			}
			if char.Decoder == "" {
				return fmt.Errorf("characteristic[%d] missing decoder", i)
			}
		}
	case "mqtt-subscriber":
		if s.Topic == "" {
			return fmt.Errorf("mqtt-subscriber missing topic")
		}
		if s.Kind == "" {
			return fmt.Errorf("mqtt-subscriber missing kind")
		}
		if s.Parser == "" {
			return fmt.Errorf("mqtt-subscriber missing parser")
		}
	case "mock":
		// no required fields
	case "":
		return fmt.Errorf("missing type")
	default:
		return fmt.Errorf("unknown type %q (valid: ble, mqtt-subscriber, mock)", s.Type)
	}
	return nil
}

func (w WiFiConfig) validate() error {
	if w.APSSID == "" {
		return nil
	}
	if w.APTimeoutMinutes <= 0 {
		return fmt.Errorf("ap_timeout_minutes must be positive when ap_ssid is set")
	}
	if w.ScanIntervalMinutes <= 0 {
		return fmt.Errorf("scan_interval_minutes must be positive when ap_ssid is set")
	}
	return nil
}

func (d DisplayConfig) validate() error {
	switch d.Backend {
	case "", DisplayBackendWlopm, DisplayBackendVcgencmd:
	default:
		return fmt.Errorf("unknown backend %q (valid: %s, %s)", d.Backend, DisplayBackendWlopm, DisplayBackendVcgencmd)
	}
	if d.Timezone != "" {
		if _, err := time.LoadLocation(d.Timezone); err != nil {
			return fmt.Errorf("unknown timezone %q: %w", d.Timezone, err)
		}
	}
	switch d.Rotation {
	case 0, 90, 180, 270:
	default:
		return fmt.Errorf("rotation must be 0, 90, 180 or 270, got %d", d.Rotation)
	}
	return d.Schedule.validate()
}

func (s ScheduleConfig) validate() error {
	if s.OffAt != "" {
		if _, err := ParseClock(s.OffAt); err != nil {
			return fmt.Errorf("schedule.off_at: %w", err)
		}
	}
	if s.OnAt != "" {
		if _, err := ParseClock(s.OnAt); err != nil {
			return fmt.Errorf("schedule.on_at: %w", err)
		}
	}
	if s.OffAt != "" && s.OffAt == s.OnAt {
		return fmt.Errorf("schedule: off and on times can't be the same")
	}
	return nil
}

func (l LibraryConfig) validate() error {
	switch l.Backend {
	case "", BackendFS:
		return nil
	case BackendImmich:
		if l.Immich.ShareURL == "" {
			return fmt.Errorf("immich.share_url required when backend is immich")
		}
		return nil
	default:
		return fmt.Errorf("unknown backend %q (valid: %s, %s)", l.Backend, BackendFS, BackendImmich)
	}
}

func (m MqttConfig) validate(hasSubscriber bool) error {
	if !m.Bridge.Enabled && !hasSubscriber {
		return nil
	}
	if m.Broker == "" {
		return fmt.Errorf("broker required (bridge enabled or mqtt-subscriber sensors present)")
	}
	if err := validateBrokerURL(m.Broker); err != nil {
		return err
	}
	if !m.Bridge.Enabled {
		return nil
	}
	switch {
	case m.Bridge.NodeID == "":
		return fmt.Errorf("bridge.node_id required when bridge enabled")
	case m.Bridge.BaseTopic == "":
		return fmt.Errorf("bridge.base_topic required when bridge enabled")
	case m.Bridge.DiscoveryPrefix == "":
		return fmt.Errorf("bridge.discovery_prefix required when bridge enabled")
	default:
		return nil
	}
}

// brokerSchemes are the transports paho can dial.
var brokerSchemes = []string{"tcp", "mqtt", "tcps", "ssl", "tls", "mqtts", "mqtt+ssl", "ws", "wss", "unix"}

// validateBrokerURL rejects what paho's AddBroker would silently drop, which
// leaves the client retrying with no servers. Mirrors AddBroker's defaulting.
func validateBrokerURL(broker string) error {
	normalized := broker
	if !strings.Contains(normalized, "://") {
		normalized = "tcp://" + normalized
	}
	u, err := url.Parse(normalized)
	if err != nil {
		return fmt.Errorf("invalid broker %q: %w", broker, err)
	}
	if !slices.Contains(brokerSchemes, u.Scheme) {
		return fmt.Errorf("invalid broker %q: unsupported scheme %q, e.g. tcp://broker:1883", broker, u.Scheme)
	}
	return nil
}

func (w WeatherConfig) validate() error {
	switch w.Units {
	case "", "standard", "metric", "imperial":
		return nil
	default:
		return fmt.Errorf("invalid units %q (valid: standard, metric, imperial)", w.Units)
	}
}

func (p PluginsConfig) validate() error {
	if err := p.Layout.validate(); err != nil {
		return err
	}
	if err := p.Quote.validate(); err != nil {
		return err
	}
	return p.History.validate()
}

func (p LayoutPluginConfig) validate() error {
	if p.Enabled && !p.Installed {
		return fmt.Errorf("layout plugin cannot be enabled before installation")
	}
	if p.Installed {
		switch p.Position {
		case "bottom", "top", "left", "custom", "cinematic", "gallery", "minimal":
		default:
			return fmt.Errorf("layout.position must be a supported preset or custom")
		}
		for _, item := range []struct {
			name     string
			position ElementPosition
		}{
			{name: "clock", position: p.Items.Clock},
			{name: "readings", position: p.Items.Readings},
			{name: "chart", position: p.Items.Chart},
		} {
			if err := item.position.validate(item.name); err != nil {
				return fmt.Errorf("layout.items: %w", err)
			}
		}
		for _, item := range []struct {
			name  string
			style ElementVisualStyle
		}{
			{name: "clock", style: p.Styles.Clock},
			{name: "readings", style: p.Styles.Readings},
			{name: "chart", style: p.Styles.Chart},
		} {
			if err := item.style.validate(item.name); err != nil {
				return fmt.Errorf("layout.styles: %w", err)
			}
		}
	}
	return nil
}

func (p QuotePluginConfig) validate() error {
	if p.Enabled && !p.Installed {
		return fmt.Errorf("daily_quote plugin cannot be enabled before installation")
	}
	if p.URL != "" {
		u, err := url.ParseRequestURI(p.URL)
		if err != nil || (u.Scheme != "http" && u.Scheme != "https") || u.Hostname() == "" || u.User != nil {
			return fmt.Errorf("daily_quote.url must be an absolute HTTP(S) URL without embedded credentials")
		}
	}
	if p.Enabled && p.URL == "" {
		return fmt.Errorf("daily_quote.url is required when the plugin is enabled")
	}
	if p.Installed && p.JSONPath != "" && len(p.JSONPath) > 128 {
		return fmt.Errorf("daily_quote.json_path must be 128 characters or fewer")
	}
	if p.Installed {
		switch p.FontFamily {
		case "sans", "serif", "monospace", "google-sans", "schibsted", "rounded", "classic", "condensed":
		default:
			return fmt.Errorf("daily_quote.font_family is not supported")
		}
		if p.FontSize < 0.75 || p.FontSize > 4 {
			return fmt.Errorf("daily_quote.font_size must be between 0.75 and 4 rem")
		}
		if err := p.Position.validate("quote"); err != nil {
			return fmt.Errorf("daily_quote: %w", err)
		}
		if err := (ElementVisualStyle{Color: p.Color, Tone: p.Tone, Shadow: p.Shadow}).validate("quote"); err != nil {
			return fmt.Errorf("daily_quote: %w", err)
		}
	}
	if p.Installed && (p.Refresh.Duration < time.Minute || p.Refresh.Duration > 24*time.Hour) {
		return fmt.Errorf("daily_quote.refresh must be between 1m and 24h")
	}
	return nil
}

func (p HistoryPluginConfig) validate() error {
	if p.Enabled && !p.Installed {
		return fmt.Errorf("temperature_history plugin cannot be enabled before installation")
	}
	if p.Installed && (p.RetentionDays < 1 || p.RetentionDays > 30) {
		return fmt.Errorf("temperature_history.retention_days must be between 1 and 30")
	}
	return nil
}

func (s ElementVisualStyle) validate(name string) error {
	if len(s.Color) != 7 || s.Color[0] != '#' {
		return fmt.Errorf("%s color must be a six-digit hex color", name)
	}
	if _, err := strconv.ParseUint(s.Color[1:], 16, 24); err != nil {
		return fmt.Errorf("%s color must be a six-digit hex color", name)
	}
	switch s.Tone {
	case "none", "dark", "light", "warm", "cool":
	default:
		return fmt.Errorf("%s tone must be none, dark, light, warm or cool", name)
	}
	switch s.Shadow {
	case "none", "soft", "strong":
	default:
		return fmt.Errorf("%s shadow must be none, soft or strong", name)
	}
	return nil
}

func (p ElementPosition) validate(name string) error {
	if p.X < 0 || p.X > 100 || p.Y < 0 || p.Y > 100 {
		return fmt.Errorf("%s position coordinates must be between 0 and 100", name)
	}
	return nil
}
