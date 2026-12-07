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

// TestSetupServerRouter_MonitoringRouteIsLive pins the Monitoring endpoint to
// the router the server actually mounts (SetupServerRouter), not the
// tests-only dashboard.RegisterRoutes table.
//
// A route registered in the dashboard table only 404s on the real server
// while every dashboard package test passes (the pool-bindings pair proved
// it). This test is the production-side guard.
func TestSetupServerRouter_MonitoringRouteIsLive(t *testing.T) {
	t.Setenv("JWT_SECRET", "monitoring-router-test-secret")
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

	r := chi.NewRouter()
	SetupServerRouter(r, repo, nil)

	token, err := auth.Sign("monitoring-router-test-secret", time.Now())
	if err != nil {
		t.Fatalf("sign session token: %v", err)
	}
	req := httptest.NewRequest(http.MethodGet, "/api/monitoring?period=7d", nil)
	req.AddCookie(&http.Cookie{Name: auth.CookieName, Value: token})
	rec := httptest.NewRecorder()
	r.ServeHTTP(rec, req)
	if rec.Code != http.StatusOK {
		t.Fatalf("GET /api/monitoring: status %d, body %s", rec.Code, rec.Body.String())
	}
	if !strings.Contains(rec.Body.String(), `"period":"7d"`) {
		t.Errorf("GET /api/monitoring body = %s, want period 7d echoed", rec.Body.String())
	}
	if !strings.Contains(rec.Body.String(), `"counts"`) {
		t.Errorf("GET /api/monitoring body = %s, want a counts object", rec.Body.String())
	}
}
