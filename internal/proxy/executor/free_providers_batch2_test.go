// 9RouterX — port and modifications by https://github.com/yanstd888/ — https://t.me/aiclub_id
package executor

import (
	"testing"

	"zrouterx/proxy/internal/providers"
)

// TestFreeProvidersBatch2 pins the wire contract for the sixteen mid-capacity
// gateways ported from FreeLLMAPI. Entries with a chat lane are wired to
// ForwardOpenAI; media/search-only entries are registered as catalog metadata
// without a chat executor so Check All cannot report phantom chat models.
func TestFreeProvidersBatch2(t *testing.T) {
	RegisterAll()
	chat := []struct {
		id      string
		baseURL string
	}{
		{"blockrun", "https://api.blockrun.ai/v1/chat/completions"},
		{"inferbase", "https://api.inferbase.ai/v1/chat/completions"},
		{"kenari", "https://kenari.id/v1/chat/completions"},
		{"kiosapi", "https://api.kiosapi.id/v1/chat/completions"},
		{"llmtr", "https://llmtr.com/v1/chat/completions"},
		{"lucidity", "https://composite.lucidity.sh/v1/chat/completions"},
		{"meldport", "https://api.meldport.com/v1/chat/completions"},
		{"novai", "https://aiapi-pro.com/v1/chat/completions"},
		{"silvr", "https://api.silvrai.net/v1/chat/completions"},
		{"waterfall", "https://api.getwaterfall.org/v1/chat/completions"},
		{"iteracompute", "https://api.iteracompute.com/v1/chat/completions"},
		{"dreamprompting", "https://dreamprompting.com/api/v1/chat/completions"},
		{"simplellm", "https://api.simplellm.eu/v1/chat/completions"},
		{"zro", "https://zro.moonmath.ai/v1/chat/completions"},
		{"clod", "https://api.clod.io/v1/chat/completions"},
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
	// aclide speaks the OpenAI Responses wire, not Chat Completions. It is a
	// catalog row with a Responses base URL and no chat executor until the
	// native Responses lane is ported.
	t.Run("aclide", func(t *testing.T) {
		cfg, ok := providers.KnownProviders["aclide"]
		if !ok {
			t.Fatal("aclide missing from KnownProviders")
		}
		if cfg.BaseURL != "https://aclide.com/v1/responses" {
			t.Errorf("aclide BaseURL = %q", cfg.BaseURL)
		}
		meta, ok := providers.ProviderRegistry["aclide"]
		if !ok {
			t.Fatal("aclide missing from ProviderRegistry")
		}
		if !meta.Hidden {
			t.Error("aclide must stay hidden until a Responses executor exists")
		}
	})
}
