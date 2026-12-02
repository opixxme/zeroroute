package providers

import (
	"testing"
)

// TestFreeProvidersBatchRegistry pins the PR49 display registry port from
// yanstd888/9routerx 8ec8cdfcb955: metadata membership, service kinds, alias
// round-trip and model catalog. Definitions only — no credential is asserted.
func TestFreeProvidersBatchRegistry(t *testing.T) {
	tests := []struct {
		id     string
		name   string
		alias  string
		kinds  []string
		hidden bool
		models int
	}{
		{"cheapllm", "CheapLLM", "cheapllm", []string{"llm"}, false, 1},
		{"powertokens", "PowerTokens", "pt", []string{"llm"}, false, 1},
		{"pollinations-direct", "Pollinations Direct", "pd", []string{"llm"}, false, 2},
		{"kiosapi", "Kios API", "kiosapi", []string{"llm"}, false, 5},
		{"experiential", "Experiential Labs", "experiential", []string{"llm"}, false, 7},
		{"deeprelay", "DeepRelay", "dr", []string{"llm"}, false, 6},
		{"qwencloud", "QwenCloud", "qc", []string{"llm"}, false, 5},
		{"serpsearch", "SerpSearch", "serp", []string{"webSearch"}, false, 0},
		{"outcrawl", "Outcrawl", "ocrawl", []string{"webSearch", "webFetch"}, false, 0},
		{"varosity", "Varosity", "varosity", []string{"image"}, false, 0},
		{"apify", "Apify", "apify", []string{"video"}, false, 0},
		{"speechify", "Speechify", "speechify", []string{"tts"}, false, 0},
		{"rime", "Rime", "rime", []string{"tts", "stt"}, false, 0},
		{"roboflow", "Roboflow", "roboflow", []string{"embedding"}, false, 0},
		{"deepai", "DeepAI", "deepai", []string{"image"}, false, 1},
		{"puter", "Puter", "puter", nil, true, 0},
		{"aclide", "Aclide", "aclide", nil, true, 0},
		{"sail", "Sail", "sail", nil, true, 1},
		{"jamai", "JamAI Base", "jamai", nil, true, 0},
		{"inner-ai", "Inner.ai", "in-ai", nil, true, 0},
		{"twinmind", "TwinMind", "tm", nil, true, 0},
		{"promptql", "PromptQL", "pql", nil, true, 0},
	}
	for _, tc := range tests {
		meta, ok := ProviderRegistry[tc.id]
		if !ok {
			t.Errorf("%s: missing registry entry", tc.id)
			continue
		}
		if meta.Name != tc.name {
			t.Errorf("%s name = %q, want %q", tc.id, meta.Name, tc.name)
		}
		if meta.Alias != tc.alias {
			t.Errorf("%s alias = %q, want %q", tc.id, meta.Alias, tc.alias)
		}
		if tc.hidden != meta.Hidden {
			t.Errorf("%s hidden = %v, want %v", tc.id, meta.Hidden, tc.hidden)
		}
		if tc.kinds == nil {
			if meta.ServiceKinds != nil {
				t.Errorf("%s serviceKinds = %v, want none", tc.id, meta.ServiceKinds)
			}
		} else if len(meta.ServiceKinds) != len(tc.kinds) {
			t.Errorf("%s serviceKinds = %v, want %v", tc.id, meta.ServiceKinds, tc.kinds)
		}
		if tc.alias != tc.id && ResolveAlias(tc.alias) != tc.id {
			t.Errorf("alias %s did not resolve to %s", tc.alias, tc.id)
		}
		if got := len(ProviderModels[tc.id]); got != tc.models {
			t.Errorf("%s models = %d, want %d", tc.id, got, tc.models)
		}
	}
	// qwencloud must stay distinct from the regional token-plan lane.
	if KnownProviders["qwencloud"].BaseURL == KnownProviders["qwen-cloud-token-plan"].BaseURL {
		t.Error("qwencloud and qwen-cloud-token-plan share a base URL")
	}
	// A lane without a chat executor must not claim the llm kind.
	for _, id := range []string{"puter", "aclide", "sail", "jamai", "inner-ai", "twinmind", "promptql"} {
		for _, kind := range ProviderRegistry[id].ServiceKinds {
			if kind == "llm" {
				t.Errorf("%s advertises llm without an executor", id)
			}
		}
	}
}
