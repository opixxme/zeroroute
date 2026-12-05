// 9RouterX — this file is part of a port maintained by https://github.com/yanstd888/ — https://t.me/aiclub_id
// ZRouterX — fork of 9RouterX by yanstd888 (https://github.com/yanstd888/9routerx), maintained by zaiyin (https://github.com/zaiyin/zrouterx)
package providers

import (
	"sort"
	"testing"
)

// TestProviderAliasAudit is the registry-wide alias audit (VansRouter #213
// style): every provider id must resolve to itself, every picker-visible
// alias must round-trip to its provider, no token may be claimed by two
// providers, and the muse family must stay split. A collision here is a
// routing bug, not a cosmetic one: the prefix is the only thing separating
// `ag/gemini-3-pro` from `gemini/gemini-3-pro`, so two providers publishing
// one token silently steal each other's traffic.
func TestProviderAliasAudit(t *testing.T) {
	ids := make(map[string]struct{})
	for id := range ProviderRegistry {
		ids[id] = struct{}{}
	}
	for id := range KnownProviders {
		ids[id] = struct{}{}
	}
	sorted := make([]string, 0, len(ids))
	for id := range ids {
		sorted = append(sorted, id)
	}
	sort.Strings(sorted)

	// 1. Every provider id resolves to itself: an id that is also another
	// provider's alias key would route to the wrong provider.
	//
	// The one exception is the hidden `mmf` row: upstream registers it as a
	// provider (the frontend pins it: "includes hidden mmf provider"), and
	// `mmf` is ALSO mimo-free's wire alias, so ResolveAlias maps it to
	// mimo-free. The row is hidden and the frontend alias-dedup drops one of
	// the pair at render time; nothing routes through the row itself.
	for _, id := range sorted {
		if id == "mmf" {
			continue
		}
		if got := ResolveAlias(id); got != id {
			t.Errorf("provider id %q resolves to %q, want itself (another provider claims it as an alias)", id, got)
		}
	}
	if got := ResolveAlias("mmf"); got != "mimo-free" {
		t.Errorf("ResolveAlias(mm) = %q, want mimo-free (the hidden mmf row's token belongs to mimo-free)", got)
	}

	// 2. Every published alias round-trips: the token the picker shows for
	// a provider must resolve back to that provider. The hidden mmf row is
	// exempt for the same reason as check 1.
	for _, id := range sorted {
		if id == "mmf" {
			continue
		}
		alias := GetProviderAlias(id)
		if alias == "" {
			t.Errorf("provider %q publishes an empty alias", id)
			continue
		}
		if got := ResolveAlias(alias); got != id {
			t.Errorf("provider %q publishes alias %q, which resolves to %q", id, alias, got)
		}
	}

	// 3. No token is claimed by two providers. A token is claimed three
	// ways: as a provider id, as a published alias, and as a resolve-only
	// alias in ProviderAliasMap. All three namespaces share the same wire
	// prefix, so a token owned twice is ambiguous routing — except `mmf`,
	// which the hidden mmf row and mimo-free share by upstream design (see
	// check 1).
	owners := make(map[string]string)
	claim := func(token, owner, kind string) {
		if token == "" {
			return
		}
		if prev, ok := owners[token]; ok && prev != owner {
			if token == "mmf" && ((prev == "mmf" && owner == "mimo-free") || (prev == "mimo-free" && owner == "mmf")) {
				return
			}
			t.Errorf("token %q is claimed by both %q and %q (%s)", token, prev, owner, kind)
			return
		}
		owners[token] = owner
	}
	for _, id := range sorted {
		claim(id, id, "provider id")
		claim(GetProviderAlias(id), id, "published alias")
	}
	for alias, canon := range ProviderAliasMap {
		claim(alias, canon, "resolve alias")
	}

	// 4. The picker alias round-trips: the dashboard serves
	// ProviderRegistry verbatim, so the Alias it shows for a provider must
	// resolve back to that provider. (The published prefix and the registry
	// Alias may still differ by design — RegistryAliases is uiAlias-first —
	// but both must resolve to the same provider, which checks 2 and 4
	// together guarantee.)
	for _, id := range sorted {
		if id == "mmf" {
			continue // hidden mmf row: its alias belongs to mimo-free (check 1)
		}
		meta, ok := ProviderRegistry[id]
		if !ok || meta.Alias == "" {
			continue
		}
		if got := ResolveAlias(meta.Alias); got != id {
			t.Errorf("provider %q: picker alias %q resolves to %q", id, meta.Alias, got)
		}
	}

	// 5. No ghost entries: every published alias must name a real provider,
	// and every resolve alias must target one. A ghost claims a token for a
	// provider that does not exist (vertex, vertex-partner and mimocode-free
	// were removed this way) and a dangling target routes nowhere.
	for id := range RegistryAliases {
		if _, ok := ids[id]; !ok {
			t.Errorf("RegistryAliases key %q is not a provider", id)
		}
	}
	for alias, canon := range ProviderAliasMap {
		if _, ok := ids[canon]; !ok {
			t.Errorf("ProviderAliasMap %q targets %q, which is not a provider", alias, canon)
		}
	}

	// 6. muse vs muse-web stay separate providers: the API lane
	// (muse-spark-1.x) and the web lane (ernie/muse-spark/auto) share a
	// brand name but route to different upstreams, so neither may resolve
	// to the other and neither may publish the other's token.
	if got := ResolveAlias("muse"); got != "muse" {
		t.Errorf("muse resolves to %q, want muse", got)
	}
	if got := ResolveAlias("muse-web"); got != "muse-web" {
		t.Errorf("muse-web resolves to %q, want muse-web", got)
	}
	if GetProviderAlias("muse") == GetProviderAlias("muse-web") {
		t.Errorf("muse and muse-web publish the same alias %q", GetProviderAlias("muse"))
	}
	museModels := GetProviderModels("muse")
	webModels := GetProviderModels("muse-web")
	seen := make(map[string]struct{}, len(museModels))
	for _, m := range museModels {
		seen[m] = struct{}{}
	}
	for _, m := range webModels {
		if _, ok := seen[m]; ok {
			t.Errorf("model %q is listed under both muse and muse-web", m)
		}
	}
}
