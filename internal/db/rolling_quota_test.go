// 9RouterX — derived from the work of https://github.com/yanstd888/ — port and modifications by the maintainers — https://t.me/aiclub_id
// ZRouterX — fork of 9RouterX by yanstd888 (https://github.com/yanstd888/9routerx), maintained by zaiyin (https://github.com/zaiyin/zrouterx)
package db

import (
	"strings"
	"testing"
	"time"

	"zrouterx/proxy/internal/handlerutil"
	"zrouterx/proxy/internal/keikey"
	"zrouterx/proxy/internal/quota"
)

// insertRollingUsage writes one usageHistory row for a key at a chosen
// instant, under the masked spelling the gateway writes for live requests.
func insertRollingUsage(t *testing.T, r *Repo, rawKey string, at time.Time, prompt, completion int) {
	t.Helper()
	if _, err := r.db.Exec(`INSERT INTO usageHistory (timestamp, provider, model, connectionId, apiKey, clientKey, endpoint, promptTokens, completionTokens, cost, status, tokens, meta)
		VALUES (?, 'openai', 'gpt-4o', 'c1', ?, ?, '/v1/chat/completions', ?, ?, 0, 'success', '{}', '{}')`,
		at.UTC().Format(time.RFC3339), handlerutil.MaskAPIKey(rawKey), handlerutil.MaskAPIKey(rawKey), prompt, completion); err != nil {
		t.Fatalf("seed usage: %v", err)
	}
}

// TestRollingTokensForKeySlidingWindow proves the window slides from now: a
// token spent 25 hours ago stops counting against a 24h quota, while a
// token spent an hour ago still counts — the property that separates this
// from the calendar BudgetPeriod, whose daily window would keep both until
// midnight.
func TestRollingTokensForKeySlidingWindow(t *testing.T) {
	r := openEphemeralSchemaDB(t)
	const rawKey = "<redacted>"
	if err := r.CreateApiKey("krw", rawKey, "rolling", ""); err != nil {
		t.Fatalf("CreateApiKey: %v", err)
	}
	now := time.Now().UTC()
	insertRollingUsage(t, r, rawKey, now.Add(-25*time.Hour), 4000, 1000) // 5000, outside 24h
	insertRollingUsage(t, r, rawKey, now.Add(-time.Hour), 70, 30)        // 100, inside 24h
	insertRollingUsage(t, r, rawKey, now.Add(-8*24*time.Hour), 900, 100) // 1000, outside 7d
	insertRollingUsage(t, r, rawKey, now.Add(-6*24*time.Hour), 400, 100) // 500, inside 7d

	used24, err := r.RollingTokensForKey(t.Context(), "krw", rawKey, quota.ResolveWindow(quota.Window24h, now).Since, false)
	if err != nil {
		t.Fatalf("RollingTokensForKey 24h: %v", err)
	}
	if used24 != 100 {
		t.Errorf("24h spend = %d, want 100 (the 25h-old 5000 must have fallen out)", used24)
	}
	used7, err := r.RollingTokensForKey(t.Context(), "krw", rawKey, quota.ResolveWindow(quota.Window7d, now).Since, false)
	if err != nil {
		t.Fatalf("RollingTokensForKey 7d: %v", err)
	}
	if used7 != 5600 {
		t.Errorf("7d spend = %d, want 5600 (100 recent + 5000 from 25h ago + 500 from 6 days ago; the 8-day 1000 must have fallen out)", used7)
	}
	usedAll, err := r.RollingTokensForKey(t.Context(), "krw", rawKey, "", true)
	if err != nil {
		t.Fatalf("RollingTokensForKey all: %v", err)
	}
	if usedAll != 6600 {
		t.Errorf("all-time spend = %d, want 6600", usedAll)
	}
}

// TestRollingQuotaReset proves a rolling reset starts the window over
// without touching the lifetime quota: the lifetime mark is a different
// column, so the lifetime spend still counts every row.
func TestRollingQuotaReset(t *testing.T) {
	r := openEphemeralSchemaDB(t)
	const rawKey = "<redacted>"
	if err := r.CreateApiKey("krr", rawKey, "rolling reset", ""); err != nil {
		t.Fatalf("CreateApiKey: %v", err)
	}
	if err := r.SetApiKeyRollingQuota("krr", 1000, quota.Window24h); err != nil {
		t.Fatalf("SetApiKeyRollingQuota: %v", err)
	}
	insertRollingUsage(t, r, rawKey, time.Now().UTC(), 700, 400) // 1100

	used, err := r.GetRollingTokenUsageByID(t.Context(), "krr")
	if err != nil {
		t.Fatalf("GetRollingTokenUsageByID before reset: %v", err)
	}
	if used != 1100 {
		t.Fatalf("rolling usage before reset = %d, want 1100", used)
	}
	if _, err := r.ResetApiKeyRollingQuota(t.Context(), "krr"); err != nil {
		t.Fatalf("ResetApiKeyRollingQuota: %v", err)
	}
	used, err = r.GetRollingTokenUsageByID(t.Context(), "krr")
	if err != nil {
		t.Fatalf("GetRollingTokenUsageByID after reset: %v", err)
	}
	if used != 0 {
		t.Errorf("rolling usage after reset = %d, want 0", used)
	}
	insertRollingUsage(t, r, rawKey, time.Now().UTC(), 7, 3)
	used, err = r.GetRollingTokenUsageByID(t.Context(), "krr")
	if err != nil {
		t.Fatalf("GetRollingTokenUsageByID after new spend: %v", err)
	}
	if used != 10 {
		t.Errorf("rolling usage after new spend = %d, want 10", used)
	}

	// The lifetime quota was never reset: it still counts everything.
	lifetime, err := r.GetApiKeyTokenUsageByID(t.Context(), "krr")
	if err != nil {
		t.Fatalf("GetApiKeyTokenUsageByID: %v", err)
	}
	if lifetime != 1110 {
		t.Errorf("lifetime usage after rolling reset = %d, want 1110", lifetime)
	}
}

// TestRollingQuotaResetHashedKey proves the reset mark is resolved by key
// ID, not by secret: a hashed row (every key the dashboard issues) holds
// no plaintext to match on, so a lookup by secret would find no mark and
// the reset would silently not take effect on the data plane — the E2E
// caught exactly this: the usage endpoint read 0 after reset while the
// next chat request still answered 429 with the pre-reset spend.
func TestRollingQuotaResetHashedKey(t *testing.T) {
	r := openEphemeralSchemaDB(t)
	const rawKey = "sk-test-hashed-000000000001"
	verifier, err := keikey.Hash(rawKey)
	if err != nil {
		t.Fatalf("keikey.Hash: %v", err)
	}
	if err := r.CreateHashedApiKey("kh", verifier, keikey.LookupHash(rawKey),
		handlerutil.MaskAPIKey(rawKey), "hashed", ""); err != nil {
		t.Fatalf("CreateHashedApiKey: %v", err)
	}
	if err := r.SetApiKeyRollingQuota("kh", 1000, quota.Window24h); err != nil {
		t.Fatalf("SetApiKeyRollingQuota: %v", err)
	}
	insertRollingUsage(t, r, rawKey, time.Now().UTC(), 700, 400) // 1100

	used, err := r.RollingTokensForKey(t.Context(), "kh", rawKey, quota.ResolveWindow(quota.Window24h, time.Now()).Since, false)
	if err != nil {
		t.Fatalf("RollingTokensForKey before reset: %v", err)
	}
	if used != 1100 {
		t.Fatalf("rolling usage before reset = %d, want 1100", used)
	}
	if _, err := r.ResetApiKeyRollingQuota(t.Context(), "kh"); err != nil {
		t.Fatalf("ResetApiKeyRollingQuota: %v", err)
	}
	used, err = r.RollingTokensForKey(t.Context(), "kh", rawKey, quota.ResolveWindow(quota.Window24h, time.Now()).Since, false)
	if err != nil {
		t.Fatalf("RollingTokensForKey after reset: %v", err)
	}
	if used != 0 {
		t.Errorf("rolling usage after reset = %d, want 0 (hashed row must resolve its mark by id)", used)
	}
}

// for the All-time window and is excluded from the sliding ones: pruned
// rows have no timestamp left, so their age inside a 24h window is
// unknowable.
func TestRollingQuotaCarryoverOnlyAllTime(t *testing.T) {
	r := openEphemeralSchemaDB(t)
	const rawKey = "<redacted>"
	if err := r.CreateApiKey("krc", rawKey, "carryover", ""); err != nil {
		t.Fatalf("CreateApiKey: %v", err)
	}
	if _, err := r.db.Exec(`INSERT INTO usageLedgerCarryover (keyId, tokens, updatedAt) VALUES ('krc', 1234, '2026-10-01T00:00:00Z')`); err != nil {
		t.Fatalf("seed carryover: %v", err)
	}

	if err := r.SetApiKeyRollingQuota("krc", 10000, quota.Window24h); err != nil {
		t.Fatalf("SetApiKeyRollingQuota 24h: %v", err)
	}
	used, err := r.GetRollingTokenUsageByID(t.Context(), "krc")
	if err != nil {
		t.Fatalf("GetRollingTokenUsageByID 24h: %v", err)
	}
	if used != 0 {
		t.Errorf("24h usage with carryover = %d, want 0", used)
	}

	if err := r.SetApiKeyRollingQuota("krc", 10000, quota.WindowAll); err != nil {
		t.Fatalf("SetApiKeyRollingQuota all: %v", err)
	}
	used, err = r.GetRollingTokenUsageByID(t.Context(), "krc")
	if err != nil {
		t.Fatalf("GetRollingTokenUsageByID all: %v", err)
	}
	if used != 1234 {
		t.Errorf("all-time usage with carryover = %d, want 1234", used)
	}
}

// TestGetRollingTokenUsageForKeysMatchesPerKeyRead proves the batched page
// read returns exactly what the per-key reader returns for the same rows.
func TestGetRollingTokenUsageForKeysMatchesPerKeyRead(t *testing.T) {
	r := openEphemeralSchemaDB(t)
	now := time.Now().UTC()
	keys := map[string]string{"k24": quota.Window24h, "k7": quota.Window7d, "kall": quota.WindowAll, "knone": ""}
	for id, window := range keys {
		raw := "<redacted>" + id
		if err := r.CreateApiKey(id, raw, id, ""); err != nil {
			t.Fatalf("CreateApiKey(%s): %v", id, err)
		}
		if window != "" {
			if err := r.SetApiKeyRollingQuota(id, 100000, window); err != nil {
				t.Fatalf("SetApiKeyRollingQuota(%s): %v", id, err)
			}
		}
		insertRollingUsage(t, r, raw, now.Add(-time.Hour), 100, 50)
		insertRollingUsage(t, r, raw, now.Add(-25*time.Hour), 200, 25)
	}
	list, err := r.GetApiKeys()
	if err != nil {
		t.Fatalf("GetApiKeys: %v", err)
	}
	batched, err := r.GetRollingTokenUsageForKeys(t.Context(), list)
	if err != nil {
		t.Fatalf("GetRollingTokenUsageForKeys: %v", err)
	}
	for _, k := range list {
		perKey, err := r.GetRollingTokenUsageByID(t.Context(), k.ID)
		if err != nil {
			t.Fatalf("GetRollingTokenUsageByID(%s): %v", k.ID, err)
		}
		if got := batched[k.ID]; got != perKey {
			t.Errorf("key %s: batched %d != per-key %d", k.ID, got, perKey)
		}
	}
	if got := batched["k24"]; got != 150 {
		t.Errorf("24h key = %d, want 150", got)
	}
	if got := batched["k7"]; got != 375 {
		t.Errorf("7d key = %d, want 375", got)
	}
	if got := batched["kall"]; got != 375 {
		t.Errorf("all-time key = %d, want 375", got)
	}
	if got := batched["knone"]; got != 0 {
		t.Errorf("unconfigured key = %d, want 0", got)
	}
}

// TestGetRollingTokenUsageForKeysQueryPlan proves the batched statement is
// answered through the ledger indexes rather than a scan.
func TestGetRollingTokenUsageForKeysQueryPlan(t *testing.T) {
	r := openEphemeralSchemaDB(t)
	if err := r.CreateApiKey("kp", "<redacted>", "plan key", ""); err != nil {
		t.Fatalf("CreateApiKey: %v", err)
	}
	rows, err := r.db.Query(`EXPLAIN QUERY PLAN `+rollingTokenUsageBatchQuery(1),
		"kp", "<redacted>", handlerutil.MaskAPIKey("<redacted>"), 0, "", 0)
	if err != nil {
		t.Fatalf("explain query plan: %v", err)
	}
	defer rows.Close()
	var plans []string
	for rows.Next() {
		var id, parent, notused int
		var detail string
		if err := rows.Scan(&id, &parent, &notused, &detail); err != nil {
			t.Fatalf("scan plan: %v", err)
		}
		plans = append(plans, detail)
	}
	if err := rows.Err(); err != nil {
		t.Fatalf("iterate plan: %v", err)
	}
	joined := strings.Join(plans, "\n")
	if strings.Contains(joined, "SCAN usageHistory") {
		t.Errorf("batched read scans usageHistory instead of using the indexes:\n%s", joined)
	}
	if !strings.Contains(joined, "idx_uh_apikey_tok") || !strings.Contains(joined, "idx_uh_clientkey_tok") {
		t.Errorf("batched read does not use both ledger indexes:\n%s\nplan:\n%s",
			rollingTokenUsageBatchQuery(1), joined)
	}
}

// TestRollingQuotaSchemaLevel proves a fresh database reads the rolling
// columns back through the key listing: the fifth schema level, the quota
// and the window round-tripping through GetApiKeys.
func TestRollingQuotaSchemaLevel(t *testing.T) {
	r := openEphemeralSchemaDB(t)
	if err := r.CreateApiKey("ksl", "<redacted>", "schema level", ""); err != nil {
		t.Fatalf("CreateApiKey: %v", err)
	}
	if err := r.SetApiKeyRollingQuota("ksl", 5000, quota.Window7d); err != nil {
		t.Fatalf("SetApiKeyRollingQuota: %v", err)
	}
	key, err := r.GetApiKeyByID("ksl")
	if err != nil {
		t.Fatalf("GetApiKeyByID: %v", err)
	}
	if key == nil || key.RollingTokenQuota == nil || *key.RollingTokenQuota != 5000 {
		t.Fatalf("rolling quota = %v, want 5000", key.RollingTokenQuota)
	}
	if key.RollingTokenQuotaWindow != quota.Window7d {
		t.Errorf("rolling window = %q, want %q", key.RollingTokenQuotaWindow, quota.Window7d)
	}
}
