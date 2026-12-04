// 9RouterX — port and modifications by https://github.com/yanstd888/ — https://t.me/aiclub_id
package executor

import (
	"testing"

	"zrouterx/proxy/internal/providers"
)

// TestFreeProvidersBatch1 pins the wire contract for the six high-capacity
// providers ported from FreeLLMAPI. Entry, BaseURL and chat executor wiring
// are asserted together: a registry-only row would pass the catalog check
// while failing at dispatch time.
func TestFreeProvidersBatch1(t *testing.T) {
	RegisterAll()
	cases := []struct {
		id      string
		baseURL string
		wired   bool
	}{
		{"puter", "https://api.puter.com/drivers/call", false},
		{"cheapllm", "https://cheapllm.shop/v1/chat/completions", true},
		{"powertokens", "https://api.powertokens.ai/v1/chat/completions", true},
		{"radeon", "https://developer.amd.com.cn/radeon/api/v1/chat/completions", true},
		{"pollinations-direct", "https://gen.pollinations.ai/v1/chat/completions", true},
		{"moondream", "https://api.moondream.ai/v1/chat/completions", true},
	}
	for _, tc := range cases {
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
			if tc.wired && Get(tc.id) == nil {
				t.Errorf("%s has no chat executor registered", tc.id)
			}
		})
	}
}
