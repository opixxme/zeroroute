// 9RouterX — port and modifications by https://github.com/yanstd888/ — https://t.me/aiclub_id
package executor

import (
	"testing"

	"zrouterx/proxy/internal/providers"
)

// TestFreeProvidersBatch4And5 pins the wire contract for the five dynamic
// voice lanes and the three upstream-9Router gaps. Voice lanes are catalog
// metadata only: their endpoints are user-supplied per connection, so no
// hardcoded wire config or chat executor is registered. The three upstream
// gaps are OpenAI-compatible chat lanes wired to ForwardOpenAI.
func TestFreeProvidersBatch4And5(t *testing.T) {
	RegisterAll()
	// Batch 5: OpenAI-compatible chat from upstream 9Router / OmniRoute.
	chat := []struct {
		id      string
		baseURL string
	}{
		{"deeprelay", "https://api.deeprelay.ai/v1/chat/completions"},
		{"opendesign-go", "https://amr-link.open-design.ai/v1/chat/completions"},
		{"qwencloud", "https://token-plan.maas.qwencloudapi.com/compatible-mode/v1/chat/completions"},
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
	// qwencloud is distinct from the existing qwen-cloud-token-plan lane.
	t.Run("qwencloud distinct from qwen-cloud-token-plan", func(t *testing.T) {
		a := providers.KnownProviders["qwencloud"].BaseURL
		b := providers.KnownProviders["qwen-cloud-token-plan"].BaseURL
		if a == b {
			t.Errorf("qwencloud and qwen-cloud-token-plan share BaseURL %q", a)
		}
	})
	// Batch 4: media-only voice lanes. No chat executor, no llm ServiceKind.
	for _, id := range []string{"rime", "speechflow", "typecast", "freetts", "roboflow"} {
		t.Run(id, func(t *testing.T) {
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
}
