package plugins

import "github.com/MateEke/picture-frame/internal/config"

const (
	IDLayout  = "layout"
	IDQuote   = "daily-quote"
	IDHistory = "temperature-history"
)

type Descriptor struct {
	ID          string `json:"id"`
	Name        string `json:"name"`
	Category    string `json:"category"`
	Description string `json:"description"`
	Installed   bool   `json:"installed"`
	Enabled     bool   `json:"enabled"`
}

type Definition struct {
	Descriptor Descriptor
	Lifecycle  func(*config.PluginsConfig) (installed, enabled *bool)
}

var definitions = []Definition{
	{
		Descriptor: Descriptor{ID: IDLayout, Name: "Display layout", Category: "Design", Description: "Choose where the clock and readings appear on the frame."},
		Lifecycle: func(cfg *config.PluginsConfig) (*bool, *bool) {
			return &cfg.Layout.Installed, &cfg.Layout.Enabled
		},
	},
	{
		Descriptor: Descriptor{ID: IDQuote, Name: "Daily quote", Category: "Content", Description: "Show a quote fetched from a configurable HTTP(S) JSON or text endpoint."},
		Lifecycle: func(cfg *config.PluginsConfig) (*bool, *bool) {
			return &cfg.Quote.Installed, &cfg.Quote.Enabled
		},
	},
	{
		Descriptor: Descriptor{ID: IDHistory, Name: "Temperature history", Category: "Charts", Description: "Compare sensor and internet temperature and humidity in separate or combined admin charts, with an optional temperature chart on the frame."},
		Lifecycle: func(cfg *config.PluginsConfig) (*bool, *bool) {
			return &cfg.History.Installed, &cfg.History.Enabled
		},
	},
}

func Definitions() []Definition {
	return append([]Definition(nil), definitions...)
}

func Find(id string) (Definition, bool) {
	for _, definition := range definitions {
		if definition.Descriptor.ID == id {
			return definition, true
		}
	}
	return Definition{}, false
}

func Catalog(cfg config.PluginsConfig) []Descriptor {
	out := make([]Descriptor, 0, len(definitions))
	for _, definition := range definitions {
		descriptor := definition.Descriptor
		if definition.Lifecycle != nil {
			installed, enabled := definition.Lifecycle(&cfg)
			descriptor.Installed = installed != nil && *installed
			descriptor.Enabled = enabled != nil && *enabled
		}
		out = append(out, descriptor)
	}
	return out
}
