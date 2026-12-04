// 9RouterX — port and modifications by https://github.com/yanstd888/ — https://t.me/aiclub_id
package executor

import (
	"testing"

	"zrouterx/proxy/internal/providers"
)

// TestFreeProvidersBatch3 pins the wire contract for the fifteen providers in
// batch 3. Chat lanes get ForwardOpenAI; search and media-only lanes are
// registered without a chat executor so Check All cannot report phantom models.
func TestFreeProvidersBatch3(t *testing.T) {
	RegisterAll()
	chat := []struct {
		id      string
		baseURL string
	}{
		{"gizmo", "https://api.gizmoplatforms.com/api/v1/chat/completions"},
		{"nabh", "https://api.nabh.cloud/v1/chat/completions"},
		{"nutrient", "https://api.nutrient.io/ai/v1/chat/completions"},
		{"experiential", "https://api.experientiallabs.ai/v1/chat/completions"},
		{"septor", "https://api.septorlabs.com/v1/chat/completions"},
		{"apinex", "https://api.apinex.bond/v1/chat/completions"},
		{"blaze", "https://api.blazeapi.org/paid/v1/chat/completions"},
		{"plugsky", "https://plugsky.com/v1/chat/completions"},
	}
	for _, tc := range chat {
		t.Run(tc.id, func(t *testing.T) {
			cfg, ok := providers.KnownProviders[tc.id]
			if !ok {
				t.Fatalf("%s missing from KnownProviders", tc.id)
			}
			if cfg.BaseURL != tc.baseURL {
				t.Errorf("%s BaseURL = %q, want %q", tc.id, cfg.BaseURL, tc.baseURL)
			}
			if _, ok := providers.ProviderRegistry[tc.id]; !ok {
				t.Errorf("%s missing from ProviderRegistry", tc.id)
			}
			if got := providers.ResolveAlias(tc.id); got != tc.id {
				t.Errorf("%s resolves to %q", tc.id, got)
			}
			if Get(tc.id) == nil {
				t.Errorf("%s has no chat executor registered", tc.id)
			}
		})
	}
	// Search lanes follow brave-search: SearchURL set, no chat executor.
	for _, tc := range []struct{ id, searchURL string }{
		{"serpsearch", "https://api.serpsearch.com/api/v1/search"},
		{"outcrawl", "https://api.outcrawl.ai/v1/search"},
	} {
		t.Run(tc.id, func(t *testing.T) {
			cfg, ok := providers.KnownProviders[tc.id]
			if !ok {
				t.Fatalf("%s missing from KnownProviders", tc.id)
			}
			if cfg.SearchURL != tc.searchURL {
				t.Errorf("%s SearchURL = %q, want %q", tc.id, cfg.SearchURL, tc.searchURL)
			}
			if Get(tc.id) != nil {
				t.Errorf("%s must not have a chat executor", tc.id)
			}
		})
	}
	// Media-only lanes are catalog metadata with no chat executor.
	for _, id := range []string{"varosity", "apify", "speechify"} {
		t.Run(id, func(t *testing.T) {
			if _, ok := providers.KnownProviders[id]; !ok {
				t.Fatalf("%s missing from KnownProviders", id)
			}
			meta, ok := providers.ProviderRegistry[id]
			if !ok {
				t.Fatalf("%s missing from ProviderRegistry", id)
			}
			for _, k := range meta.ServiceKinds {
				if k == "llm" {
					t.Errorf("%s must not advertise an llm lane", id)
				}
			}
			if Get(id) != nil {
				t.Errorf("%s must not have a chat executor", id)
			}
		})
	}
	// sail speaks the Responses wire via polling; jamai needs a custom
	// credential split. Both stay hidden until a dedicated executor exists.
	for _, id := range []string{"sail", "jamai"} {
		t.Run(id, func(t *testing.T) {
			if _, ok := providers.KnownProviders[id]; !ok {
				t.Fatalf("%s missing from KnownProviders", id)
			}
			meta, ok := providers.ProviderRegistry[id]
			if !ok {
				t.Fatalf("%s missing from ProviderRegistry", id)
			}
			if !meta.Hidden {
				t.Errorf("%s must stay hidden until a dedicated executor exists", id)
			}
		})
	}
}
