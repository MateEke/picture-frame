package display

import (
	"io/fs"
	"slices"
	"strings"
)

// DefaultOutput is driven when nothing is attached, e.g. an HDMI panel switched off at boot.
const DefaultOutput = "HDMI-A-1"

// Connector is a DRM connector as sysfs reports it.
type Connector struct {
	Name      string
	Connected bool
	HasEDID   bool
}

func (c Connector) isHDMI() bool { return strings.HasPrefix(c.Name, "HDMI-A-") }

// Attached reports whether a display is really behind the connector. HDMI forced
// on via the kernel cmdline reports connected with nothing plugged in, but has no EDID.
func (c Connector) Attached() bool {
	if !c.Connected || strings.HasPrefix(c.Name, "Writeback-") {
		return false
	}
	return !c.isHDMI() || c.HasEDID
}

// ResolveOutput returns the configured output, else the first attached HDMI
// display, else the first other attached one (DSI, DPI), else DefaultOutput.
// Keep in sync with detect_display_connector in deploy/install.sh.
func ResolveOutput(configured string, conns []Connector) string {
	if configured != "" {
		return configured
	}
	var other string
	for _, c := range conns {
		if !c.Attached() {
			continue
		}
		if c.isHDMI() {
			return c.Name
		}
		if other == "" {
			other = c.Name
		}
	}
	if other != "" {
		return other
	}
	return DefaultOutput
}

// AttachedOutputs returns the sorted, unique names of attached connectors.
func AttachedOutputs(conns []Connector) []string {
	names := []string{}
	for _, c := range conns {
		if c.Attached() {
			names = append(names, c.Name)
		}
	}
	slices.Sort(names)
	return slices.Compact(names)
}

// IsAttached reports whether name is an attached connector.
func IsAttached(name string, conns []Connector) bool {
	return slices.ContainsFunc(conns, func(c Connector) bool { return c.Name == name && c.Attached() })
}

// ReadConnectors lists the connectors in a /sys/class/drm tree, sorted by entry
// name. A missing or unreadable tree yields none rather than an error.
func ReadConnectors(drm fs.FS) []Connector {
	entries, _ := fs.Glob(drm, "card*-*")
	conns := make([]Connector, 0, len(entries))
	for _, e := range entries {
		_, name, _ := strings.Cut(e, "-")
		status, err := fs.ReadFile(drm, e+"/status")
		if name == "" || err != nil {
			continue
		}
		// sysfs stats edid as 0 bytes whatever it holds, so it must be read.
		edid, _ := fs.ReadFile(drm, e+"/edid")
		conns = append(conns, Connector{
			Name:      name,
			Connected: strings.TrimSpace(string(status)) == "connected",
			HasEDID:   len(edid) > 0,
		})
	}
	return conns
}
