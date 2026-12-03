// 9RouterX — this file is part of a port maintained by https://github.com/yanstd888/ — https://t.me/aiclub_id
// ZRouterX — fork of 9RouterX by yanstd888 (https://github.com/yanstd888/9routerx), maintained by zaiyin (https://github.com/zaiyin/zrouterx)
package chat

import (
	"testing"

	"zrouterx/proxy/internal/db"
	"zrouterx/proxy/internal/providers"
)

// TestHandleModels_DefaultModeIncludesNoAuthProviders pins the 9Router parity
// fix: the default listing must expose the noAuth/free-tier registry providers
// even when they have no connection row, the way upstream buildModelsList
// injects every noAuth FREE_PROVIDERS entry into its connection map
// (decolua/9router src/app/api/v1/models/route.js). Before the fix the
// default mode only published them after a catalog sync; without a sync oc/
// was absent entirely.
func TestHandleModels_DefaultModeIncludesNoAuthProviders(t *testing.T) {
	database, cleanup := setupChatTestDB(t)
	defer cleanup()
	if _, err := database.Exec(`DELETE FROM providerConnections`); err != nil {
		t.Fatalf("delete connections: %v", err)
	}
	if _, err := database.Exec(`DELETE FROM kv WHERE scope='disabledModels'`); err != nil {
		t.Fatalf("delete disabled: %v", err)
	}
	if _, err := database.Exec(`INSERT INTO providerConnections (id, provider, authType, name, priority, isActive, data, createdAt, updatedAt) VALUES
		('conn-kiro-1', 'kiro', 'oauth', 'Kiro Account', 1, 1, '{"apiKey":"tok"}', '2026-07-18T00:00:00Z', '2026-07-18T00:00:00Z')`); err != nil {
		t.Fatalf("seed kiro: %v", err)
	}

	h := NewChatHandler(db.NewRepo(database))
	ids := fetchModels(t, h, "").idSet()

	// The shipped opencode registry (no sync in this process): the three
	// contributor/free models the registry ships.
	for _, want := range []string{
		"oc/muse-spark-1.2-contributor-free",
		"oc/muse-spark-1.3-contributor-free",
		"oc/jev-1.13-free",
	} {
		if !ids[want] {
			t.Errorf("default mode dropped noAuth opencode model %q", want)
		}
	}
	// The other noAuth registry providers with a static catalog.
	if !ids["ocs/big-pickle"] {
		t.Error("default mode dropped noAuth opencode-server models")
	}
	if !ids["ovh/gpt-oss-120b"] {
		t.Error("default mode dropped noAuth ovh models")
	}
	// The active connection's own provider still publishes.
	if !hasPrefixID(ids, "kr/") {
		t.Error("default mode dropped the active kiro connection's models")
	}
	// An unconnected credentialed provider must still be excluded.
	if hasPrefixID(ids, "nv/") || hasPrefixID(ids, "nvidia/") {
		t.Error("default mode leaked an unconnected credentialed provider")
	}
}

// TestHandleModels_DefaultModeSyncedCatalogWins proves a synced catalog still
// beats the shipped registry in the default listing now that the noAuth pass
// runs there: the synced list replaces the registry list for opencode, it
// does not merge with it.
func TestHandleModels_DefaultModeSyncedCatalogWins(t *testing.T) {
	database, cleanup := setupChatTestDB(t)
	defer cleanup()
	if _, err := database.Exec(`DELETE FROM providerConnections`); err != nil {
		t.Fatalf("delete connections: %v", err)
	}
	if _, err := database.Exec(`DELETE FROM kv WHERE scope='disabledModels'`); err != nil {
		t.Fatalf("delete disabled: %v", err)
	}
	if _, err := database.Exec(`INSERT INTO providerConnections (id, provider, authType, name, priority, isActive, data, createdAt, updatedAt) VALUES
		('conn-kiro-1', 'kiro', 'oauth', 'Kiro Account', 1, 1, '{"apiKey":"tok"}', '2026-07-18T00:00:00Z', '2026-07-18T00:00:00Z')`); err != nil {
		t.Fatalf("seed kiro: %v", err)
	}

	providers.SetSyncedModels("opencode", []providers.SyncedModel{
		{ID: "big-pickle", Kind: "chat"},
		{ID: "deepseek-v4.1-flash-free", Kind: "chat"},
	})
	t.Cleanup(func() { providers.ClearSyncedModels("opencode") })

	h := NewChatHandler(db.NewRepo(database))
	ids := fetchModels(t, h, "").idSet()

	for _, want := range []string{"oc/big-pickle", "oc/deepseek-v4.1-flash-free"} {
		if !ids[want] {
			t.Errorf("default mode dropped synced opencode model %q", want)
		}
	}
	// Registry-only models must not survive the sync, under either spelling.
	for _, gone := range []string{
		"oc/muse-spark-1.2-contributor-free",
		"oc/muse-spark-1.3-contributor-free",
		"opencode/muse-spark-1.2-contributor-free",
		"opencode/muse-spark-1.3-contributor-free",
	} {
		if ids[gone] {
			t.Errorf("synced catalog did not replace the registry: %q still listed", gone)
		}
	}
}

// TestHandleModels_DefaultModeNoAuthConnectionOwnsItsCatalog mirrors the
// connected-mode rule for the default listing: a connection pinning
// enabledModels keeps the list narrowed, and the noAuth pass must not
// re-publish the static catalog behind its back.
func TestHandleModels_DefaultModeNoAuthConnectionOwnsItsCatalog(t *testing.T) {
	database, cleanup := setupChatTestDB(t)
	defer cleanup()
	if _, err := database.Exec(`DELETE FROM providerConnections`); err != nil {
		t.Fatalf("delete connections: %v", err)
	}
	if _, err := database.Exec(`DELETE FROM kv WHERE scope='disabledModels'`); err != nil {
		t.Fatalf("delete disabled: %v", err)
	}
	if _, err := database.Exec(`INSERT INTO providerConnections (id, provider, authType, name, priority, isActive, data, createdAt, updatedAt) VALUES
		('conn-oc-1', 'opencode', 'api_key', 'OpenCode', 1, 1, '{"apiKey":"public","enabledModels":["big-pickle"]}', '2026-07-18T00:00:00Z', '2026-07-18T00:00:00Z')`); err != nil {
		t.Fatalf("seed opencode: %v", err)
	}

	h := NewChatHandler(db.NewRepo(database))
	ids := fetchModels(t, h, "").idSet()

	if !ids["oc/big-pickle"] {
		t.Error("default mode dropped the pinned enabledModel of an active connection")
	}
	if ids["oc/jev-1.13-free"] {
		t.Error("noAuth pass re-published the static catalog over a connection's enabledModels")
	}
}

// TestHandleModels_DefaultModeNoAuthDisabledConnectionStillPublishes pins the
// upstream rule for disabled rows: a noAuth free provider is injected into
// the listing whether or not its connection rows are active, because the
// injection checks the provider map, not the connection table. A keyed
// provider's inactive row, by contrast, publishes nothing.
func TestHandleModels_DefaultModeNoAuthDisabledConnectionStillPublishes(t *testing.T) {
	database, cleanup := setupChatTestDB(t)
	defer cleanup()
	if _, err := database.Exec(`DELETE FROM providerConnections`); err != nil {
		t.Fatalf("delete connections: %v", err)
	}
	if _, err := database.Exec(`DELETE FROM kv WHERE scope='disabledModels'`); err != nil {
		t.Fatalf("delete disabled: %v", err)
	}
	if _, err := database.Exec(`INSERT INTO providerConnections (id, provider, authType, name, priority, isActive, data, createdAt, updatedAt) VALUES
		('conn-kiro-1', 'kiro', 'oauth', 'Kiro Account', 1, 1, '{"apiKey":"tok"}', '2026-07-18T00:00:00Z', '2026-07-18T00:00:00Z'),
		('conn-oc-off', 'opencode', 'none', 'OpenCode off', 1, 0, '{}', '2026-07-18T00:00:00Z', '2026-07-18T00:00:00Z'),
		('conn-ds-off', 'deepseek', 'apikey', 'DeepSeek off', 1, 0, '{"apiKey":"sk-off"}', '2026-07-18T00:00:00Z', '2026-07-18T00:00:00Z')`); err != nil {
		t.Fatalf("seed connections: %v", err)
	}

	h := NewChatHandler(db.NewRepo(database))
	ids := fetchModels(t, h, "").idSet()

	if !ids["oc/jev-1.13-free"] {
		t.Error("default mode hid a noAuth provider whose only connection row is inactive")
	}
	if hasPrefixID(ids, "ds/") {
		t.Error("default mode published an inactive keyed provider")
	}
}

// TestHandleModels_DefaultModeDisabledNoAuthModelStaysHidden proves the
// disabled-model gate still wins over the new noAuth pass: disabling one
// opencode model removes exactly that model from the default listing.
func TestHandleModels_DefaultModeDisabledNoAuthModelStaysHidden(t *testing.T) {
	database, cleanup := setupChatTestDB(t)
	defer cleanup()
	if _, err := database.Exec(`DELETE FROM providerConnections`); err != nil {
		t.Fatalf("delete connections: %v", err)
	}
	if _, err := database.Exec(`DELETE FROM kv WHERE scope='disabledModels'`); err != nil {
		t.Fatalf("delete disabled: %v", err)
	}
	if _, err := database.Exec(`INSERT INTO providerConnections (id, provider, authType, name, priority, isActive, data, createdAt, updatedAt) VALUES
		('conn-kiro-1', 'kiro', 'oauth', 'Kiro Account', 1, 1, '{"apiKey":"tok"}', '2026-07-18T00:00:00Z', '2026-07-18T00:00:00Z')`); err != nil {
		t.Fatalf("seed kiro: %v", err)
	}
	if _, err := database.Exec(`INSERT INTO kv (scope, key, value) VALUES ('disabledModels', 'oc', ?)`,
		`["muse-spark-1.2-contributor-free"]`); err != nil {
		t.Fatalf("seed disabled: %v", err)
	}

	h := NewChatHandler(db.NewRepo(database))
	ids := fetchModels(t, h, "").idSet()

	if ids["oc/muse-spark-1.2-contributor-free"] {
		t.Error("default mode listed a disabled noAuth model")
	}
	if !ids["oc/muse-spark-1.3-contributor-free"] {
		t.Error("disabling one noAuth model hid its siblings")
	}
}

// TestHandleModels_DefaultModeHiddenNoAuthStaysHidden pins the deliberate
// ZRouterX divergence from upstream for the new default path: a provider
// marked Hidden (mimo-free) is never offered in /v1/models, even though
// upstream publishes mmf/mimo-auto in its default listing. Routing still
// resolves it; only the listing hides it.
func TestHandleModels_DefaultModeHiddenNoAuthStaysHidden(t *testing.T) {
	if cfg, ok := providers.KnownProviders["mimo-free"]; !ok || !cfg.Hidden || !cfg.NoAuth {
		t.Skip("fixture assumes mimo-free is a hidden no-auth provider")
	}
	database, cleanup := setupChatTestDB(t)
	defer cleanup()
	if _, err := database.Exec(`DELETE FROM providerConnections`); err != nil {
		t.Fatalf("delete connections: %v", err)
	}
	if _, err := database.Exec(`DELETE FROM kv WHERE scope='disabledModels'`); err != nil {
		t.Fatalf("delete disabled: %v", err)
	}
	if _, err := database.Exec(`INSERT INTO providerConnections (id, provider, authType, name, priority, isActive, data, createdAt, updatedAt) VALUES
		('conn-kiro-1', 'kiro', 'oauth', 'Kiro Account', 1, 1, '{"apiKey":"tok"}', '2026-07-18T00:00:00Z', '2026-07-18T00:00:00Z')`); err != nil {
		t.Fatalf("seed kiro: %v", err)
	}

	h := NewChatHandler(db.NewRepo(database))
	ids := fetchModels(t, h, "").idSet()

	if hasPrefixID(ids, "mmf/") || hasPrefixID(ids, "mimo-free/") {
		t.Error("default mode published the hidden noAuth provider mimo-free")
	}
	// Control: the noAuth pass ran (oc/ is only published by it here).
	if !hasPrefixID(ids, "oc/") {
		t.Error("noAuth pass did not run in default mode; the hidden absence proves nothing")
	}
}
