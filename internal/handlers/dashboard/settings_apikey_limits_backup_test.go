// 9RouterX — source port and modifications by https://github.com/yanstd888/ — https://t.me/aiclub_id
// ZRouterX — fork of 9RouterX by yanstd888 (https://github.com/yanstd888/9routerx), maintained by zaiyin (https://github.com/zaiyin/zrouterx)
package dashboard

import (
	"bytes"
	json "encoding/json/v2"
	"net/http"
	"net/http/httptest"
	"testing"

	"zrouterx/proxy/internal/auth"
	"zrouterx/proxy/internal/handlerutil"
	"zrouterx/proxy/internal/keikey"
)

// TestBackupPreservesApiKeyLimits proves a database backup carries every
// per-key governance column — the per-window rates and the two this change
// added — through export and import. A backup that dropped them would restore
// every key as unrestricted, silently opening the throttle the operator set.
func TestBackupPreservesApiKeyLimits(t *testing.T) {
	authTestEnv(t)
	repo, cleanup := setupSettingsTestDB(t)
	defer cleanup()

	if err := repo.CreateApiKey("bk1", "sk-backup-abcdefghijklmnop", "backup key", "m"); err != nil {
		t.Fatalf("CreateApiKey: %v", err)
	}
	if err := repo.SetApiKeyRateLimit("bk1", 120, 250000, 8, 0, 0); err != nil {
		t.Fatalf("SetApiKeyRateLimit: %v", err)
	}
	if err := repo.SetApiKeyBudget("bk1", 9000000, 45000); err != nil {
		t.Fatalf("SetApiKeyBudget: %v", err)
	}

	router := setupTestRouter(repo)

	// Export.
	req := httptest.NewRequest(http.MethodGet, "/api/settings/database", nil)
	req.Header.Set(cliTokenHeader, auth.CLIToken())
	rec := httptest.NewRecorder()
	router.ServeHTTP(rec, req)
	if rec.Code != http.StatusOK {
		t.Fatalf("export failed: %d %s", rec.Code, rec.Body.String())
	}
	exported := rec.Body.Bytes()

	// Wipe the key, then restore the backup.
	if _, err := repo.RawDB().Exec(`DELETE FROM apiKeys`); err != nil {
		t.Fatalf("wipe failed: %v", err)
	}
	req = httptest.NewRequest(http.MethodPost, "/api/settings/database", bytes.NewReader(exported))
	req.Header.Set(cliTokenHeader, auth.CLIToken())
	req.Header.Set("Content-Type", "application/json")
	rec = httptest.NewRecorder()
	router.ServeHTTP(rec, req)
	if rec.Code != http.StatusOK {
		t.Fatalf("import failed: %d %s", rec.Code, rec.Body.String())
	}

	restored, err := repo.GetApiKeyByID("bk1")
	if err != nil {
		t.Fatalf("GetApiKeyByID: %v", err)
	}
	if restored == nil {
		t.Fatal("key was not restored")
	}
	checks := map[string]struct {
		got  *int
		want int
	}{
		"rateLimitRPM":         {restored.RateLimitRPM, 120},
		"rateLimitTPM":         {restored.RateLimitTPM, 250000},
		"rateLimitConcurrency": {restored.RateLimitConcurrency, 8},
		"tokenQuota":           {restored.TokenQuota, 9000000},
		"queueTimeoutMs":       {restored.QueueTimeoutMs, 45000},
	}
	for name, c := range checks {
		if c.got == nil {
			t.Errorf("%s: nil after restore, want %d", name, c.want)
			continue
		}
		if *c.got != c.want {
			t.Errorf("%s = %d after restore, want %d", name, *c.got, c.want)
		}
	}
}

// TestBackupRoundTripsHashedKeyVerifier proves a hash-only row survives a
// backup/restore cycle with its verifier intact. Restoring the sentinel `key`
// alone would bring back a row that can neither authenticate nor be revealed.
func TestBackupRoundTripsHashedKeyVerifier(t *testing.T) {
	authTestEnv(t)
	repo, cleanup := setupSettingsTestDB(t)
	defer cleanup()

	const secret = "sk-backup-hashed-abcdefghijklmnop"
	verifier, err := keikey.Hash(secret)
	if err != nil {
		t.Fatalf("Hash: %v", err)
	}
	if err := repo.CreateHashedApiKey("bk3", verifier, keikey.LookupHash(secret), handlerutil.MaskAPIKey(secret), "hashed key", "m"); err != nil {
		t.Fatalf("CreateHashedApiKey: %v", err)
	}

	router := setupTestRouter(repo)
	req := httptest.NewRequest(http.MethodGet, "/api/settings/database", nil)
	req.Header.Set(cliTokenHeader, auth.CLIToken())
	rec := httptest.NewRecorder()
	router.ServeHTTP(rec, req)
	if rec.Code != http.StatusOK {
		t.Fatalf("export failed: %d %s", rec.Code, rec.Body.String())
	}
	exported := rec.Body.Bytes()

	if _, err := repo.RawDB().Exec(`DELETE FROM apiKeys`); err != nil {
		t.Fatalf("wipe failed: %v", err)
	}
	req = httptest.NewRequest(http.MethodPost, "/api/settings/database", bytes.NewReader(exported))
	req.Header.Set(cliTokenHeader, auth.CLIToken())
	req.Header.Set("Content-Type", "application/json")
	rec = httptest.NewRecorder()
	router.ServeHTTP(rec, req)
	if rec.Code != http.StatusOK {
		t.Fatalf("import failed: %d %s", rec.Code, rec.Body.String())
	}

	restored, err := repo.FindApiKeyByLookup(keikey.LookupHash(secret))
	if err != nil || restored == nil {
		t.Fatalf("restored key not resolvable by lookup: %+v, %v", restored, err)
	}
	if restored.ID != "bk3" {
		t.Fatalf("restored row id = %q, want bk3", restored.ID)
	}
	if restored.KeyHash == nil || !keikey.Verify(secret, *restored.KeyHash) {
		t.Fatal("restored verifier does not accept the original secret")
	}
	if restored.KeyDisplay == nil || *restored.KeyDisplay != handlerutil.MaskAPIKey(secret) {
		t.Fatalf("restored keyDisplay = %v", restored.KeyDisplay)
	}
}

// TestBackupExportIncludesApiKeyLimitKeys guards the export shape directly: the
// columns must be present in each exported apiKeys row, not merely derivable.
func TestBackupExportIncludesApiKeyLimitKeys(t *testing.T) {
	authTestEnv(t)
	repo, cleanup := setupSettingsTestDB(t)
	defer cleanup()

	if err := repo.CreateApiKey("bk2", "sk-export-abcdefghijklmnop", "export key", "m"); err != nil {
		t.Fatalf("CreateApiKey: %v", err)
	}
	if err := repo.SetApiKeyBudget("bk2", 777, 1234); err != nil {
		t.Fatalf("SetApiKeyBudget: %v", err)
	}

	router := setupTestRouter(repo)
	req := httptest.NewRequest(http.MethodGet, "/api/settings/database", nil)
	req.Header.Set(cliTokenHeader, auth.CLIToken())
	rec := httptest.NewRecorder()
	router.ServeHTTP(rec, req)
	if rec.Code != http.StatusOK {
		t.Fatalf("export failed: %d %s", rec.Code, rec.Body.String())
	}

	var payload map[string]any
	if err := json.Unmarshal(rec.Body.Bytes(), &payload); err != nil {
		t.Fatalf("unmarshal export: %v", err)
	}
	rows, _ := payload["apiKeys"].([]any)
	if len(rows) != 1 {
		t.Fatalf("exported %d api keys, want 1", len(rows))
	}
	row, _ := rows[0].(map[string]any)
	for _, key := range []string{"tokenQuota", "queueTimeoutMs", "rateLimitRPM", "rateLimitTPM", "rateLimitConcurrency"} {
		if _, ok := row[key]; !ok {
			t.Errorf("exported api key is missing %q", key)
		}
	}
}

// TestBackupPreservesApiKeyPeriodBudget proves the F-2 budget columns survive a
// backup round-trip. Without them in the export/import column lists, a restore
// would bring every key back with its ceiling silently cleared — the same
// "disaster recovery opens the throttle" failure the rate-limit columns above
// were guarded against.
func TestBackupPreservesApiKeyPeriodBudget(t *testing.T) {
	authTestEnv(t)
	repo, cleanup := setupSettingsTestDB(t)
	defer cleanup()
	if err := repo.CreateApiKey("bk3", "sk-budget-backup-abcdefgh", "budget backup key", "m"); err != nil {
		t.Fatalf("CreateApiKey: %v", err)
	}
	if err := repo.SetApiKeyPeriodBudget("bk3", 5_000_000, 1_000_000, "weekly", 75, true); err != nil {
		t.Fatalf("SetApiKeyPeriodBudget: %v", err)
	}
	router := setupTestRouter(repo)
	// Export.
	req := httptest.NewRequest(http.MethodGet, "/api/settings/database", nil)
	req.Header.Set(cliTokenHeader, auth.CLIToken())
	rec := httptest.NewRecorder()
	router.ServeHTTP(rec, req)
	if rec.Code != http.StatusOK {
		t.Fatalf("export failed: %d %s", rec.Code, rec.Body.String())
	}
	exported := rec.Body.Bytes()
	// The columns must be present in the payload, not merely derivable.
	var payload map[string]any
	if err := json.Unmarshal(exported, &payload); err != nil {
		t.Fatalf("unmarshal export: %v", err)
	}
	rows, _ := payload["apiKeys"].([]any)
	if len(rows) != 1 {
		t.Fatalf("exported %d api keys, want 1", len(rows))
	}
	row, _ := rows[0].(map[string]any)
	for _, key := range []string{"limitMicros", "limitTokens", "budgetPeriod", "alertPct", "hardCutoff"} {
		if _, ok := row[key]; !ok {
			t.Errorf("exported api key is missing %q", key)
		}
	}
	// Wipe, then restore.
	if _, err := repo.RawDB().Exec(`DELETE FROM apiKeys`); err != nil {
		t.Fatalf("wipe failed: %v", err)
	}
	req = httptest.NewRequest(http.MethodPost, "/api/settings/database", bytes.NewReader(exported))
	req.Header.Set(cliTokenHeader, auth.CLIToken())
	req.Header.Set("Content-Type", "application/json")
	rec = httptest.NewRecorder()
	router.ServeHTTP(rec, req)
	if rec.Code != http.StatusOK {
		t.Fatalf("import failed: %d %s", rec.Code, rec.Body.String())
	}
	restored, err := repo.GetApiKeyByID("bk3")
	if err != nil || restored == nil {
		t.Fatalf("GetApiKeyByID after restore: %v", err)
	}
	if restored.LimitMicros != 5_000_000 || restored.LimitTokens != 1_000_000 {
		t.Errorf("restored limits = %d/%d, want 5000000/1000000", restored.LimitMicros, restored.LimitTokens)
	}
	if restored.BudgetPeriod != "weekly" || restored.AlertPct != 75 || !restored.HardCutoff {
		t.Errorf("restored budget = %q/%d/%v, want weekly/75/true",
			restored.BudgetPeriod, restored.AlertPct, restored.HardCutoff)
	}
}

// TestBackupPreservesApiKeyLimitKind proves the serenhope per-key governance
// columns survive a backup round-trip: the budget kind plus the three caps
// it selects between. Without them in the export/import column lists, a
// restore would bring a requests-measured key back as "not chosen" with its
// request cap silently cleared — disaster recovery handing the key a fresh
// budget it had already spent.
func TestBackupPreservesApiKeyLimitKind(t *testing.T) {
	authTestEnv(t)
	repo, cleanup := setupSettingsTestDB(t)
	defer cleanup()
	if err := repo.CreateApiKey("bk4", "<redacted>", "limit kind backup key", "m"); err != nil {
		t.Fatalf("CreateApiKey: %v", err)
	}
	if err := repo.SetApiKeyDailyCostLimit("bk4", 5.50); err != nil {
		t.Fatalf("SetApiKeyDailyCostLimit: %v", err)
	}
	if err := repo.SetApiKeyRequestLimit("bk4", 500, 1440); err != nil {
		t.Fatalf("SetApiKeyRequestLimit: %v", err)
	}
	if err := repo.SetApiKeyLimitKind("bk4", "requests"); err != nil {
		t.Fatalf("SetApiKeyLimitKind: %v", err)
	}
	if err := repo.SetApiKeyBudget("bk4", 9000000, 45000); err != nil {
		t.Fatalf("SetApiKeyBudget: %v", err)
	}

	router := setupTestRouter(repo)
	// Export.
	req := httptest.NewRequest(http.MethodGet, "/api/settings/database", nil)
	req.Header.Set(cliTokenHeader, auth.CLIToken())
	rec := httptest.NewRecorder()
	router.ServeHTTP(rec, req)
	if rec.Code != http.StatusOK {
		t.Fatalf("export failed: %d %s", rec.Code, rec.Body.String())
	}
	exported := rec.Body.Bytes()
	// The columns must be present in the payload, not merely derivable.
	var payload map[string]any
	if err := json.Unmarshal(exported, &payload); err != nil {
		t.Fatalf("unmarshal export: %v", err)
	}
	rows, _ := payload["apiKeys"].([]any)
	if len(rows) != 1 {
		t.Fatalf("exported %d api keys, want 1", len(rows))
	}
	row, _ := rows[0].(map[string]any)
	for _, key := range []string{"dailyCostLimit", "costSpent", "costDay", "requestLimit",
		"usedRequests", "requestResetInterval", "requestResetAt", "limitKind"} {
		if _, ok := row[key]; !ok {
			t.Errorf("exported api key is missing %q", key)
		}
	}
	// Wipe, then restore.
	if _, err := repo.RawDB().Exec(`DELETE FROM apiKeys`); err != nil {
		t.Fatalf("wipe failed: %v", err)
	}
	req = httptest.NewRequest(http.MethodPost, "/api/settings/database", bytes.NewReader(exported))
	req.Header.Set(cliTokenHeader, auth.CLIToken())
	req.Header.Set("Content-Type", "application/json")
	rec = httptest.NewRecorder()
	router.ServeHTTP(rec, req)
	if rec.Code != http.StatusOK {
		t.Fatalf("import failed: %d %s", rec.Code, rec.Body.String())
	}
	restored, err := repo.GetApiKeyByID("bk4")
	if err != nil || restored == nil {
		t.Fatalf("GetApiKeyByID after restore: %v", err)
	}
	if restored.LimitKind != "requests" {
		t.Errorf("restored LimitKind = %q, want requests", restored.LimitKind)
	}
	if restored.DailyCostLimit != 5.50 {
		t.Errorf("restored DailyCostLimit = %v, want 5.5", restored.DailyCostLimit)
	}
	if restored.RequestLimit != 500 || restored.RequestResetInterval != 1440 {
		t.Errorf("restored RequestLimit/RequestResetInterval = %d/%d, want 500/1440",
			restored.RequestLimit, restored.RequestResetInterval)
	}
	if restored.TokenQuota == nil || *restored.TokenQuota != 9000000 {
		t.Errorf("restored TokenQuota = %v, want 9000000", restored.TokenQuota)
	}
}
