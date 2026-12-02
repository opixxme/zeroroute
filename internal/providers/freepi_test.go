package providers

import (
	"slices"
	"testing"
)

func TestFreepiProviderWiring(t *testing.T) {
	cfg, ok := KnownProviders["freepi"]
	if !ok || cfg.BaseURL != "https://api.freepi.ai/v1/chat/completions" || cfg.AuthHeader != "Authorization" || cfg.AuthScheme != "bearer" {
		t.Fatalf("FreePI transport=%+v, registered=%v", cfg, ok)
	}
	meta, ok := ProviderRegistry["freepi"]
	if !ok || meta.ID != "freepi" || meta.Name != "FreePI" || meta.Alias != "fp" || meta.AuthType != "apikey" {
		t.Fatalf("FreePI metadata=%+v, registered=%v", meta, ok)
	}
	if ResolveAlias("fp") != "freepi" || RegistryAliases["freepi"] != "fp" {
		t.Fatal("FreePI aliases do not round-trip")
	}
	models := ProviderModels["freepi"]
	if len(models) != 29 || !slices.Equal(models, ProviderModels["fp"]) || !slices.Contains(models, "particle") {
		t.Fatalf("FreePI catalog=%v", models)
	}
	seen := make(map[string]bool, len(models))
	for _, model := range models {
		if seen[model] {
			t.Errorf("duplicate FreePI model %q", model)
		}
		seen[model] = true
	}
}
