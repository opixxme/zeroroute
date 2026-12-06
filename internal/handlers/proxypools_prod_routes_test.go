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

// TestSetupServerRouter_ProxyPoolBindingsRoutesAreLive pins the pool-bindings
// endpoints to the router the server actually mounts (SetupServerRouter), not
// the tests-only dashboard.RegisterRoutes table.
//
// The bindings pair was registered in the dashboard table only, so the live
// gateway answered chi's "404 page not found" while every dashboard package
// test passed — the same failure shape as the jailbreak excludes/import pair
// this pattern was written for. This test is the production-side guard.
func TestSetupServerRouter_ProxyPoolBindingsRoutesAreLive(t *testing.T) {
	t.Setenv("JWT_SECRET", "proxypool-bindings-router-test-secret")
	database, cleanup := setupTestDB(t)
	defer cleanup()
	repo := db.NewRepo(database)

	if _, err := database.Exec(`CREATE TABLE IF NOT EXISTS proxyPools (
		id TEXT PRIMARY KEY,
		isActive INTEGER DEFAULT 1,
		testStatus TEXT,
		data TEXT NOT NULL,
		createdAt TEXT NOT NULL,
		updatedAt TEXT NOT NULL
	);`); err != nil {
		t.Fatalf("create proxyPools: %v", err)
	}

	pool, err := repo.InsertProxyPool(db.ProxyPoolData{
		Name: "bindings-guard", ProxyURL: "http://127.0.0.1:19001", Type: "http",
	})
	if err != nil {
		t.Fatalf("insert pool: %v", err)
	}
	poolID, _ := pool["id"].(string)
	if poolID == "" {
		t.Fatalf("inserted pool has no id: %v", pool)
	}

	r := chi.NewRouter()
	SetupServerRouter(r, repo, nil)

	token, err := auth.Sign("proxypool-bindings-router-test-secret", time.Now())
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

	rec := authed(http.MethodGet, "/api/proxy-pools/"+poolID+"/bindings", "")
	if rec.Code != http.StatusOK {
		t.Fatalf("GET bindings: status %d, body %s", rec.Code, rec.Body.String())
	}
	if !strings.Contains(rec.Body.String(), poolID) {
		t.Errorf("GET bindings body does not mention pool %s: %s", poolID, rec.Body.String())
	}

	rec = authed(http.MethodPost, "/api/proxy-pools/"+poolID+"/unbind", "{}")
	if rec.Code != http.StatusOK {
		t.Fatalf("POST unbind: status %d, body %s", rec.Code, rec.Body.String())
	}
	if strings.Contains(rec.Body.String(), "404 page not found") {
		t.Errorf("POST unbind fell through to chi's not-found handler")
	}
}
