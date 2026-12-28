// 9RouterX — ported & modified by https://github.com/yanstd888/ — https://t.me/aiclub_id
// ZRouterX — fork of 9RouterX by yanstd888 (https://github.com/yanstd888/9routerx), maintained by zaiyin (https://github.com/zaiyin/zrouterx)
package handlers

import (
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"zrouterx/proxy/internal/auth"
	"zrouterx/proxy/internal/db"

	"github.com/go-chi/chi/v5"
)

// TestSetupServerRouter_TokenQuotaUsageRouteIsLive pins the rolling token
// quota usage endpoint to the router the server actually mounts
// (SetupServerRouter), not the tests-only dashboard.RegisterRoutes table.
//
// A route registered in the dashboard table alone 404s on the real server
// while every dashboard package test passes — the N14 trap the
// pool-bindings guard was written for. This test is the production-side
// guard for the same failure shape.
func TestSetupServerRouter_TokenQuotaUsageRouteIsLive(t *testing.T) {
	t.Setenv("JWT_SECRET", "token-quota-usage-router-test-secret")
	database, cleanup := setupTestDB(t)
	defer cleanup()
	repo := db.NewRepo(database)

	const rawKey = "sk-test-live-00000000000001"
	if err := repo.CreateApiKey("key-live", rawKey, "Live", "m"); err != nil {
		t.Fatalf("CreateApiKey: %v", err)
	}
	if err := repo.SetApiKeyRollingQuota("key-live", 1000, "24h"); err != nil {
		t.Fatalf("SetApiKeyRollingQuota: %v", err)
	}
	if err := repo.InsertUsageHistory("openai", "gpt-4o", "c1",
		rawKey, "/v1/chat/completions",
		700, 400, 0, "success", 1100, "{}", "{}"); err != nil {
		t.Fatalf("InsertUsageHistory: %v", err)
	}

	r := chi.NewRouter()
	SetupServerRouter(r, repo, nil)

	token, err := auth.Sign("token-quota-usage-router-test-secret", time.Now())
	if err != nil {
		t.Fatalf("sign session token: %v", err)
	}
	req := httptest.NewRequest(http.MethodGet, "/api/keys/key-live/token-quota-usage", nil)
	req.AddCookie(&http.Cookie{Name: auth.CookieName, Value: token})
	rec := httptest.NewRecorder()
	r.ServeHTTP(rec, req)
	if rec.Code != http.StatusOK {
		t.Fatalf("GET token-quota-usage: status %d, body %s", rec.Code, rec.Body.String())
	}
	if strings.Contains(rec.Body.String(), "404 page not found") {
		t.Errorf("GET token-quota-usage fell through to chi's not-found handler")
	}
	if !strings.Contains(rec.Body.String(), `"usage":1100`) {
		t.Errorf("GET token-quota-usage body does not report usage 1100: %s", rec.Body.String())
	}
}
