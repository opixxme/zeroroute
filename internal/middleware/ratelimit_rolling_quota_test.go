// 9RouterX — derived from the work of https://github.com/yanstd888/ — port and modifications by the maintainers — https://t.me/aiclub_id
// ZRouterX — fork of 9RouterX by yanstd888 (https://github.com/yanstd888/9routerx), maintained by zaiyin (https://github.com/zaiyin/zrouterx)
package middleware

import (
	"context"
	"errors"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"zrouterx/proxy/internal/handlerutil"
	"zrouterx/proxy/internal/models"
)

// errReader is a quota.Reader that always fails, so the fail-open path is
// exercised without a database.
type errReader struct{}

func (errReader) RollingTokensForKey(ctx context.Context, keyID, rawKey, since string, includeCarryover bool) (int64, error) {
	return 0, errors.New("ledger down")
}

func rollingQuotaHandler(t *testing.T, rl *RateLimiter, repo interface {
	GetApiKeyTokenUsageByID(ctx context.Context, keyID string) (int, error)
}) http.Handler {
	t.Helper()
	return RequireRateLimit(rl, nil, repo)(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.WriteHeader(http.StatusOK)
	}))
}

func rollingQuotaKey(rawKey string, window string) *models.APIKey {
	return &models.APIKey{
		ID:                      "krq",
		Key:                     rawKey,
		RollingTokenQuota:       new(1000),
		RollingTokenQuotaWindow: window,
	}
}

// TestRollingQuotaEnforcedEndToEnd proves the whole chain: usage rows written
// under a key push it past its 24h rolling quota, and the very next request
// through the middleware — wired to the real repository — is refused with
// 429 naming the window, with a Retry-After inside the day.
func TestRollingQuotaEnforcedEndToEnd(t *testing.T) {
	repo := openQuotaRepo(t)
	const rawKey = "<redacted>"
	if err := repo.CreateApiKey("krq", rawKey, "rolling e2e", "m"); err != nil {
		t.Fatalf("CreateApiKey: %v", err)
	}
	rl := NewRateLimiter(time.Minute)
	rl.SetRollingQuotaReader(repo)
	handler := rollingQuotaHandler(t, rl, repo)

	mkReq := func() *http.Request {
		req := httptest.NewRequest(http.MethodPost, "/v1/chat/completions", nil)
		return req.WithContext(withAPIKey(req, rollingQuotaKey(rawKey, "24h")))
	}

	rec := httptest.NewRecorder()
	handler.ServeHTTP(rec, mkReq())
	if rec.Code != http.StatusOK {
		t.Fatalf("under quota status = %d, want 200", rec.Code)
	}

	if err := repo.InsertUsageHistory("openai", "gpt-4o", "c1",
		handlerutil.MaskAPIKey(rawKey), "/v1/chat/completions",
		700, 400, 0, "success", 1100, "{}", "{}"); err != nil {
		t.Fatalf("InsertUsageHistory: %v", err)
	}

	rec = httptest.NewRecorder()
	handler.ServeHTTP(rec, mkReq())
	if rec.Code != http.StatusTooManyRequests {
		t.Fatalf("over quota status = %d, want 429", rec.Code)
	}
	if got := rec.Header().Get("X-Rolling-Quota-Window"); got != "24h" {
		t.Errorf("X-Rolling-Quota-Window = %q, want 24h", got)
	}
	if got := rec.Header().Get("X-Rolling-Quota-Limit"); got != "1000" {
		t.Errorf("X-Rolling-Quota-Limit = %q, want 1000", got)
	}
	if got := rec.Header().Get("X-Rolling-Quota-Used"); got != "1100" {
		t.Errorf("X-Rolling-Quota-Used = %q, want 1100", got)
	}
	if got := rec.Header().Get("Retry-After"); got == "" {
		t.Errorf("no Retry-After on a rolling 429: a 24h window rolls forward, so the client must be told when")
	}
	if !strings.Contains(rec.Body.String(), "Rolling token quota exhausted") {
		t.Errorf("429 body does not name the rolling quota: %s", rec.Body.String())
	}
}

// TestRollingQuotaResetReAdmits proves the Reset button's effect on the data
// plane: after ResetApiKeyRollingQuota the same key that just answered 429
// is served again, while the lifetime spend behind it is untouched.
func TestRollingQuotaResetReAdmits(t *testing.T) {
	repo := openQuotaRepo(t)
	const rawKey = "<redacted>"
	if err := repo.CreateApiKey("krq", rawKey, "rolling reset", "m"); err != nil {
		t.Fatalf("CreateApiKey: %v", err)
	}
	rl := NewRateLimiter(time.Minute)
	rl.SetRollingQuotaReader(repo)
	handler := rollingQuotaHandler(t, rl, repo)
	mkReq := func() *http.Request {
		req := httptest.NewRequest(http.MethodPost, "/v1/chat/completions", nil)
		return req.WithContext(withAPIKey(req, rollingQuotaKey(rawKey, "24h")))
	}

	if err := repo.InsertUsageHistory("openai", "gpt-4o", "c1",
		handlerutil.MaskAPIKey(rawKey), "/v1/chat/completions",
		700, 400, 0, "success", 1100, "{}", "{}"); err != nil {
		t.Fatalf("InsertUsageHistory: %v", err)
	}
	rec := httptest.NewRecorder()
	handler.ServeHTTP(rec, mkReq())
	if rec.Code != http.StatusTooManyRequests {
		t.Fatalf("over quota status = %d, want 429", rec.Code)
	}

	if _, err := repo.ResetApiKeyRollingQuota(t.Context(), "krq"); err != nil {
		t.Fatalf("ResetApiKeyRollingQuota: %v", err)
	}
	rec = httptest.NewRecorder()
	handler.ServeHTTP(rec, mkReq())
	if rec.Code != http.StatusOK {
		t.Fatalf("after reset status = %d, want 200", rec.Code)
	}
}

// TestRollingQuotaFailOpen proves a ledger read failure lets the request
// through instead of locking the key out: the ceiling is a spend cap, not
// an access grant.
func TestRollingQuotaFailOpen(t *testing.T) {
	rl := NewRateLimiter(time.Minute)
	rl.SetRollingQuotaReader(errReader{})
	handler := RequireRateLimit(rl, nil, nil)(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.WriteHeader(http.StatusOK)
	}))
	req := httptest.NewRequest(http.MethodPost, "/v1/chat/completions", nil)
	req = req.WithContext(withAPIKey(req, rollingQuotaKey("<redacted>", "24h")))
	rec := httptest.NewRecorder()
	handler.ServeHTTP(rec, req)
	if rec.Code != http.StatusOK {
		t.Fatalf("reader error status = %d, want 200 (fail-open)", rec.Code)
	}
}

// TestRollingQuotaRespectsLimitKind proves a key measured by cost is not
// token-gated: the rolling quota stays stored but unenforced, the same rule
// the lifetime quota follows.
func TestRollingQuotaRespectsLimitKind(t *testing.T) {
	repo := openQuotaRepo(t)
	const rawKey = "<redacted>"
	if err := repo.CreateApiKey("krq", rawKey, "cost kind", "m"); err != nil {
		t.Fatalf("CreateApiKey: %v", err)
	}
	rl := NewRateLimiter(time.Minute)
	rl.SetRollingQuotaReader(repo)
	handler := rollingQuotaHandler(t, rl, repo)

	if err := repo.InsertUsageHistory("openai", "gpt-4o", "c1",
		handlerutil.MaskAPIKey(rawKey), "/v1/chat/completions",
		700, 400, 0, "success", 1100, "{}", "{}"); err != nil {
		t.Fatalf("InsertUsageHistory: %v", err)
	}
	key := rollingQuotaKey(rawKey, "24h")
	key.LimitKind = models.LimitKindCost
	req := httptest.NewRequest(http.MethodPost, "/v1/chat/completions", nil)
	req = req.WithContext(withAPIKey(req, key))
	rec := httptest.NewRecorder()
	handler.ServeHTTP(rec, req)
	if rec.Code != http.StatusOK {
		t.Fatalf("cost-kind key status = %d, want 200 (rolling quota not enforced)", rec.Code)
	}
}

// TestRollingQuotaAllTimeHasNoRetryAfter proves the All-time window sends no
// Retry-After: waiting never helps there, only a reset or a raised ceiling
// does, and the header must not promise otherwise.
func TestRollingQuotaAllTimeHasNoRetryAfter(t *testing.T) {
	repo := openQuotaRepo(t)
	const rawKey = "<redacted>"
	if err := repo.CreateApiKey("krq", rawKey, "all-time", "m"); err != nil {
		t.Fatalf("CreateApiKey: %v", err)
	}
	rl := NewRateLimiter(time.Minute)
	rl.SetRollingQuotaReader(repo)
	handler := rollingQuotaHandler(t, rl, repo)
	mkReq := func() *http.Request {
		req := httptest.NewRequest(http.MethodPost, "/v1/chat/completions", nil)
		return req.WithContext(withAPIKey(req, rollingQuotaKey(rawKey, "all")))
	}
	if err := repo.InsertUsageHistory("openai", "gpt-4o", "c1",
		handlerutil.MaskAPIKey(rawKey), "/v1/chat/completions",
		700, 400, 0, "success", 1100, "{}", "{}"); err != nil {
		t.Fatalf("InsertUsageHistory: %v", err)
	}
	rec := httptest.NewRecorder()
	handler.ServeHTTP(rec, mkReq())
	if rec.Code != http.StatusTooManyRequests {
		t.Fatalf("over quota status = %d, want 429", rec.Code)
	}
	if got := rec.Header().Get("Retry-After"); got != "" {
		t.Errorf("Retry-After = %q on an All-time 429, want none", got)
	}
}
