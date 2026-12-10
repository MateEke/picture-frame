package display_test

import (
	"io/fs"
	"slices"
	"testing"
	"testing/fstest"

	"github.com/MateEke/picture-frame/internal/display"
)

var (
	hdmiReal    = display.Connector{Name: "HDMI-A-1", Connected: true, HasEDID: true}
	hdmiForced  = display.Connector{Name: "HDMI-A-1", Connected: true}
	hdmi2Real   = display.Connector{Name: "HDMI-A-2", Connected: true, HasEDID: true}
	hdmiUnplug  = display.Connector{Name: "HDMI-A-1"}
	dsi         = display.Connector{Name: "DSI-1", Connected: true}
	dpi         = display.Connector{Name: "DPI-1", Connected: true}
	dsiUnplug   = display.Connector{Name: "DSI-1"}
	writeback   = display.Connector{Name: "Writeback-1", Connected: true}
	compositeOn = display.Connector{Name: "Composite-1", Connected: true}
)

func TestConnectorAttached(t *testing.T) {
	cases := []struct {
		name string
		c    display.Connector
		want bool
	}{
		{"hdmi with edid", hdmiReal, true},
		{"hdmi forced, no edid", hdmiForced, false},
		{"hdmi unplugged", hdmiUnplug, false},
		{"dsi needs no edid", dsi, true},
		{"dsi disconnected", dsiUnplug, false},
		{"writeback is virtual", writeback, false},
		{"composite", compositeOn, true},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			if got := tc.c.Attached(); got != tc.want {
				t.Errorf("Attached() = %v, want %v", got, tc.want)
			}
		})
	}
}

func TestResolveOutput(t *testing.T) {
	cases := []struct {
		name       string
		configured string
		conns      []display.Connector
		want       string
	}{
		{"configured wins", "DSI-1", []display.Connector{hdmiReal}, "DSI-1"},
		{"configured kept when absent", "HDMI-A-2", nil, "HDMI-A-2"},
		{"hdmi preferred over panel", "", []display.Connector{dsi, hdmiReal}, "HDMI-A-1"},
		{"second hdmi", "", []display.Connector{hdmiUnplug, hdmi2Real}, "HDMI-A-2"},
		{"forced hdmi ignored", "", []display.Connector{hdmiForced, dsi}, "DSI-1"},
		{"first panel wins", "", []display.Connector{dsi, dpi}, "DSI-1"},
		{"writeback skipped", "", []display.Connector{writeback, dpi}, "DPI-1"},
		{"nothing attached", "", []display.Connector{hdmiUnplug, writeback}, display.DefaultOutput},
		{"no connectors", "", nil, display.DefaultOutput},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			if got := display.ResolveOutput(tc.configured, tc.conns); got != tc.want {
				t.Errorf("ResolveOutput = %q, want %q", got, tc.want)
			}
		})
	}
}

func TestAttachedOutputs(t *testing.T) {
	got := display.AttachedOutputs([]display.Connector{hdmi2Real, hdmiForced, dsi, writeback, dsi})
	if want := []string{"DSI-1", "HDMI-A-2"}; !slices.Equal(got, want) {
		t.Errorf("AttachedOutputs = %q, want %q", got, want)
	}
	if got := display.AttachedOutputs(nil); got == nil || len(got) != 0 {
		t.Errorf("AttachedOutputs(nil) = %#v, want empty non-nil", got)
	}
}

func TestIsAttached(t *testing.T) {
	conns := []display.Connector{hdmiForced, dsi}
	if !display.IsAttached("DSI-1", conns) {
		t.Error("DSI-1 should be attached")
	}
	if display.IsAttached("HDMI-A-1", conns) {
		t.Error("forced HDMI-A-1 should not be attached")
	}
	if display.IsAttached("DPI-1", conns) {
		t.Error("missing DPI-1 should not be attached")
	}
}

func TestReadConnectors(t *testing.T) {
	drm := fstest.MapFS{
		"card0":                       {Mode: fs.ModeDir},
		"card0-HDMI-A-1/status":       {Data: []byte("connected\n")},
		"card0-HDMI-A-1/edid":         {Data: []byte{0x00, 0xff}},
		"card0-HDMI-A-2/status":       {Data: []byte("disconnected\n")},
		"card0-HDMI-A-2/edid":         {},
		"card0-DSI-1/status":          {Data: []byte("connected\n")},
		"card0-Writeback-1/status":    {Data: []byte("unknown\n")},
		"card0-Composite-1/no-status": {Data: []byte("x")},
		"card2-/status":               {Data: []byte("connected\n")},
		"version":                     {Data: []byte("1")},
	}
	got := display.ReadConnectors(drm)
	want := []display.Connector{
		{Name: "DSI-1", Connected: true},
		{Name: "HDMI-A-1", Connected: true, HasEDID: true},
		{Name: "HDMI-A-2"},
		{Name: "Writeback-1"},
	}
	if !slices.Equal(got, want) {
		t.Errorf("ReadConnectors =\n%+v\nwant\n%+v", got, want)
	}
}

func TestReadConnectorsMissingTree(t *testing.T) {
	if got := display.ReadConnectors(fstest.MapFS{}); len(got) != 0 {
		t.Errorf("ReadConnectors(empty) = %+v, want none", got)
	}
}
