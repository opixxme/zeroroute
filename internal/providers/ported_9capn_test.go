// 9RouterX — this file is part of a port maintained by https://github.com/yanstd888/ — https://t.me/aiclub_id
// ZRouterX — fork of 9RouterX by yanstd888 (https://github.com/yanstd888/9routerx), maintained by zaiyin (https://github.com/zaiyin/zrouterx)
package providers

import (
	"slices"
	"testing"
)

// TestSenseNovaIntlProvider pins the international SenseNova lane (9capn
// v0.5.119): the .cn host answers 401 for international keys, so they get
// their own provider on token.sensenova.ai with the same catalog.
func TestSenseNovaIntlProvider(t *testing.T) {
	cfg, ok := KnownProviders["sensenova-intl"]
	if !ok {
		t.Fatal("sensenova-intl is missing from KnownProviders")
	}
	if cfg.BaseURL != "https://token.sensenova.ai/v1/chat/completions" {
		t.Errorf("sensenova-intl BaseURL = %q", cfg.BaseURL)
	}
	if cfg.ImageURL != "https://token.sensenova.ai/v1/images/generations" {
		t.Errorf("sensenova-intl ImageURL = %q", cfg.ImageURL)
	}
	if cfg.AuthHeader != "Authorization" || cfg.AuthScheme != "bearer" {
		t.Errorf("sensenova-intl auth = %q/%q", cfg.AuthHeader, cfg.AuthScheme)
	}
	meta, ok := ProviderRegistry["sensenova-intl"]
	if !ok {
		t.Fatal("sensenova-intl is missing from ProviderRegistry")
	}
	if meta.Website != "https://token.sensenova.ai" {
		t.Errorf("sensenova-intl website = %q", meta.Website)
	}
	// Same catalog as the .cn lane, including the two models 9capn v0.5.116
	// added to SenseNova (sensenova-6.8-flash, glm-5.3).
	for _, want := range []string{"sensenova-6.8-flash", "sensenova-6.8-flash-lite", "sensenova-u1.5-lite", "sensenova-u1.5-fast", "deepseek-v4-flash", "deepseek-flash", "glm-5.3", "glm-5.2", "kimi-k3"} {
		if !slices.Contains(GetProviderModels("sensenova-intl"), want) {
			t.Errorf("sensenova-intl catalog is missing %q", want)
		}
		if !slices.Contains(GetProviderModels("sensenova"), want) {
			t.Errorf("sensenova catalog is missing %q", want)
		}
	}
	if got := GetProviderAlias("sensenova-intl"); got != "sensenova-intl" {
		t.Errorf("sensenova-intl publishes alias %q, want itself", got)
	}
}

// TestCodexGPTImage26Catalog pins the GPT Image 2.6 models on the Codex
// image lane (9capn v0.5.116): catalog, kind map and capabilities must all
// agree, or the model is listed but routed as chat.
func TestCodexGPTImage26Catalog(t *testing.T) {
	for _, provider := range []string{"codex", "cx"} {
		for _, model := range []string{"gpt-image-2.6-flare", "gpt-image-2.6-sunburst"} {
			if !slices.Contains(GetProviderModels(provider), model) {
				t.Errorf("%s catalog is missing %q", provider, model)
			}
			if got := GetProviderModelKind(provider, model); got != "image" {
				t.Errorf("GetProviderModelKind(%q, %q) = %q, want image", provider, model, got)
			}
		}
	}
	for _, model := range []string{"gpt-image-2.6-flare", "gpt-image-2.6-sunburst"} {
		caps := GetCapabilitiesForModel("codex", model)
		if !caps.ImageOutput {
			t.Errorf("codex/%s capabilities lack ImageOutput: %+v", model, caps)
		}
	}
}

// TestModelsListPublishesThinkingLevels pins /v1/models publishing the
// thinking ladder (9capn v0.5.119): the data already existed in
// GetThinkingLevels, it just never reached the capabilities block clients
// read.
func TestModelsListPublishesThinkingLevels(t *testing.T) {
	detail := GetCapabilitiesDetailForModel("codex", "gpt-6-sol")
	want := []string{"low", "medium", "high", "xhigh", "max"}
	if !slices.Equal(detail.ThinkingLevels, want) {
		t.Errorf("codex/gpt-6-sol thinkingLevels = %v, want %v", detail.ThinkingLevels, want)
	}
	// A model with no reasoning carries no ladder.
	if got := GetCapabilitiesDetailForModel("openai", "gpt-4o"); len(got.ThinkingLevels) != 0 {
		t.Errorf("openai/gpt-4o thinkingLevels = %v, want none", got.ThinkingLevels)
	}
	// The combo aggregate takes the ladder from its first leaf.
	merged, ok := AggregateComboCapabilities([]CapabilitiesDetail{
		GetCapabilitiesDetailForModel("codex", "gpt-6-sol"),
		GetCapabilitiesDetailForModel("openai", "gpt-4o"),
	})
	if !ok {
		t.Fatal("AggregateComboCapabilities returned false")
	}
	if !slices.Equal(merged.ThinkingLevels, want) {
		t.Errorf("combo thinkingLevels = %v, want %v", merged.ThinkingLevels, want)
	}
}
