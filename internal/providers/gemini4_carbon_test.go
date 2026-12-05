// 9RouterX — all source code port and modification by https://github.com/yanstd888/ — https://t.me/aiclub_id
// ZRouterX — fork of 9RouterX by yanstd888 (https://github.com/yanstd888/9routerx), maintained by zaiyin (https://github.com/zaiyin/zrouterx)
package providers

import (
	"slices"
	"testing"

	"zrouterx/proxy/internal/pricing"
)

// Gemini 4 Carbon (port of 9capn v0.5.119): three tiers low|medium|high plus
// a bare alias resolving to medium, tracked in the Antigravity quota list
// like Argon. Regression coverage for the registry/capabilities/pricing
// wiring, mirroring TestGemini4ArgonWiring. Unlike Argon, Carbon is
// Antigravity-only in the reference registry — it is not added to the
// gemini/gemini-cli catalogs.
func TestGemini4CarbonWiring(t *testing.T) {
	InvalidateCapabilitiesCache()
	t.Cleanup(InvalidateCapabilitiesCache)

	t.Run("caps: reasoning, gemini-level, cannot disable, 1M window", func(t *testing.T) {
		caps := GetCapabilitiesForModel("gemini", "gemini-4-carbon")
		if !caps.Reasoning {
			t.Errorf("expected Reasoning=true")
		}
		if !caps.Vision {
			t.Errorf("expected Vision=true")
		}
		if caps.ThinkingFormat != "gemini-level" {
			t.Errorf("expected ThinkingFormat=gemini-level, got %q", caps.ThinkingFormat)
		}
		if caps.ThinkingCanDisable == nil || *caps.ThinkingCanDisable {
			t.Errorf("expected ThinkingCanDisable=false")
		}
		cw, maxOut := GetModelTokenLimits("gemini-4-carbon")
		if cw != 1048576 {
			t.Errorf("expected contextWindow=1048576, got %d", cw)
		}
		if maxOut != 65536 {
			t.Errorf("expected maxOutput=65536, got %d", maxOut)
		}
	})

	t.Run("thinking levels are low|medium|high only", func(t *testing.T) {
		got := GetThinkingLevels("gemini", "gemini-4-carbon")
		want := []string{"low", "medium", "high"}
		if !slices.Equal(got, want) {
			t.Errorf("GetThinkingLevels(gemini, gemini-4-carbon) = %v, want %v", got, want)
		}
	})

	t.Run("unsupported levels clamp to the nearest advertised level", func(t *testing.T) {
		clamped := ClampGeminiLevel("gemini", "gemini-4-carbon", "minimal")
		if clamped != "low" {
			t.Errorf("ClampGeminiLevel(gemini-4-carbon, minimal) = %q, want low", clamped)
		}
	})

	t.Run("intro pricing $2/$10 with 95% cache discount", func(t *testing.T) {
		p, ok := pricing.GetPricingForModel("gemini", "gemini-4-carbon")
		if !ok {
			t.Fatalf("expected pricing for gemini-4-carbon")
		}
		want := pricing.ModelPricing{
			InputPer1M:         2,
			OutputPer1M:        10,
			CachedPer1M:        0.1,
			ReasoningPer1M:     10,
			CacheCreationPer1M: 2,
		}
		if p != want {
			t.Errorf("pricing = %+v, want %+v", p, want)
		}

		// Effort-annotated alias prices at base rate
		pHigh, ok := pricing.GetPricingForModel("gemini", "gemini-4-carbon-high")
		if !ok {
			t.Fatalf("expected pricing for gemini-4-carbon-high")
		}
		if pHigh.InputPer1M != 2 {
			t.Errorf("pHigh.InputPer1M = %v, want 2", pHigh.InputPer1M)
		}
	})

	t.Run("registered on antigravity and ag", func(t *testing.T) {
		for _, p := range []string{"antigravity", "ag"} {
			models := ProviderModels[p]
			if !slices.Contains(models, "gemini-4-carbon") {
				t.Errorf("provider %s does not contain gemini-4-carbon in ProviderModels", p)
			}
			for _, tier := range []string{"gemini-4-carbon-high", "gemini-4-carbon-medium", "gemini-4-carbon-low"} {
				if !slices.Contains(models, tier) {
					t.Errorf("provider %s does not contain %s in ProviderModels", p, tier)
				}
			}
		}
	})
}
