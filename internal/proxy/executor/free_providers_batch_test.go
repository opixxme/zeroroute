package executor

import (
	"testing"

	"zrouterx/proxy/internal/providers"
)

// KnownProvidersMap returns a provider's base URL when its transport exists.
func KnownProvidersMap(id string) (string, bool) {
	meta, ok := providers.KnownProviders[id]
	if !ok {
		return "", false
	}
	return meta.BaseURL, true
}

func resolveAliasForTest(alias string) string {
	return providers.ResolveAlias(alias)
}

// TestFreeProvidersBatchStatic pins the PR49 batch definitions ported from
// yanstd888/9routerx 8ec8cdfcb955: transport presence, exact base URL,
// registry membership, canonical alias resolution and executor registration
// for the generic OpenAI lanes. No credential is asserted — a provider stays
// inactive until the operator adds a key through the dashboard.
func TestFreeProvidersBatchStatic(t *testing.T) {
	RegisterAll()
	type expectation struct {
		baseURL string
		alias   string
		typed   bool // executor registered
	}
	tests := map[string]expectation{
		// Batch 1
		"cheapllm":            {"https://cheapllm.shop/v1/chat/completions", "clm", true},
		"powertokens":         {"https://api.powertokens.ai/v1/chat/completions", "pt", true},
		"radeon":              {"https://developer.amd.com.cn/radeon/api/v1/chat/completions", "rmd", true},
		"pollinations-direct": {"https://gen.pollinations.ai/v1/chat/completions", "pd", true},
		"moondream":           {"https://api.moondream.ai/v1/chat/completions", "mood", true},
		// Batch 2
		"blockrun":       {"https://api.blockrun.ai/v1/chat/completions", "bkr", true},
		"inferbase":      {"https://api.inferbase.ai/v1/chat/completions", "ibs", true},
		"kenari":         {"https://kenari.id/v1/chat/completions", "kn", true},
		"kiosapi":        {"https://api.kiosapi.id/v1/chat/completions", "kios", true},
		"llmtr":          {"https://llmtr.com/v1/chat/completions", "ltr", true},
		"lucidity":       {"https://composite.lucidity.sh/v1/chat/completions", "luc", true},
		"meldport":       {"https://api.meldport.com/v1/chat/completions", "mp", true},
		"novai":          {"https://aiapi-pro.com/v1/chat/completions", "nvo", true},
		"silvr":          {"https://api.silvrai.net/v1/chat/completions", "slv", true},
		"waterfall":      {"https://api.getwaterfall.org/v1/chat/completions", "wtr", true},
		"iteracompute":   {"https://api.iteracompute.com/v1/chat/completions", "itc", true},
		"dreamprompting": {"https://dreamprompting.com/api/v1/chat/completions", "dp", true},
		"simplellm":      {"https://api.simplellm.eu/v1/chat/completions", "sl", true},
		"zro":            {"https://zro.moonmath.ai/v1/chat/completions", "zr", true},
		"clod":           {"https://api.clod.io/v1/chat/completions", "cld", true},
		// Batch 3 chat
		"gizmo":        {"https://api.gizmoplatforms.com/api/v1/chat/completions", "gz", true},
		"nabh":         {"https://api.nabh.cloud/v1/chat/completions", "nab", true},
		"nutrient":     {"https://api.nutrient.io/ai/v1/chat/completions", "nut", true},
		"experiential": {"https://api.experientiallabs.ai/v1/chat/completions", "exp", true},
		"septor":       {"https://api.septorlabs.com/v1/chat/completions", "spt", true},
		"apinex":       {"https://api.apinex.bond/v1/chat/completions", "apx", true},
		"blaze":        {"https://api.blazeapi.org/paid/v1/chat/completions", "blz", true},
		"plugsky":      {"https://plugsky.com/v1/chat/completions", "plg", true},
		// Batch 4/5 chat
		"deeprelay":     {"https://api.deeprelay.ai/v1/chat/completions", "dr", true},
		"opendesign-go": {"https://amr-link.open-design.ai/v1/chat/completions", "odg", true},
		"qwencloud":     {"https://token-plan.maas.qwencloudapi.com/compatible-mode/v1/chat/completions", "qc", true},
		// Batch 6 chat
		"x5lab":      {"https://api.x5lab.dev/v1/chat/completions", "x5", true},
		"maxai":      {"https://api.maxai.me/v1/chat/completions", "mx", true},
		"chat-oripe": {"https://api.oriper.com/v1/chat/completions", "ori", true},
		"meta-llama": {"https://api.llama.com/compat/v1/chat/completions", "mll", true},
		// Hidden lanes without a wire executor: config present, no executor.
		"puter":    {"https://api.puter.com/drivers/call", "puter", false},
		"aclide":   {"https://aclide.com/v1/responses", "aclide", false},
		"sail":     {"https://api.sailresearch.com/v1/responses", "sail", false},
		"jamai":    {"https://api.jamaibase.com/api/v1/chat/completions", "jam", false},
		"inner-ai": {"https://chatapi.innerai.com/chat", "in-ai", false},
		"twinmind": {"https://api2.twinmind.com/api/v3", "tm", false},
		"promptql": {"https://data.prompt.ql.app/promptql/playground-v2-hge/v1/graphql", "pql", false},
		// serenhope batch (v1.5.83): CCode rides the generic OpenAI lane
		// (the free-tier gate is its StaticHeaders UA), DeepAI Free has a
		// dedicated form-post executor. deepai-free is the id because "dai"
		// is already DIT.ai's alias and "deepai" is the image provider.
		"ccode":       {"https://api.ccode.si/v1/chat/completions", "ccode", true},
		"deepai-free": {"https://api.deepai.org", "deepai-free", true},
	}
	for id, want := range tests {
		cfg, ok := KnownProvidersMap(id)
		if !ok {
			t.Errorf("%s: missing transport config", id)
			continue
		}
		if cfg != want.baseURL {
			t.Errorf("%s base URL = %q, want %q", id, cfg, want.baseURL)
		}
		if got := resolveAliasForTest(id); got != id {
			t.Errorf("%s does not resolve to itself (got %q)", id, got)
		}
		if want.alias != "" && want.alias != id {
			if got := resolveAliasForTest(want.alias); got != id {
				t.Errorf("alias %s = %q, want %s", want.alias, got, id)
			}
		}
		if got := Get(id) != nil; got != want.typed {
			t.Errorf("%s executor registered = %v, want %v", id, got, want.typed)
		}
	}
}
