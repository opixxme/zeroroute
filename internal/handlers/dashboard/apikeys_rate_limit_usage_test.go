// 9RouterX — derived from the work of https://github.com/yanstd888/ — port and modifications by the maintainers — https://t.me/aiclub_id
// ZRouterX — fork of 9RouterX by yanstd888 (https://github.com/yanstd888/9routerx), maintained by zaiyin (https://github.com/zaiyin/zrouterx)
package dashboard

import (
	json "encoding/json/v2"
	"net/http"
	"net/http/httptest"
	"testing"
	"time"

	"zrouterx/proxy/internal/middleware"
)

// Key Limits live usage: GET /api/keys/{id}/rate-limit-usage reports the
// limits and the live window counts off the data-plane limiter, and the
// listing carries the same usage object per key.
func TestHandleGetApiKeyRateLimitUsage(t *testing.T) {
	repo, cleanup := setupTestDB(t)
	defer cleanup()

	limiter := middleware.NewRateLimiter(time.Minute)
	h := NewDashboardHandler(repo)
	h.Limiter = limiter
	router := setupTestRouterWith(repo, h)

	if err := repo.CreateApiKey("key-usage", "sk-test-usage", "Usage Key", "m"); err != nil {
		t.Fatalf("CreateApiKey: %v", err)
	}
	if err := repo.SetApiKeyRateLimit("key-usage", 60, 1000, 0, 10, 100); err != nil {
		t.Fatalf("SetApiKeyRateLimit: %v", err)
	}
	// Two admissions into the hour/day windows.
	for i := 0; i < 2; i++ {
		if ok, _, _ := limiter.CheckHourDay("key-usage", 10, 100); !ok {
			t.Fatalf("CheckHourDay admission %d refused", i+1)
		}
	}

	call := func(path string) (int, map[string]any) {
		req := httptest.NewRequest(http.MethodGet, path, nil)
		rec := httptest.NewRecorder()
		router.ServeHTTP(rec, req)
		var decoded map[string]any
		_ = json.Unmarshal(rec.Body.Bytes(), &decoded)
		return rec.Code, decoded
	}

	code, res := call("/api/keys/key-usage/rate-limit-usage")
	if code != http.StatusOK {
		t.Fatalf("usage status = %d, want 200 (body %v)", code, res)
	}
	if res["rateLimitRph"] != float64(10) || res["rateLimitRpd"] != float64(100) {
		t.Errorf("limits = rph %v rpd %v, want 10/100", res["rateLimitRph"], res["rateLimitRpd"])
	}
	usage, ok := res["usage"].(map[string]any)
	if !ok {
		t.Fatalf("usage = %v, want an object", res["usage"])
	}
	if usage["requestsHour"] != float64(2) || usage["requestsDay"] != float64(2) {
		t.Errorf("usage = %+v, want requestsHour/requestsDay 2", usage)
	}
	if usage["requestsMinute"] != float64(0) {
		t.Errorf("requestsMinute = %v, want 0 (hour/day admissions do not touch the RPM window)", usage["requestsMinute"])
	}

	// Unknown key is a 404, not a zeroed usage object.
	if code, _ := call("/api/keys/no-such-key/rate-limit-usage"); code != http.StatusNotFound {
		t.Errorf("unknown key status = %d, want 404", code)
	}

	// The listing carries the same usage object, so the Endpoint page does
	// not need a request per key to render it.
	code, listRes := func() (int, map[string]any) {
		req := httptest.NewRequest(http.MethodGet, "/api/keys", nil)
		rec := httptest.NewRecorder()
		router.ServeHTTP(rec, req)
		var decoded []map[string]any
		_ = json.Unmarshal(rec.Body.Bytes(), &decoded)
		if len(decoded) == 0 {
			t.Fatalf("listing empty, want the usage key")
		}
		return rec.Code, decoded[0]
	}()
	if code != http.StatusOK {
		t.Fatalf("listing status = %d, want 200", code)
	}
	if listRes["rateLimitRph"] != float64(10) {
		t.Errorf("listing rateLimitRph = %v, want 10", listRes["rateLimitRph"])
	}
	listUsage, ok := listRes["rateLimitUsage"].(map[string]any)
	if !ok {
		t.Fatalf("listing rateLimitUsage = %v, want an object", listRes["rateLimitUsage"])
	}
	if listUsage["requestsHour"] != float64(2) {
		t.Errorf("listing requestsHour = %v, want 2", listUsage["requestsHour"])
	}
}
