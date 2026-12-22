// 9RouterX — source port and modifications by https://github.com/yanstd888/ — https://t.me/aiclub_id
// ZRouterX — fork of 9RouterX by yanstd888 (https://github.com/yanstd888/9routerx), maintained by zaiyin (https://github.com/zaiyin/zrouterx)
package handlers

import (
	"bytes"
	"database/sql"
	json "encoding/json/v2"
	"io"
	"net/http"
	"net/http/httptest"
	"os"
	"strings"
	"testing"
	"time"

	"github.com/go-chi/chi/v5"

	"zrouterx/proxy/internal/auth"
	"zrouterx/proxy/internal/db"
	"zrouterx/proxy/internal/dbtest"
	"zrouterx/proxy/web"
)

func setupTestDB(t *testing.T) (*sql.DB, func()) {
	tmpFile, err := os.CreateTemp("", "test_router_*.sqlite")
	if err != nil {
		t.Fatalf("failed to create temp file: %v", err)
	}
	tmpFile.Close()

	database, err := db.OpenDatabase(tmpFile.Name())
	if err != nil {
		os.Remove(tmpFile.Name())
		t.Fatalf("OpenDatabase failed: %v", err)
	}
	if err := dbtest.CreateTables(database); err != nil {
		database.Close()
		os.Remove(tmpFile.Name())
		t.Fatalf("CreateTables failed: %v", err)
	}

	cleanup := func() {
		database.Close()
		os.Remove(tmpFile.Name())
	}
	return database, cleanup
}

func TestSetupRoutes(t *testing.T) {
	database, cleanup := setupTestDB(t)
	defer cleanup()

	repo := db.NewRepo(database)
	r := chi.NewRouter()
	SetupRoutes(r, repo, nil)

	req := httptest.NewRequest("POST", "/chat/completions", nil)
	w := httptest.NewRecorder()
	r.ServeHTTP(w, req)
	if w.Code == http.StatusMethodNotAllowed || w.Code == http.StatusNotFound {
		t.Errorf("expected /chat/completions route to be registered, got status %d", w.Code)
	}
}
func TestSetupRoutes_OAuthEndpointsMounted(t *testing.T) {
	database, cleanup := setupTestDB(t)
	defer cleanup()

	repo := db.NewRepo(database)
	r := chi.NewRouter()
	SetupServerRouter(r, repo, nil)

	endpoints := []struct {
		method string
		path   string
	}{
		{"POST", "/api/oauth/freebuff/initiate"},
		{"POST", "/api/oauth/freebuff/poll"},
		{"GET", "/api/oauth/freebuff/session"},
		{"POST", "/api/oauth/freebuff/session/switch"},
		{"GET", "/api/oauth/antigravity/authorize"},
		{"POST", "/api/oauth/antigravity/exchange"},
	}

	for _, ep := range endpoints {
		req := httptest.NewRequest(ep.method, ep.path, nil)
		w := httptest.NewRecorder()
		r.ServeHTTP(w, req)
		if w.Code == http.StatusNotFound {
			t.Errorf("expected %s %s route to be registered, got 404", ep.method, ep.path)
		}
	}
}

func TestSetupServerRouter_PprofUnauthenticated(t *testing.T) {
	t.Setenv("PPROF_ENABLED", "true")
	database, cleanup := setupTestDB(t)
	defer cleanup()

	repo := db.NewRepo(database)
	r := chi.NewRouter()
	SetupServerRouter(r, repo, nil)

	paths := []string{
		"/debug/pprof/",
		"/debug/pprof/cmdline",
		"/debug/pprof/profile",
		"/debug/pprof/symbol",
		"/debug/pprof/trace",
		"/debug/pprof/heap",
		"/debug/pprof/goroutine",
	}

	// 1. Anonymous request must be rejected with 401 Unauthorized (issue #126)
	for _, path := range paths {
		req := httptest.NewRequest("GET", path, nil)
		w := httptest.NewRecorder()
		r.ServeHTTP(w, req)
		if w.Code != http.StatusUnauthorized {
			t.Errorf("expected anonymous %s to return 401 Unauthorized when PPROF_ENABLED=true, got %d", path, w.Code)
		}
	}

	// 2. Client API key must also be rejected with 401 Unauthorized (RequireAdminAuth rejects API keys)
	for _, path := range paths {
		req := httptest.NewRequest("GET", path, nil)
		req.Header.Set("Authorization", "Bearer sk-test-client-key")
		w := httptest.NewRecorder()
		r.ServeHTTP(w, req)
		if w.Code != http.StatusUnauthorized {
			t.Errorf("expected client API key on %s to return 401 Unauthorized, got %d", path, w.Code)
		}
	}
}

func TestSetupServerRouter_PprofAuthenticated(t *testing.T) {
	t.Setenv("PPROF_ENABLED", "true")
	t.Setenv("JWT_SECRET", "router-test-secret")
	database, cleanup := setupTestDB(t)
	defer cleanup()

	repo := db.NewRepo(database)
	r := chi.NewRouter()
	SetupServerRouter(r, repo, nil)

	token, err := auth.Sign("router-test-secret", time.Now())
	if err != nil {
		t.Fatalf("sign session token: %v", err)
	}

	paths := []string{"/debug/pprof/", "/debug/pprof/heap", "/debug/pprof/goroutine"}

	// 1. Valid admin session cookie -> 200 OK
	for _, path := range paths {
		req := httptest.NewRequest("GET", path, nil)
		req.AddCookie(&http.Cookie{Name: auth.CookieName, Value: token})
		w := httptest.NewRecorder()
		r.ServeHTTP(w, req)
		if w.Code != http.StatusOK {
			t.Errorf("expected admin session cookie on %s to return 200 OK, got %d", path, w.Code)
		}
	}

	// 2. Valid CLI token -> 200 OK
	for _, path := range paths {
		req := httptest.NewRequest("GET", path, nil)
		req.Header.Set(auth.CLITokenHeader, auth.CLIToken())
		w := httptest.NewRecorder()
		r.ServeHTTP(w, req)
		if w.Code != http.StatusOK {
			t.Errorf("expected CLI token on %s to return 200 OK, got %d", path, w.Code)
		}
	}
}

func TestSetupServerRouter_MetricsHasBootstrapGauges(t *testing.T) {
	t.Setenv("JWT_SECRET", "router-test-secret")
	database, cleanup := setupTestDB(t)
	defer cleanup()
	r := chi.NewRouter()
	SetupServerRouter(r, db.NewRepo(database), nil)
	token, err := auth.Sign("router-test-secret", time.Now())
	if err != nil {
		t.Fatalf("sign session token: %v", err)
	}
	req := httptest.NewRequest(http.MethodGet, "/api/metrics", nil)
	req.AddCookie(&http.Cookie{Name: auth.CookieName, Value: token})
	w := httptest.NewRecorder()
	r.ServeHTTP(w, req)
	if w.Code != http.StatusOK {
		t.Fatalf("GET /api/metrics = %d: %s", w.Code, w.Body)
	}
	for _, want := range []string{"routerx_uptime_seconds", `routerx_build_info{version="`} {
		if !strings.Contains(w.Body.String(), want) {
			t.Errorf("metrics response missing %q: %s", want, w.Body)
		}
	}
}

func TestSetupServerRouter_PprofDisabledByDefault(t *testing.T) {
	t.Setenv("PPROF_ENABLED", "false")
	t.Setenv("JWT_SECRET", "router-test-secret")
	database, cleanup := setupTestDB(t)
	defer cleanup()

	repo := db.NewRepo(database)
	r := chi.NewRouter()
	SetupServerRouter(r, repo, nil)

	token, err := auth.Sign("router-test-secret", time.Now())
	if err != nil {
		t.Fatalf("sign session token: %v", err)
	}

	for _, path := range []string{"/debug/pprof/", "/debug/pprof/cmdline", "/debug/pprof/profile"} {
		// Anonymous request -> 404
		req := httptest.NewRequest("GET", path, nil)
		w := httptest.NewRecorder()
		r.ServeHTTP(w, req)
		if w.Code != http.StatusNotFound {
			t.Errorf("expected anonymous %s to return 404 Not Found by default, got %d", path, w.Code)
		}

		// Authenticated request -> 404 (not mounted at all)
		authReq := httptest.NewRequest("GET", path, nil)
		authReq.AddCookie(&http.Cookie{Name: auth.CookieName, Value: token})
		authW := httptest.NewRecorder()
		r.ServeHTTP(authW, authReq)
		if authW.Code != http.StatusNotFound {
			t.Errorf("expected authenticated %s to return 404 Not Found by default, got %d", path, authW.Code)
		}
	}
}
func TestSetupServerRouter_VersionPublic(t *testing.T) {
	database, cleanup := setupTestDB(t)
	defer cleanup()

	repo := db.NewRepo(database)
	r := chi.NewRouter()
	SetupServerRouter(r, repo, nil)

	// Sidebar polls /api/version on every dashboard page including /login,
	// before any session or API key exists (upstream PUBLIC_API_PATHS).
	for _, path := range []string{"/version", "/api/version", "/api/version/status", "/api/version/check"} {
		req := httptest.NewRequest("GET", path, nil)
		w := httptest.NewRecorder()
		r.ServeHTTP(w, req)
		if w.Code == http.StatusUnauthorized || w.Code == http.StatusNotFound {
			t.Errorf("expected %s to be public, got %d", path, w.Code)
		}
	}
}

func TestSetupServerRouter_SPARoutes(t *testing.T) {
	database, cleanup := setupTestDB(t)
	defer cleanup()

	repo := db.NewRepo(database)
	r := chi.NewRouter()
	SetupServerRouter(r, repo, nil)

	// Unauthenticated with no settings row: login is required, so /dashboard
	// pages redirect to /login (upstream dashboardGuard) while the other SPA
	// aliases still serve the shell (the SPA shows the login screen itself).
	guardedPaths := []string{
		"/dashboard",
		"/dashboard/combos",
		"/dashboard/providers",
		"/dashboard/terminal",
		"/dashboard/usage",
		"/dashboard/quota",
	}
	for _, p := range guardedPaths {
		req := httptest.NewRequest("GET", p, nil)
		w := httptest.NewRecorder()
		r.ServeHTTP(w, req)
		if w.Code != http.StatusFound {
			t.Errorf("expected GET %s to redirect to /login, got %d", p, w.Code)
		}
		if loc := w.Header().Get("Location"); loc != "/login" {
			t.Errorf("expected GET %s Location /login, got %q", p, loc)
		}
	}

	spaPaths := []string{
		"/login",
		"/connections",
		"/combos",
		"/analytics",
		"/terminal",
		"/keys",
		"/settings",
		"/providers",
		"/usage",
		"/quota",
	}
	for _, p := range spaPaths {
		req := httptest.NewRequest("GET", p, nil)
		w := httptest.NewRecorder()
		r.ServeHTTP(w, req)
		if w.Code != http.StatusOK {
			t.Errorf("expected GET %s to return 200, got %d (Location: %s): %s", p, w.Code, w.Header().Get("Location"), w.Body.String())
		}
	}

	// Ensure static assets work
	reqAsset := httptest.NewRequest("GET", "/providers/anthropic.png", nil)
	wAsset := httptest.NewRecorder()
	r.ServeHTTP(wAsset, reqAsset)
	if wAsset.Code != http.StatusOK {
		t.Errorf("expected GET /providers/anthropic.png to return 200, got %d", wAsset.Code)
	}

	// PWA shell files referenced by index.html must be served at root. The
	// duplicate manifest.json was removed (A8) — only the .webmanifest that
	// index.html links is asserted here.
	for _, p := range []string{"/sw.js", "/manifest.webmanifest"} {
		req := httptest.NewRequest("GET", p, nil)
		w := httptest.NewRecorder()
		r.ServeHTTP(w, req)
		if w.Code != http.StatusOK {
			t.Errorf("expected GET %s to return 200, got %d", p, w.Code)
		}
	}

	// The login logo must be public and serve the embedded SVG, not the SPA shell.
	logoSVG, err := web.DistFS.ReadFile("dist/logo-zrouterx.svg")
	if err != nil {
		t.Fatalf("read embedded login logo: %v", err)
	}
	reqLogo := httptest.NewRequest("GET", "/logo-zrouterx.svg", nil)
	wLogo := httptest.NewRecorder()
	r.ServeHTTP(wLogo, reqLogo)
	if wLogo.Code != http.StatusOK {
		t.Errorf("expected anonymous GET /logo-zrouterx.svg to return 200, got %d", wLogo.Code)
	}
	if contentType := wLogo.Header().Get("Content-Type"); contentType != "image/svg+xml" {
		t.Errorf("expected login logo Content-Type image/svg+xml, got %q", contentType)
	}
	if !bytes.Equal(wLogo.Body.Bytes(), logoSVG) || !bytes.Contains(logoSVG, []byte("<svg")) {
		t.Errorf("expected login logo body to match the embedded SVG")
	}
	// Every icon linked by the ZeroRoute PWA manifest must be served from the embedded bundle.
	for _, name := range []string{"logo-zeroroute-16.png", "logo-zeroroute-32.png", "logo-zeroroute-180.png", "logo-zeroroute-192.png", "logo-zeroroute-512.png"} {
		logo, err := web.DistFS.ReadFile("dist/" + name)
		if err != nil {
			t.Fatalf("read embedded %s: %v", name, err)
		}
		req := httptest.NewRequest("GET", "/"+name, nil)
		w := httptest.NewRecorder()
		r.ServeHTTP(w, req)
		if w.Code != http.StatusOK {
			t.Errorf("expected anonymous GET /%s to return 200, got %d", name, w.Code)
		}
		if contentType := w.Header().Get("Content-Type"); contentType != "image/png" {
			t.Errorf("expected /%s Content-Type image/png, got %q", name, contentType)
		}
		if !bytes.Equal(w.Body.Bytes(), logo) {
			t.Errorf("expected /%s body to match the embedded image", name)
		}
	}

	// Ensure non-existent static assets return 404
	reqMissing := httptest.NewRequest("GET", "/assets/missing.js", nil)
	wMissing := httptest.NewRecorder()
	r.ServeHTTP(wMissing, reqMissing)
	if wMissing.Code != http.StatusNotFound {
		t.Errorf("expected GET /assets/missing.js to return 404, got %d", wMissing.Code)
	}

	// Ensure API endpoints like /api/settings are NOT shadowed by SPA handler
	reqAPI := httptest.NewRequest("GET", "/api/settings", nil)
	wAPI := httptest.NewRecorder()
	r.ServeHTTP(wAPI, reqAPI)
	// When no API keys exist in test DB, RequireApiKey allows or denies based on settings
	if wAPI.Code == http.StatusNotFound {
		t.Errorf("expected /api/settings to be handled by API handler, not 404")
	}
}

func TestConsoleLogsRoutesUseDashboardSessionGate(t *testing.T) {
	database, cleanup := setupTestDB(t)
	defer cleanup()
	repo := db.NewRepo(database)
	r := chi.NewRouter()
	SetupServerRouter(r, repo, nil)

	anonymous := httptest.NewRequest(http.MethodGet, "/api/translator/console-logs", nil)
	rec := httptest.NewRecorder()
	r.ServeHTTP(rec, anonymous)
	if rec.Code != http.StatusUnauthorized {
		t.Fatalf("anonymous console request status = %d", rec.Code)
	}

	var body map[string]map[string]any
	if err := json.Unmarshal(rec.Body.Bytes(), &body); err != nil {
		t.Fatalf("decode error: %v", err)
	}
	if body["error"]["message"] == "" {
		t.Fatalf("missing nested error message: %s", rec.Body.String())
	}
	// A valid engine key must not unlock operational logs.
	keyReq := httptest.NewRequest(http.MethodGet, "/api/translator/console-logs", nil)
	keyReq.Header.Set("Authorization", "Bearer test-api-key")
	if _, err := database.Exec(`INSERT INTO apiKeys (id, key, name, isActive, createdAt) VALUES ('console-test', 'test-api-key', 'test', 1, '2026-01-01T00:00:00Z')`); err != nil {
		t.Fatalf("seed key: %v", err)
	}
	rec = httptest.NewRecorder()
	r.ServeHTTP(rec, keyReq)
	if rec.Code != http.StatusForbidden {
		t.Fatalf("engine key console request status = %d", rec.Code)
	}

	// requireLogin=false matches upstream's permissive dashboard guard.
	if err := repo.UpdateSettingsRaw(map[string]any{"requireLogin": false}); err != nil {
		t.Fatalf("update settings: %v", err)
	}
	rec = httptest.NewRecorder()
	r.ServeHTTP(rec, httptest.NewRequest(http.MethodGet, "/api/translator/console-logs", nil))
	if rec.Code != http.StatusOK {
		t.Fatalf("open dashboard console request status = %d", rec.Code)
	}
}

// TestSetupServerRouter_ModelTestDashboardSession — POST /api/models/test is a
// dashboard endpoint (upstream src/app/api/models/test/route.js behind
// dashboardGuard): a valid login session must pass the guard, an anonymous
// request must still get 401.
func TestSetupServerRouter_ModelTestDashboardSession(t *testing.T) {
	t.Setenv("JWT_SECRET", "router-test-secret")
	database, cleanup := setupTestDB(t)
	defer cleanup()

	repo := db.NewRepo(database)
	r := chi.NewRouter()
	SetupServerRouter(r, repo, nil)

	// requireLogin defaults to on when no settings row exists.
	anon := httptest.NewRequest(http.MethodPost, "/api/models/test", bytes.NewReader([]byte(`{"model":"openai/gpt-4"}`)))
	anon.Header.Set("Content-Type", "application/json")
	anonRec := httptest.NewRecorder()
	r.ServeHTTP(anonRec, anon)
	if anonRec.Code != http.StatusUnauthorized {
		t.Fatalf("anonymous /api/models/test status = %d, want 401", anonRec.Code)
	}

	token, err := auth.Sign("router-test-secret", time.Now())
	if err != nil {
		t.Fatalf("sign session token: %v", err)
	}
	sess := httptest.NewRequest(http.MethodPost, "/api/models/test", bytes.NewReader([]byte(`{"model":"openai/gpt-4"}`)))
	sess.Header.Set("Content-Type", "application/json")
	sess.AddCookie(&http.Cookie{Name: auth.CookieName, Value: token})
	sessRec := httptest.NewRecorder()
	r.ServeHTTP(sessRec, sess)
	if sessRec.Code != http.StatusOK {
		t.Fatalf("session-authenticated /api/models/test status = %d, want 200 (ping outcome, not auth 401): %s", sessRec.Code, sessRec.Body.String())
	}
}

// TestSetupServerRouter_CLIToolsStatusIsADashboardRead pins that
// /api/cli-tools/all-statuses sits behind RequireDashboardAuth. The SPA calls
// it with the session cookie, never an LLM API key; when it was registered
// inside SetupRoutes (the RequireApiKey group) every dashboard call returned
// 401 and the CLI Tools view bounced back to the endpoint tab.
func TestSetupServerRouter_CLIToolsStatusIsADashboardRead(t *testing.T) {
	t.Setenv("JWT_SECRET", "router-test-secret")

	database, cleanup := setupTestDB(t)
	defer cleanup()

	repo := db.NewRepo(database)
	r := chi.NewRouter()
	SetupServerRouter(r, repo, nil)

	// requireLogin defaults to on with no settings row, so anonymous is denied.
	anonRec := httptest.NewRecorder()
	r.ServeHTTP(anonRec, httptest.NewRequest(http.MethodGet, "/api/cli-tools/all-statuses", nil))
	if anonRec.Code != http.StatusUnauthorized {
		t.Fatalf("anonymous /api/cli-tools/all-statuses status = %d, want 401: %s", anonRec.Code, anonRec.Body.String())
	}

	token, err := auth.Sign("router-test-secret", time.Now())
	if err != nil {
		t.Fatalf("sign session token: %v", err)
	}
	sess := httptest.NewRequest(http.MethodGet, "/api/cli-tools/all-statuses", nil)
	sess.AddCookie(&http.Cookie{Name: auth.CookieName, Value: token})
	sessRec := httptest.NewRecorder()
	r.ServeHTTP(sessRec, sess)
	if sessRec.Code != http.StatusOK {
		t.Fatalf("session-authenticated /api/cli-tools/all-statuses status = %d, want 200 (not auth 401): %s", sessRec.Code, sessRec.Body.String())
	}
	if !strings.Contains(sessRec.Body.String(), "claude") {
		t.Errorf("expected a per-tool status map, got %s", sessRec.Body.String())
	}
}

// TestSetupServerRouter_CLIToolsStatusAPIKeyAliasUnchanged keeps the unprefixed
// /cli-tools/all-statuses alias on the API-key group, where external callers
// expect it. Moving the /api/ alias out must not drag this one along.
func TestSetupServerRouter_CLIToolsStatusAPIKeyAliasUnchanged(t *testing.T) {
	t.Setenv("JWT_SECRET", "router-test-secret")

	database, cleanup := setupTestDB(t)
	defer cleanup()

	repo := db.NewRepo(database)
	r := chi.NewRouter()
	SetupServerRouter(r, repo, nil)

	// No API key is configured, so the API-key group rejects rather than 404s.
	// A 404 would mean the alias vanished instead of being gated.
	rec := httptest.NewRecorder()
	r.ServeHTTP(rec, httptest.NewRequest(http.MethodGet, "/cli-tools/all-statuses", nil))
	if rec.Code == http.StatusNotFound {
		t.Fatal("/cli-tools/all-statuses disappeared; it must stay registered on the API-key group")
	}
}

// TestSetupServerRouter_CodexResetCreditsAreLive pins that the reset-credit
// routes are registered on the router the server actually mounts.
//
// They were first added only to dashboard.RegisterRoutes, which the dashboard
// tests use but SetupServerRouter does not — so every handler test passed
// while the real gateway answered 404 and the button did nothing. This is
// the same failure shape as the CLI Tools regression above: a route wired into
// the table the tests exercise rather than the one production mounts.
func TestSetupServerRouter_CodexResetCreditsAreLive(t *testing.T) {
	t.Setenv("JWT_SECRET", "router-test-secret")

	database, cleanup := setupTestDB(t)
	defer cleanup()

	repo := db.NewRepo(database)
	now := "2026-07-18T00:00:00Z"
	if _, err := database.Exec(
		`INSERT INTO providerConnections (id, provider, authType, name, email, priority, isActive, data, createdAt, updatedAt)
		 VALUES ('codex-1', 'codex', 'oauth', 'Codex', '', 1, 1, ?, ?, ?)`,
		`{"accessToken":"fake","providerSpecificData":{"chatgptAccountId":"acct-1"}}`, now, now,
	); err != nil {
		t.Fatalf("seed connection: %v", err)
	}

	r := chi.NewRouter()
	SetupServerRouter(r, repo, nil)

	token, err := auth.Sign("router-test-secret", time.Now())
	if err != nil {
		t.Fatalf("sign session token: %v", err)
	}
	authed := func(method, path string) *httptest.ResponseRecorder {
		req := httptest.NewRequest(method, path, nil)
		req.AddCookie(&http.Cookie{Name: auth.CookieName, Value: token})
		rec := httptest.NewRecorder()
		r.ServeHTTP(rec, req)
		return rec
	}

	for _, tc := range []struct{ method, path string }{
		{http.MethodGet, "/api/usage/codex-1/reset-credits"},
		{http.MethodPost, "/api/usage/codex-1/reset-credits/consume"},
	} {
		rec := authed(tc.method, tc.path)
		// The token is fake, so the wham call is expected to fail. Anything
		// that is not a 404 proves the route reached the handler; chi's
		// unmatched-route body is the tell.
		if rec.Code == http.StatusNotFound {
			t.Errorf("%s %s is not registered on the production router: %s",
				tc.method, tc.path, rec.Body.String())
		}
		if strings.Contains(rec.Body.String(), "404 page not found") {
			t.Errorf("%s %s fell through to chi's not-found handler", tc.method, tc.path)
		}
	}

	// Anonymous callers must still be stopped by the dashboard gate rather
	// than reaching the handler.
	rec := httptest.NewRecorder()
	r.ServeHTTP(rec, httptest.NewRequest(http.MethodGet, "/api/usage/codex-1/reset-credits", nil))
	if rec.Code != http.StatusUnauthorized {
		t.Errorf("anonymous status = %d, want 401", rec.Code)
	}
}

// TestSetupServerRouter_TeamsRoutesAreLive pins the team cost-center routes to
// the router the server actually mounts.
//
// They were first added only to dashboard.RegisterRoutes, which the dashboard
// tests use but SetupServerRouter does not — so every teams test passed while
// the real gateway answered "404 page not found" on every /api/teams call.
// The same failure shape as the reset-credits regression above.
//
// It also pins the caller policy: these routes describe the install (budget
// pressure, per-key cost attribution), so an engine client API key must be
// refused with the session-required error, not admitted the way the plain
// dashboard gate admits one (port(serenhope) parity).
func TestSetupServerRouter_TeamsRoutesAreLive(t *testing.T) {
	t.Setenv("JWT_SECRET", "router-test-secret")

	database, cleanup := setupTestDB(t)
	defer cleanup()

	repo := db.NewRepo(database)
	r := chi.NewRouter()
	SetupServerRouter(r, repo, nil)

	token, err := auth.Sign("router-test-secret", time.Now())
	if err != nil {
		t.Fatalf("sign session token: %v", err)
	}
	authed := func(method, path string, body io.Reader) *httptest.ResponseRecorder {
		req := httptest.NewRequest(method, path, body)
		req.AddCookie(&http.Cookie{Name: auth.CookieName, Value: token})
		rec := httptest.NewRecorder()
		r.ServeHTTP(rec, req)
		return rec
	}

	for _, tc := range []struct {
		method, path string
		body         string
	}{
		{http.MethodGet, "/api/teams", ""},
		{http.MethodPost, "/api/teams", `{"name":"audit-team"}`},
		{http.MethodGet, "/api/teams/team-1/usage", ""},
		{http.MethodPut, "/api/keys/key-1/billing-team", `{"teamId":"team-1"}`},
	} {
		var body io.Reader
		if tc.body != "" {
			body = strings.NewReader(tc.body)
		}
		rec := authed(tc.method, tc.path, body)
		// Only chi's unmatched-route body proves a missing registration: a
		// handler can answer 404 itself (GET on a team that does not exist
		// does), and that proves the route reached its handler.
		if strings.Contains(rec.Body.String(), "404 page not found") {
			t.Errorf("%s %s is not registered on the production router: %d %s",
				tc.method, tc.path, rec.Code, rec.Body.String())
		}
	}

	// An engine client API key is refused on the teams surface: it names the
	// install's quota pressure, so the plain dashboard gate's API-key escape
	// hatch must not apply here.
	if _, err := database.Exec(
		`INSERT INTO apiKeys (id, key, name, isActive, createdAt) VALUES ('client-key-1', 'client-key', 'client', 1, '2026-01-01T00:00:00Z')`,
	); err != nil {
		t.Fatalf("seed client key: %v", err)
	}
	keyedReq := httptest.NewRequest(http.MethodGet, "/api/teams", nil)
	keyedReq.Header.Set("Authorization", "Bearer client-key")
	rec := httptest.NewRecorder()
	r.ServeHTTP(rec, keyedReq)
	if rec.Code != http.StatusForbidden {
		t.Errorf("client api key status = %d, want 403", rec.Code)
	}
	if !strings.Contains(rec.Body.String(), "Operator credentials required") {
		t.Errorf("client api key error = %q, want operator-required refusal", rec.Body.String())
	}
}
