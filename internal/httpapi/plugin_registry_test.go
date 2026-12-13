package httpapi

import (
	"testing"

	"github.com/MateEke/picture-frame/internal/plugins"
)

func TestEveryPluginDefinitionHasAPIHandlers(t *testing.T) {
	definitions := plugins.Definitions()
	if len(pluginAPIs) != len(definitions) {
		t.Fatalf("API registry has %d entries for %d plugin definitions", len(pluginAPIs), len(definitions))
	}
	for _, definition := range definitions {
		api, ok := pluginAPIs[definition.Descriptor.ID]
		if !ok || api.settings == nil || api.update == nil {
			t.Errorf("plugin %q must register settings and update handlers", definition.Descriptor.ID)
		}
	}
}
