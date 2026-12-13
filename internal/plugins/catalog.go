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

func Catalog(cfg config.PluginsConfig) []Descriptor {
	return []Descriptor{
		{ID: IDLayout, Name: "Display layout", Category: "Design", Description: "Choose where the clock and readings appear on the frame.", Installed: cfg.Layout.Installed, Enabled: cfg.Layout.Enabled},
		{ID: IDQuote, Name: "Daily quote", Category: "Content", Description: "Show a quote fetched from a configurable HTTP(S) JSON or text endpoint.", Installed: cfg.Quote.Installed, Enabled: cfg.Quote.Enabled},
		{ID: IDHistory, Name: "Temperature history", Category: "Charts", Description: "Compare local sensor and internet temperatures over time, in the admin chart or optionally on the frame.", Installed: cfg.History.Installed, Enabled: cfg.History.Enabled},
	}
}
