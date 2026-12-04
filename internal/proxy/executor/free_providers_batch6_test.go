// 9RouterX — port and modifications by https://github.com/yanstd888/ — https://t.me/aiclub_id
package executor

import (
	"testing"

	"zrouterx/proxy/internal/providers"
)

// TestFreeProvidersBatch6 pins the wire contract for the OmniRoute gateways.
// monsterapi is intentionally absent: api.monsterapi.ai does not resolve from
// this runner, so it is documented as UNVERIFIED rather than ported blind.
func TestFreeProvidersBatch6(t *testing.T) {
	RegisterAll()
	chat := []struct {
		id      string
		baseURL string
	}{
		{"x5lab", "https://api.x5lab.dev/v1/chat/completions"},
		{"maxai", "https://api.maxai.me/v1/chat/completions"},
		{"chat-oripe", "https://api.oriper.com/v1/chat/completions"},
		{"meta-llama", "https://api.llama.com/compat/v1/chat/completions"},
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
	// These need custom wire protocols beyond OpenAI chat. Catalog metadata
	// only, no chat executor, hidden until dedicated executors are ported.
	for _, id := range []string{"inner-ai", "twinmind", "promptql"} {
		t.Run(id, func(t *testing.T) {
			meta, ok := providers.ProviderRegistry[id]
			if !ok {
				t.Fatalf("%s missing from ProviderRegistry", id)
			}
			if !meta.Hidden {
				t.Errorf("%s must stay hidden until its wire executor exists", id)
			}
			if Get(id) != nil {
				t.Errorf("%s must not have a chat executor", id)
			}
		})
	}
	// deepai is an image lane (text2img), not chat.
	t.Run("deepai", func(t *testing.T) {
		meta, ok := providers.ProviderRegistry["deepai"]
		if !ok {
			t.Fatal("deepai missing from ProviderRegistry")
		}
		for _, k := range meta.ServiceKinds {
			if k == "llm" {
				t.Error("deepai must not advertise an llm lane")
			}
		}
		if Get("deepai") != nil {
			t.Error("deepai must not have a chat executor")
		}
	})
	t.Run("monsterapi unverified not ported", func(t *testing.T) {
		if _, ok := providers.KnownProviders["monsterapi"]; ok {
			t.Error("monsterapi must stay unported: host does not resolve")
		}
	})
}
