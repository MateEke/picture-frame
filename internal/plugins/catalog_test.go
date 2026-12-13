package plugins

import (
	"testing"

	"github.com/MateEke/picture-frame/internal/config"
)

func TestDefinitionsHaveUniqueIDsAndLifecycle(t *testing.T) {
	seen := make(map[string]bool)
	for _, definition := range Definitions() {
		id := definition.Descriptor.ID
		if id == "" || seen[id] {
			t.Fatalf("plugin ID must be unique and non-empty, got %q", id)
		}
		seen[id] = true
		if definition.Descriptor.Name == "" || definition.Descriptor.Category == "" || definition.Lifecycle == nil {
			t.Fatalf("plugin %q is missing registry metadata or lifecycle", id)
		}
	}
	if len(seen) == 0 {
		t.Fatal("plugin registry must not be empty")
	}
}

func TestCatalogReadsLifecycleFromDefinitions(t *testing.T) {
	cfg := config.PluginsConfig{}
	cfg.Layout.Installed, cfg.Layout.Enabled = true, true
	cfg.History.Installed = true

	catalog := Catalog(cfg)
	if len(catalog) != len(Definitions()) {
		t.Fatalf("catalog has %d plugins, want %d", len(catalog), len(Definitions()))
	}
	for _, descriptor := range catalog {
		switch descriptor.ID {
		case IDLayout:
			if !descriptor.Installed || !descriptor.Enabled {
				t.Fatalf("layout lifecycle not reflected: %+v", descriptor)
			}
		case IDHistory:
			if !descriptor.Installed || descriptor.Enabled {
				t.Fatalf("history lifecycle not reflected: %+v", descriptor)
			}
		}
	}
}
