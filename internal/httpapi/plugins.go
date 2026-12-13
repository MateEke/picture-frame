package httpapi

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"strconv"
	"strings"
	"time"

	"github.com/danielgtaylor/huma/v2"
	xhtml "golang.org/x/net/html"

	"github.com/MateEke/picture-frame/internal/config"
	"github.com/MateEke/picture-frame/internal/plugins"
	"github.com/MateEke/picture-frame/internal/state"
)

type PluginDTO struct {
	plugins.Descriptor
	Position      string                     `json:"position,omitempty"`
	Items         *config.LayoutItemsConfig  `json:"items,omitempty"`
	Styles        *config.LayoutVisualStyles `json:"styles,omitempty"`
	URL           string                     `json:"url,omitempty"`
	JSONPath      string                     `json:"json_path,omitempty"`
	Refresh       string                     `json:"refresh,omitempty"`
	FontFamily    string                     `json:"font_family,omitempty"`
	Color         string                     `json:"color,omitempty"`
	FontSize      float64                    `json:"font_size,omitempty"`
	QuotePosition *config.ElementPosition    `json:"quote_position,omitempty"`
	RetentionDays int                        `json:"retention_days,omitempty"`
	ShowOnFrame   *bool                      `json:"show_on_frame,omitempty"`
	Tone          string                     `json:"tone,omitempty"`
	Shadow        string                     `json:"shadow,omitempty"`
}

type getPluginsOutput struct {
	Body []PluginDTO
}

type pluginActionInput struct {
	PluginID string `path:"pluginID"`
	Action   string `path:"action"`
}

type pluginSettingsInput struct {
	PluginID string `path:"pluginID"`
	Body     PluginSettingsDTO
}

type PluginSettingsDTO struct {
	Position      string                     `json:"position,omitempty" enum:"bottom,top,left,custom,cinematic,gallery,minimal"`
	Items         *config.LayoutItemsConfig  `json:"items,omitempty"`
	Styles        *config.LayoutVisualStyles `json:"styles,omitempty"`
	URL           string                     `json:"url,omitempty"`
	JSONPath      string                     `json:"json_path,omitempty"`
	Refresh       string                     `json:"refresh,omitempty"`
	FontFamily    string                     `json:"font_family,omitempty" enum:"sans,serif,monospace,google-sans,schibsted,rounded,classic,condensed"`
	Color         string                     `json:"color,omitempty" pattern:"^#[0-9a-fA-F]{6}$"`
	FontSize      *float64                   `json:"font_size,omitempty" minimum:"0.75" maximum:"4"`
	QuotePosition *config.ElementPosition    `json:"quote_position,omitempty"`
	RetentionDays int                        `json:"retention_days,omitempty" minimum:"1" maximum:"30"`
	ShowOnFrame   *bool                      `json:"show_on_frame,omitempty"`
	Tone          string                     `json:"tone,omitempty" enum:"none,dark,light,warm,cool"`
	Shadow        string                     `json:"shadow,omitempty" enum:"none,soft,strong"`
}

type PluginDesignDTO struct {
	Position      string                    `json:"position" enum:"bottom,top,left,custom,cinematic,gallery,minimal"`
	Items         config.LayoutItemsConfig  `json:"items"`
	Styles        config.LayoutVisualStyles `json:"styles"`
	QuotePosition config.ElementPosition    `json:"quote_position"`
	QuoteStyle    config.ElementVisualStyle `json:"quote_style"`
}

type pluginDesignInput struct {
	Body PluginDesignDTO
}

type pluginMutationOutput struct {
	Body []PluginDTO
}

type historyInput struct {
	Hours int    `query:"hours" minimum:"1" maximum:"720"`
	Limit int    `query:"limit" required:"false" minimum:"0" maximum:"120"`
	Kind  string `query:"kind" required:"false" enum:"temperature,humidity"`
}

type historyOutput struct {
	Body []plugins.Sample
}

type quoteOutput struct {
	Body struct {
		Text string `json:"text"`
	}
}

type pluginAPI struct {
	settings func(config.Config) PluginDTO
	update   func(*config.Config, PluginSettingsDTO) error
}

var pluginAPIs = map[string]pluginAPI{
	plugins.IDLayout: {
		settings: func(cfg config.Config) PluginDTO {
			return PluginDTO{
				Position: cfg.Plugins.Layout.Position,
				Items:    layoutItemsPointer(cfg.Plugins.Layout.Items),
				Styles:   layoutStylesPointer(cfg.Plugins.Layout.Styles),
			}
		},
		update: updateLayoutSettings,
	},
	plugins.IDQuote: {
		settings: func(cfg config.Config) PluginDTO {
			return PluginDTO{
				URL:           cfg.Plugins.Quote.URL,
				JSONPath:      cfg.Plugins.Quote.JSONPath,
				Refresh:       durString(cfg.Plugins.Quote.Refresh.Duration),
				FontFamily:    cfg.Plugins.Quote.FontFamily,
				Color:         cfg.Plugins.Quote.Color,
				FontSize:      cfg.Plugins.Quote.FontSize,
				QuotePosition: positionPointer(cfg.Plugins.Quote.Position),
				Tone:          cfg.Plugins.Quote.Tone,
				Shadow:        cfg.Plugins.Quote.Shadow,
			}
		},
		update: updateQuoteSettings,
	},
	plugins.IDHistory: {
		settings: func(cfg config.Config) PluginDTO {
			return PluginDTO{
				RetentionDays: cfg.Plugins.History.RetentionDays,
				ShowOnFrame:   boolPointer(cfg.Plugins.History.ShowOnFrame),
			}
		},
		update: updateHistorySettings,
	},
}

func (s *server) registerPluginRoutes(api huma.API) {
	huma.Register(api, huma.Operation{
		OperationID: "get-plugins",
		Method:      http.MethodGet,
		Path:        "/api/plugins",
		Summary:     "List bundled plugins and their settings",
	}, func(_ context.Context, _ *struct{}) (*getPluginsOutput, error) {
		if s.store == nil {
			return nil, huma.Error503ServiceUnavailable("plugin management is not configured")
		}
		return &getPluginsOutput{Body: pluginDTOs(s.store.Snapshot())}, nil
	})

	huma.Register(api, huma.Operation{
		OperationID:   "manage-plugin",
		Method:        http.MethodPost,
		Path:          "/api/plugins/{pluginID}/{action}",
		Summary:       "Activate or deactivate a bundled plugin",
		DefaultStatus: http.StatusOK,
	}, func(_ context.Context, input *pluginActionInput) (*pluginMutationOutput, error) {
		return s.handlePluginAction(input)
	})

	huma.Register(api, huma.Operation{
		OperationID:  "update-plugin-design",
		Method:       http.MethodPut,
		Path:         "/api/plugins/design",
		Summary:      "Update kiosk element positions and visual styles",
		MaxBodyBytes: 16 * 1024,
	}, func(_ context.Context, input *pluginDesignInput) (*pluginMutationOutput, error) {
		return s.handlePluginDesign(input)
	})

	huma.Register(api, huma.Operation{
		OperationID:  "update-plugin-settings",
		Method:       http.MethodPut,
		Path:         "/api/plugins/{pluginID}",
		Summary:      "Update a bundled plugin's settings",
		MaxBodyBytes: 16 * 1024,
	}, func(_ context.Context, input *pluginSettingsInput) (*pluginMutationOutput, error) {
		return s.handlePluginSettings(input)
	})

	huma.Register(api, huma.Operation{
		OperationID: "get-temperature-history",
		Method:      http.MethodGet,
		Path:        "/api/plugins/temperature-history/history",
		Summary:     "Get historical temperature and humidity samples",
	}, func(_ context.Context, input *historyInput) (*historyOutput, error) {
		if s.history == nil {
			return nil, huma.Error503ServiceUnavailable("temperature history is not available")
		}
		if s.store == nil {
			return nil, huma.Error503ServiceUnavailable("plugin management is not configured")
		}
		cfg := s.store.Snapshot().Plugins.History
		if !cfg.Installed || !cfg.Enabled {
			return nil, huma.Error409Conflict("temperature history plugin is not enabled")
		}
		if input.Hours < 1 || input.Hours > 720 {
			return nil, huma.Error422UnprocessableEntity("hours must be between 1 and 720")
		}
		if input.Limit < 0 || input.Limit > 120 {
			return nil, huma.Error422UnprocessableEntity("limit must be between 0 and 120")
		}
		return &historyOutput{Body: s.history.QueryKindDownsampled(
			time.Now().Add(-time.Duration(input.Hours)*time.Hour),
			input.Limit,
			input.Kind,
		)}, nil
	})

	huma.Register(api, huma.Operation{
		OperationID: "get-daily-quote",
		Method:      http.MethodGet,
		Path:        "/api/plugins/daily-quote/quote",
		Summary:     "Fetch the currently configured daily quote",
	}, func(ctx context.Context, _ *struct{}) (*quoteOutput, error) {
		return s.handleDailyQuote(ctx)
	})
	s.kioskExempt("/api/plugins/daily-quote/quote")
	s.kioskExempt("/api/plugins/temperature-history/history")
}

func pluginDTOs(cfg config.Config) []PluginDTO {
	descriptors := plugins.Catalog(cfg.Plugins)
	out := make([]PluginDTO, 0, len(descriptors))
	for _, descriptor := range descriptors {
		dto := PluginDTO{Descriptor: descriptor}
		if api, ok := pluginAPIs[descriptor.ID]; ok && api.settings != nil {
			dto = api.settings(cfg)
			dto.Descriptor = descriptor
		}
		out = append(out, dto)
	}
	return out
}

func (s *server) handlePluginAction(input *pluginActionInput) (*pluginMutationOutput, error) {
	if s.store == nil {
		return nil, huma.Error503ServiceUnavailable("plugin management is not configured")
	}
	var invalid error
	if err := s.store.Update(func(c *config.Config) error {
		if err := updatePluginLifecycle(&c.Plugins, input.PluginID, input.Action); err != nil {
			invalid = err
			return err
		}
		c.Normalize()
		if err := c.Validate(); err != nil {
			invalid = err
			return err
		}
		return nil
	}); err != nil {
		if invalid != nil {
			return nil, huma.Error422UnprocessableEntity(invalid.Error())
		}
		return nil, huma.Error500InternalServerError("failed to save plugin state: " + err.Error())
	}
	runtimeErr := s.applyPluginRuntimeState()
	s.publishKioskConfig()
	if runtimeErr != nil {
		return nil, huma.Error500InternalServerError("plugin state saved but history storage could not be updated: " + runtimeErr.Error())
	}
	return &pluginMutationOutput{Body: pluginDTOs(s.store.Snapshot())}, nil
}

func (s *server) handlePluginSettings(input *pluginSettingsInput) (*pluginMutationOutput, error) {
	if s.store == nil {
		return nil, huma.Error503ServiceUnavailable("plugin management is not configured")
	}
	var invalid error
	if err := s.store.Update(func(c *config.Config) error {
		api, ok := pluginAPIs[input.PluginID]
		if !ok || api.update == nil {
			invalid = fmt.Errorf("unknown plugin %q", input.PluginID)
			return invalid
		}
		if err := api.update(c, input.Body); err != nil {
			invalid = err
			return err
		}
		c.Normalize()
		if err := c.Validate(); err != nil {
			invalid = err
			return err
		}
		return nil
	}); err != nil {
		if invalid != nil {
			return nil, huma.Error422UnprocessableEntity(invalid.Error())
		}
		return nil, huma.Error500InternalServerError("failed to save plugin settings: " + err.Error())
	}
	runtimeErr := s.applyPluginRuntimeState()
	s.publishKioskConfig()
	if runtimeErr != nil {
		return nil, huma.Error500InternalServerError("plugin settings saved but history storage could not be updated: " + runtimeErr.Error())
	}
	return &pluginMutationOutput{Body: pluginDTOs(s.store.Snapshot())}, nil
}

func (s *server) handlePluginDesign(input *pluginDesignInput) (*pluginMutationOutput, error) {
	if s.store == nil {
		return nil, huma.Error503ServiceUnavailable("plugin management is not configured")
	}
	var invalid error
	if err := s.store.Update(func(c *config.Config) error {
		c.Plugins.Layout.Position = input.Body.Position
		c.Plugins.Layout.Items = input.Body.Items
		c.Plugins.Layout.Styles = input.Body.Styles
		c.Plugins.Quote.Position = input.Body.QuotePosition
		c.Plugins.Quote.Color = input.Body.QuoteStyle.Color
		c.Plugins.Quote.Tone = input.Body.QuoteStyle.Tone
		c.Plugins.Quote.Shadow = input.Body.QuoteStyle.Shadow
		c.Normalize()
		if err := c.Validate(); err != nil {
			invalid = err
			return err
		}
		return nil
	}); err != nil {
		if invalid != nil {
			return nil, huma.Error422UnprocessableEntity("invalid plugin design: " + invalid.Error())
		}
		return nil, huma.Error500InternalServerError("failed to save plugin design: " + err.Error())
	}
	if err := s.applyPluginRuntimeState(); err != nil {
		return nil, huma.Error500InternalServerError("design saved but history storage could not be updated: " + err.Error())
	}
	s.publishKioskConfig()
	return &pluginMutationOutput{Body: pluginDTOs(s.store.Snapshot())}, nil
}

func updatePluginLifecycle(cfg *config.PluginsConfig, id, action string) error {
	definition, ok := plugins.Find(id)
	if !ok || definition.Lifecycle == nil {
		return fmt.Errorf("unknown plugin %q", id)
	}
	installed, enabled := definition.Lifecycle(cfg)
	if installed == nil || enabled == nil {
		return fmt.Errorf("plugin %q has an incomplete lifecycle definition", id)
	}
	switch action {
	case "activate":
		*installed, *enabled = true, true
	case "deactivate":
		*enabled = false
	case "install":
		*installed, *enabled = true, false
	case "uninstall":
		*installed, *enabled = false, false
	case "enable":
		if !*installed {
			return fmt.Errorf("plugin must be installed before it can be enabled")
		}
		*enabled = true
	case "disable":
		*enabled = false
	default:
		return fmt.Errorf("unknown plugin action %q", action)
	}
	return nil
}

func updateLayoutSettings(c *config.Config, input PluginSettingsDTO) error {
	if input.Position != "" {
		c.Plugins.Layout.Position = input.Position
	}
	if input.Items != nil {
		c.Plugins.Layout.Items = *input.Items
	}
	if input.Styles != nil {
		c.Plugins.Layout.Styles = *input.Styles
	}
	return nil
}

func updateQuoteSettings(c *config.Config, input PluginSettingsDTO) error {
	if input.URL != "" {
		c.Plugins.Quote.URL = input.URL
	}
	if input.JSONPath != "" || input.URL != "" {
		c.Plugins.Quote.JSONPath = input.JSONPath
	}
	if input.Refresh != "" {
		refresh, err := parseDuration(input.Refresh, "plugins.daily_quote.refresh")
		if err != nil {
			return err
		}
		c.Plugins.Quote.Refresh = refresh
	}
	if input.FontFamily != "" {
		c.Plugins.Quote.FontFamily = input.FontFamily
	}
	if input.Color != "" {
		c.Plugins.Quote.Color = input.Color
	}
	if input.FontSize != nil {
		c.Plugins.Quote.FontSize = *input.FontSize
	}
	if input.QuotePosition != nil {
		c.Plugins.Quote.Position = *input.QuotePosition
	}
	if input.Tone != "" {
		c.Plugins.Quote.Tone = input.Tone
	}
	if input.Shadow != "" {
		c.Plugins.Quote.Shadow = input.Shadow
	}
	return nil
}

func updateHistorySettings(c *config.Config, input PluginSettingsDTO) error {
	if input.RetentionDays != 0 {
		c.Plugins.History.RetentionDays = input.RetentionDays
	}
	if input.ShowOnFrame != nil {
		c.Plugins.History.ShowOnFrame = *input.ShowOnFrame
	}
	return nil
}

func (s *server) applyPluginRuntimeState() error {
	if s.history == nil || s.store == nil {
		return nil
	}
	cfg := s.store.Snapshot().Plugins.History
	s.history.SetEnabled(cfg.Installed && cfg.Enabled)
	if err := s.history.SetRetention(cfg.RetentionDays); err != nil {
		s.log.Error("temperature history: failed to apply retention", "err", err)
		return err
	}
	return nil
}

func (s *server) publishKioskConfig() {
	cfg := s.store.Snapshot()
	s.mu.Lock()
	if s.liveConfig != nil {
		s.liveConfig.ApplyLive(cfg)
	}
	s.running.Plugins = cfg.Plugins
	s.mu.Unlock()
	s.bus.Publish(state.Event{Kind: state.KindKiosk, Payload: KioskEventPayload(cfg, s.weatherActive)})
}

func (s *server) handleDailyQuote(ctx context.Context) (*quoteOutput, error) {
	if s.store == nil {
		return nil, huma.Error503ServiceUnavailable("plugin management is not configured")
	}
	cfg := s.store.Snapshot().Plugins.Quote
	if !cfg.Installed || !cfg.Enabled {
		return nil, huma.Error409Conflict("daily quote plugin is not enabled")
	}
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, cfg.URL, nil)
	if err != nil {
		return nil, huma.Error422UnprocessableEntity("invalid quote URL")
	}
	client := &http.Client{Timeout: 8 * time.Second}
	response, err := client.Do(req)
	if err != nil {
		return nil, huma.Error502BadGateway("quote server request failed: " + err.Error())
	}
	defer response.Body.Close()
	if response.StatusCode < http.StatusOK || response.StatusCode >= http.StatusMultipleChoices {
		return nil, huma.Error502BadGateway(fmt.Sprintf("quote server returned HTTP %d", response.StatusCode))
	}
	body, err := io.ReadAll(io.LimitReader(response.Body, 32*1024+1))
	if err != nil {
		return nil, huma.Error502BadGateway("failed to read quote response: " + err.Error())
	}
	if len(body) > 32*1024 {
		return nil, huma.Error502BadGateway("quote response exceeds 32 KiB")
	}
	text, err := extractQuote(body, cfg.JSONPath)
	if err != nil {
		return nil, huma.Error502BadGateway(err.Error())
	}
	output := &quoteOutput{}
	output.Body.Text = text
	return output, nil
}

func extractQuote(body []byte, path string) (string, error) {
	var value any
	if err := json.Unmarshal(body, &value); err != nil {
		if path != "" {
			return "", fmt.Errorf("quote response is not valid JSON for configured path %q", path)
		}
		return validateQuoteText(string(body))
	}
	return extractJSONQuote(value, path)
}

func extractJSONQuote(value any, path string) (string, error) {
	if text, ok := value.(string); ok {
		return validateQuoteText(text)
	}
	if path == "" {
		path = "quote"
	}
	for _, part := range strings.Split(path, ".") {
		switch current := value.(type) {
		case map[string]any:
			next, ok := current[part]
			if !ok {
				return "", fmt.Errorf("quote JSON path %q was not found", path)
			}
			value = next
		case []any:
			index, err := strconv.Atoi(part)
			if err != nil || index < 0 || index >= len(current) {
				return "", fmt.Errorf("quote JSON path %q has an invalid array index %q", path, part)
			}
			value = current[index]
		default:
			return "", fmt.Errorf("quote JSON path %q does not resolve through an object or array", path)
		}
	}
	text, ok := value.(string)
	if !ok {
		return "", fmt.Errorf("quote JSON path %q must resolve to text", path)
	}
	return validateQuoteText(text)
}

func validateQuoteText(text string) (string, error) {
	text = plainText(text)
	text = strings.TrimSpace(text)
	if text == "" || len(text) > 1000 {
		return "", fmt.Errorf("quote must contain between 1 and 1000 characters")
	}
	return text, nil
}

func plainText(markup string) string {
	tokenizer := xhtml.NewTokenizer(strings.NewReader(markup))
	var text strings.Builder
	for {
		switch tokenizer.Next() {
		case xhtml.TextToken:
			text.Write(tokenizer.Text())
		case xhtml.StartTagToken, xhtml.EndTagToken:
			tag, _ := tokenizer.TagName()
			switch string(tag) {
			case "br", "p", "div", "li", "tr", "h1", "h2", "h3":
				text.WriteByte(' ')
			}
		case xhtml.ErrorToken:
			if errors.Is(tokenizer.Err(), io.EOF) {
				return strings.Join(strings.Fields(text.String()), " ")
			}
			return strings.Join(strings.Fields(markup), " ")
		}
	}
}
