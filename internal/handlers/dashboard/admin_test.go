// 9RouterX — source port and modifications by https://github.com/yanstd888/ — https://t.me/aiclub_id
// ZRouterX — fork of 9RouterX by yanstd888 (https://github.com/yanstd888/9routerx), maintained by zaiyin (https://github.com/zaiyin/zrouterx)
package dashboard

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/go-chi/chi/v5"

	"zrouterx/proxy/internal/auth"
	"zrouterx/proxy/internal/db"
	"zrouterx/proxy/internal/ipguard"
)

// setupAdminTest installs a guard store over the test database and returns
// the handler. The dashboard test fixture has no ipBlacklist table, so it is
// created here; a missing table would make every Block fail on insert.
func setupAdminTest(t *testing.T) (*DashboardHandler, func()) {
	t.Helper()
	repo, cleanup := setupTestDB(t)
	if _, err := repo.RawDB().Exec(`CREATE TABLE IF NOT EXISTS ipBlacklist (
		ip TEXT PRIMARY KEY, reason TEXT NOT NULL DEFAULT '',
		createdAt TEXT NOT NULL, createdBy TEXT NOT NULL DEFAULT ''
	)`); err != nil {
		cleanup()
		t.Fatalf("create ipBlacklist: %v", err)
	}
	store := ipguard.NewStore(repo)
	prev := ipguard.Default()
	ipguard.SetDefault(store)
	return NewDashboardHandler(repo), func() {
		ipguard.SetDefault(prev)
		cleanup()
	}
}

func callAdmin(t *testing.T, h *DashboardHandler, method, path, body string) *httptest.ResponseRecorder {
	t.Helper()
	var req *http.Request
	if body != "" {
		req = httptest.NewRequest(method, path, strings.NewReader(body))
		req.Header.Set("Content-Type", "application/json")
	} else {
		req = httptest.NewRequest(method, path, nil)
	}
	rec := httptest.NewRecorder()
	r := chi.NewRouter()
	r.Get("/api/admin/ip-ranking", h.HandleAdminIPRanking)
	r.Get("/api/admin/ip-blocklist", h.HandleAdminListBlocklist)
	r.Post("/api/admin/ip-blocklist", h.HandleAdminBlockIP)
	r.Delete("/api/admin/ip-blocklist/{ip}", h.HandleAdminUnblockIP)
	r.Get("/api/admin/login-lockouts", h.HandleAdminLoginLockouts)
	r.Post("/api/admin/login-lockouts/{ip}/unlock", h.HandleAdminUnlockLoginIP)
	r.Post("/api/admin/sessions/revoke", h.HandleAdminRevokeSessions)
	r.ServeHTTP(rec, req)
	return rec
}

func TestHandleAdminIPRanking(t *testing.T) {
	h, cleanup := setupAdminTest(t)
	defer cleanup()
	store := ipguard.Default()
	store.Record("203.0.113.7", "sk-testk***1111", 200)
	store.Record("203.0.113.7", "sk-testk***1111", 429)
	store.Record("198.51.100.9", "sk-testk***2222", 500)

	rec := callAdmin(t, h, http.MethodGet, "/api/admin/ip-ranking", "")
	if rec.Code != http.StatusOK {
		t.Fatalf("GET ip-ranking: status %d, body %s", rec.Code, rec.Body.String())
	}
	var rows []ipguard.IPRanking
	if err := json.Unmarshal(rec.Body.Bytes(), &rows); err != nil {
		t.Fatalf("decode ranking: %v", err)
	}
	if len(rows) != 2 || rows[0].IP != "203.0.113.7" || rows[0].Requests != 2 || rows[0].RateLimited != 1 {
		t.Fatalf("ranking = %+v, want 203.0.113.7 first with 2 requests, 1 rate-limited", rows)
	}
}

func TestHandleAdminBlocklistCRUD(t *testing.T) {
	h, cleanup := setupAdminTest(t)
	defer cleanup()

	rec := callAdmin(t, h, http.MethodPost, "/api/admin/ip-blocklist", `{"ip":"203.0.113.7","reason":"spam"}`)
	if rec.Code != http.StatusOK {
		t.Fatalf("POST block: status %d, body %s", rec.Code, rec.Body.String())
	}
	var blocked db.BlockedIP
	if err := json.Unmarshal(rec.Body.Bytes(), &blocked); err != nil {
		t.Fatalf("decode blocked: %v", err)
	}
	if blocked.IP != "203.0.113.7" || blocked.Reason != "spam" {
		t.Fatalf("blocked = %+v, want 203.0.113.7/spam", blocked)
	}

	rec = callAdmin(t, h, http.MethodGet, "/api/admin/ip-blocklist", "")
	if rec.Code != http.StatusOK {
		t.Fatalf("GET blocklist: status %d, body %s", rec.Code, rec.Body.String())
	}
	var list []db.BlockedIP
	if err := json.Unmarshal(rec.Body.Bytes(), &list); err != nil {
		t.Fatalf("decode blocklist: %v", err)
	}
	if len(list) != 1 || list[0].IP != "203.0.113.7" {
		t.Fatalf("blocklist = %+v, want one row for 203.0.113.7", list)
	}

	for _, bad := range []string{
		`{"ip":"127.0.0.1","reason":"self"}`,
		`{"ip":"not-an-ip","reason":"bad"}`,
		`{"ip":"","reason":"empty"}`,
		`not json`,
		``,
	} {
		rec = callAdmin(t, h, http.MethodPost, "/api/admin/ip-blocklist", bad)
		if rec.Code != http.StatusBadRequest {
			t.Errorf("POST block %q: status %d, want 400", bad, rec.Code)
		}
	}

	rec = callAdmin(t, h, http.MethodDelete, "/api/admin/ip-blocklist/203.0.113.7", "")
	if rec.Code != http.StatusOK {
		t.Fatalf("DELETE block: status %d, body %s", rec.Code, rec.Body.String())
	}
	rec = callAdmin(t, h, http.MethodDelete, "/api/admin/ip-blocklist/203.0.113.7", "")
	if rec.Code != http.StatusNotFound {
		t.Fatalf("second DELETE: status %d, want 404", rec.Code)
	}
}

func TestHandleAdminBlocklistWithoutGuard(t *testing.T) {
	repo, cleanup := setupTestDB(t)
	defer cleanup()
	prev := ipguard.Default()
	ipguard.SetDefault(nil)
	defer ipguard.SetDefault(prev)
	h := NewDashboardHandler(repo)

	rec := callAdmin(t, h, http.MethodGet, "/api/admin/ip-ranking", "")
	if rec.Code != http.StatusServiceUnavailable {
		t.Fatalf("GET ip-ranking without guard: status %d, want 503", rec.Code)
	}
}

func TestHandleAdminLoginLockouts(t *testing.T) {
	h, cleanup := setupAdminTest(t)
	defer cleanup()
	auth.ResetLoginLimiter()
	defer auth.ResetLoginLimiter()

	const ip = "lockout-admin-test"
	for range 5 {
		auth.RecordLoginFail(ip)
	}
	rec := callAdmin(t, h, http.MethodGet, "/api/admin/login-lockouts", "")
	if rec.Code != http.StatusOK {
		t.Fatalf("GET lockouts: status %d, body %s", rec.Code, rec.Body.String())
	}
	var rows []auth.LoginLockout
	if err := json.Unmarshal(rec.Body.Bytes(), &rows); err != nil {
		t.Fatalf("decode lockouts: %v", err)
	}
	found := false
	for _, row := range rows {
		if row.IP == ip {
			found = true
			if !row.Locked {
				t.Errorf("lockout row = %+v, want locked", row)
			}
		}
	}
	if !found {
		t.Fatalf("lockouts = %+v, want a row for %s", rows, ip)
	}

	rec = callAdmin(t, h, http.MethodPost, "/api/admin/login-lockouts/"+ip+"/unlock", "")
	if rec.Code != http.StatusOK {
		t.Fatalf("POST unlock: status %d, body %s", rec.Code, rec.Body.String())
	}
	rec = callAdmin(t, h, http.MethodPost, "/api/admin/login-lockouts/"+ip+"/unlock", "")
	if rec.Code != http.StatusNotFound {
		t.Fatalf("second POST unlock: status %d, want 404", rec.Code)
	}
	if locked, _ := auth.LoginLocked(ip); locked {
		t.Fatal("bucket must be unlocked after the Admin unlock")
	}
}

func TestHandleAdminRevokeSessions(t *testing.T) {
	h, cleanup := setupAdminTest(t)
	defer cleanup()
	auth.SeedRevokedBefore(0)
	defer auth.SeedRevokedBefore(0)

	rec := callAdmin(t, h, http.MethodPost, "/api/admin/sessions/revoke", "")
	if rec.Code != http.StatusOK {
		t.Fatalf("POST revoke: status %d, body %s", rec.Code, rec.Body.String())
	}
	var body struct {
		Success       bool  `json:"success"`
		RevokedBefore int64 `json:"revokedBefore"`
	}
	if err := json.Unmarshal(rec.Body.Bytes(), &body); err != nil {
		t.Fatalf("decode revoke: %v", err)
	}
	if !body.Success || body.RevokedBefore <= 0 {
		t.Fatalf("revoke = %+v, want success with a positive floor", body)
	}
	if auth.RevokedBefore() != body.RevokedBefore {
		t.Errorf("RevokedBefore() = %d, want %d", auth.RevokedBefore(), body.RevokedBefore)
	}
}
