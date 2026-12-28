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

// TestSetupServerRouter_AdminRoutesAreLive pins the Admin endpoints to the
// router the server actually mounts (SetupServerRouter), not the tests-only
// dashboard.RegisterRoutes table, and proves the two halves of the IP
// blocklist contract end to end: a blocked IP is refused with 403 on a
// public LLM endpoint before any provider call, while the dashboard login
// is never gated by the blocklist.
func TestSetupServerRouter_AdminRoutesAreLive(t *testing.T) {
	t.Setenv("JWT_SECRET", "admin-router-test-secret")
	database, cleanup := setupTestDB(t)
	defer cleanup()
	repo := db.NewRepo(database)

	if _, err := database.Exec(`CREATE TABLE IF NOT EXISTS ipBlacklist (
		ip TEXT PRIMARY KEY, reason TEXT NOT NULL DEFAULT '',
		createdAt TEXT NOT NULL, createdBy TEXT NOT NULL DEFAULT ''
	);`); err != nil {
		t.Fatalf("create ipBlacklist: %v", err)
	}

	r := chi.NewRouter()
	SetupServerRouter(r, repo, nil)

	token, err := auth.Sign("admin-router-test-secret", time.Now())
	if err != nil {
		t.Fatalf("sign session token: %v", err)
	}
	authed := func(method, path, body string) *httptest.ResponseRecorder {
		var req *http.Request
		if body != "" {
			req = httptest.NewRequest(method, path, strings.NewReader(body))
			req.Header.Set("Content-Type", "application/json")
		} else {
			req = httptest.NewRequest(method, path, nil)
		}
		req.AddCookie(&http.Cookie{Name: auth.CookieName, Value: token})
		rec := httptest.NewRecorder()
		r.ServeHTTP(rec, req)
		return rec
	}

	// Ranking answers before anything is blocked.
	rec := authed(http.MethodGet, "/api/admin/ip-ranking", "")
	if rec.Code != http.StatusOK {
		t.Fatalf("GET ip-ranking: status %d, body %s", rec.Code, rec.Body.String())
	}
	if strings.TrimSpace(rec.Body.String()) != "[]" {
		t.Errorf("GET ip-ranking body = %s, want an empty array", rec.Body.String())
	}

	// Block one IP through the Admin endpoint.
	rec = authed(http.MethodPost, "/api/admin/ip-blocklist", `{"ip":"203.0.113.7","reason":"test spam"}`)
	if rec.Code != http.StatusOK {
		t.Fatalf("POST block: status %d, body %s", rec.Code, rec.Body.String())
	}
	rec = authed(http.MethodGet, "/api/admin/ip-blocklist", "")
	if rec.Code != http.StatusOK || !strings.Contains(rec.Body.String(), "203.0.113.7") {
		t.Fatalf("GET blocklist: status %d, body %s", rec.Code, rec.Body.String())
	}

	// The blocked IP is refused on a public LLM endpoint — with no API key
	// at all, so the refusal comes from the guard, not from RequireApiKey.
	engineReq := httptest.NewRequest(http.MethodGet, "/v1/models", nil)
	engineReq.RemoteAddr = "203.0.113.7:1234"
	engineRec := httptest.NewRecorder()
	r.ServeHTTP(engineRec, engineReq)
	if engineRec.Code != http.StatusForbidden {
		t.Fatalf("blocked engine request: status %d, want 403", engineRec.Code)
	}
	if !strings.Contains(engineRec.Body.String(), "ip_blocked") {
		t.Fatalf("blocked engine body = %s, want ip_blocked code", engineRec.Body.String())
	}

	// An unblocked IP is NOT refused by the guard: it reaches RequireApiKey
	// and is refused there instead (401), proving the 403 above is the
	// blocklist and not a blanket engine failure.
	otherReq := httptest.NewRequest(http.MethodGet, "/v1/models", nil)
	otherReq.RemoteAddr = "198.51.100.9:1234"
	otherRec := httptest.NewRecorder()
	r.ServeHTTP(otherRec, otherReq)
	if otherRec.Code != http.StatusUnauthorized {
		t.Fatalf("unblocked engine request: status %d, want 401 from RequireApiKey", otherRec.Code)
	}

	// The dashboard login is never gated by the blocklist: the same blocked
	// IP still reaches the login handler, which answers with its own
	// password error instead of ip_blocked.
	loginReq := httptest.NewRequest(http.MethodPost, "/api/auth/login", strings.NewReader(`{"password":"wrong"}`))
	loginReq.Header.Set("Content-Type", "application/json")
	loginReq.RemoteAddr = "203.0.113.7:1234"
	loginRec := httptest.NewRecorder()
	r.ServeHTTP(loginRec, loginReq)
	if strings.Contains(loginRec.Body.String(), "ip_blocked") {
		t.Fatalf("login from blocked IP: body %s, must never contain ip_blocked", loginRec.Body.String())
	}
	if loginRec.Code == http.StatusForbidden {
		t.Fatalf("login from blocked IP: status 403, the login must never be blocked")
	}
}
