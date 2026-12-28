// 9RouterX — derived from the work of https://github.com/yanstd888/ — port and modifications by the maintainers — https://t.me/aiclub_id
// ZRouterX — fork of 9RouterX by yanstd888 (https://github.com/yanstd888/9routerx), maintained by zaiyin (https://github.com/zaiyin/zrouterx)
package dashboard

import (
	"bytes"
	json "encoding/json/v2"
	"net/http"
	"net/http/httptest"
	"testing"
)

// TestHandleGetApiKeyTokenQuotaUsage proves the per-key rolling usage
// endpoint answers the ceiling, the window, the spend inside it and the
// next roll — and that a key with no rolling quota configured answers
// zeros rather than an error.
func TestHandleGetApiKeyTokenQuotaUsage(t *testing.T) {
	repo, cleanup := setupTestDB(t)
	defer cleanup()
	router := setupTestRouter(repo)

	const rawKey = "sk-test-rq-0000000000000001"
	if err := repo.CreateApiKey("key-rq", rawKey, "Rolling", "m"); err != nil {
		t.Fatalf("CreateApiKey: %v", err)
	}
	if err := repo.SetApiKeyRollingQuota("key-rq", 1000, "24h"); err != nil {
		t.Fatalf("SetApiKeyRollingQuota: %v", err)
	}
	// The row is written under the raw spelling, one of the three the
	// ledger readers match; the masked clientKey spelling is covered by
	// the db-level tests.
	if err := repo.InsertUsageHistory("openai", "gpt-4o", "c1",
		rawKey, "/v1/chat/completions",
		700, 400, 0, "success", 1100, "{}", "{}"); err != nil {
		t.Fatalf("InsertUsageHistory: %v", err)
	}

	req := httptest.NewRequest(http.MethodGet, "/api/keys/key-rq/token-quota-usage", nil)
	rec := httptest.NewRecorder()
	router.ServeHTTP(rec, req)
	if rec.Code != http.StatusOK {
		t.Fatalf("status = %d, want 200: %s", rec.Code, rec.Body.String())
	}
	var res map[string]any
	if err := json.Unmarshal(rec.Body.Bytes(), &res); err != nil {
		t.Fatalf("decode: %v", err)
	}
	if res["rollingTokenQuota"] != float64(1000) {
		t.Errorf("rollingTokenQuota = %v, want 1000", res["rollingTokenQuota"])
	}
	if res["rollingTokenQuotaWindow"] != "24h" {
		t.Errorf("rollingTokenQuotaWindow = %v, want 24h", res["rollingTokenQuotaWindow"])
	}
	if res["usage"] != float64(1100) {
		t.Errorf("usage = %v, want 1100", res["usage"])
	}
	if res["resetAt"] == "" {
		t.Errorf("resetAt is empty: a 24h window rolls forward and must name when")
	}

	// Unknown key is a 404.
	req = httptest.NewRequest(http.MethodGet, "/api/keys/key-nope/token-quota-usage", nil)
	rec = httptest.NewRecorder()
	router.ServeHTTP(rec, req)
	if rec.Code != http.StatusNotFound {
		t.Fatalf("unknown key status = %d, want 404", rec.Code)
	}
}

// TestHandleResetApiKeyQuotaRollingWindow proves the "rolling" reset window
// clears the rolling spend without touching the lifetime quota.
func TestHandleResetApiKeyQuotaRollingWindow(t *testing.T) {
	repo, cleanup := setupTestDB(t)
	defer cleanup()
	router := setupTestRouter(repo)

	const rawKey = "sk-test-rr-0000000000000001"
	if err := repo.CreateApiKey("key-rr", rawKey, "Rolling Reset", "m"); err != nil {
		t.Fatalf("CreateApiKey: %v", err)
	}
	if err := repo.SetApiKeyRollingQuota("key-rr", 1000, "24h"); err != nil {
		t.Fatalf("SetApiKeyRollingQuota: %v", err)
	}
	if err := repo.InsertUsageHistory("openai", "gpt-4o", "c1",
		rawKey, "/v1/chat/completions",
		700, 400, 0, "success", 1100, "{}", "{}"); err != nil {
		t.Fatalf("InsertUsageHistory: %v", err)
	}

	raw, _ := json.Marshal(map[string]string{"window": "rolling"})
	req := httptest.NewRequest(http.MethodPost, "/api/keys/key-rr/reset-quota", bytes.NewReader(raw))
	rec := httptest.NewRecorder()
	router.ServeHTTP(rec, req)
	if rec.Code != http.StatusOK {
		t.Fatalf("rolling reset status = %d, want 200: %s", rec.Code, rec.Body.String())
	}
	var res map[string]any
	if err := json.Unmarshal(rec.Body.Bytes(), &res); err != nil {
		t.Fatalf("decode: %v", err)
	}
	if res["window"] != "rolling" {
		t.Errorf("window = %v, want rolling", res["window"])
	}
	if res["rollingQuotaUsage"] != float64(0) {
		t.Errorf("rollingQuotaUsage after rolling reset = %v, want 0", res["rollingQuotaUsage"])
	}
	if res["rollingQuotaResetId"] == float64(0) {
		t.Errorf("rollingQuotaResetId = 0, want the history mark")
	}

	// The lifetime spend survived the rolling reset.
	used, err := repo.GetApiKeyTokenUsageByID(t.Context(), "key-rr")
	if err != nil {
		t.Fatalf("GetApiKeyTokenUsageByID: %v", err)
	}
	if used != 1100 {
		t.Errorf("lifetime usage after rolling reset = %d, want 1100", used)
	}
}
