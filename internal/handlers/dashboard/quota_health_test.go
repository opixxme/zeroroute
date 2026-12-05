// 9RouterX — ported & modified by https://github.com/yanstd888/ — https://t.me/aiclub_id
// ZRouterX — fork of 9RouterX by yanstd888 (https://github.com/yanstd888/9routerx), maintained by zaiyin (https://github.com/zaiyin/zrouterx)
package dashboard

import (
	json "encoding/json/v2"
	"net/http"
	"net/http/httptest"
	"testing"

	"zrouterx/proxy/internal/db"
)

func TestHandleGetAccountHealth(t *testing.T) {
	repo, cleanup := setupTestDB(t)
	defer cleanup()
	router := setupTestRouter(repo)

	if err := repo.RecordAccountHealthOutcome("conn-a", db.AccountHealthSuccess); err != nil {
		t.Fatalf("record conn-a success: %v", err)
	}
	if err := repo.RecordAccountHealthOutcome("conn-a", db.AccountHealthFailure); err != nil {
		t.Fatalf("record conn-a failure: %v", err)
	}
	if err := repo.RecordAccountHealthOutcome("conn-b", db.AccountHealthRetry); err != nil {
		t.Fatalf("record conn-b retry: %v", err)
	}

	// 1. A batched read returns only the requested ids that have a window.
	req := httptest.NewRequest(http.MethodGet, "/api/quota/health?ids=conn-a,conn-b,conn-missing", nil)
	rec := httptest.NewRecorder()
	router.ServeHTTP(rec, req)
	if rec.Code != http.StatusOK {
		t.Fatalf("GET /api/quota/health status = %d, want 200", rec.Code)
	}
	var body struct {
		Health map[string]db.AccountHealth `json:"health"`
	}
	if err := json.Unmarshal(rec.Body.Bytes(), &body); err != nil {
		t.Fatalf("decode response: %v", err)
	}
	if len(body.Health) != 2 {
		t.Fatalf("health has %d entries, want 2", len(body.Health))
	}
	if a := body.Health["conn-a"]; a.Success != 1 || a.Failure != 1 || len(a.Entries) != 2 {
		t.Errorf("conn-a health = %+v, want 1 success + 1 failure in 2 entries", a)
	}
	if b := body.Health["conn-b"]; b.Retry != 1 || len(b.Entries) != 1 {
		t.Errorf("conn-b health = %+v, want 1 retry in 1 entry", b)
	}

	// 2. No ids returns an empty map, not an error.
	req = httptest.NewRequest(http.MethodGet, "/api/quota/health", nil)
	rec = httptest.NewRecorder()
	router.ServeHTTP(rec, req)
	if rec.Code != http.StatusOK {
		t.Fatalf("GET /api/quota/health without ids status = %d, want 200", rec.Code)
	}
	var emptyBody struct {
		Health map[string]db.AccountHealth `json:"health"`
	}
	if err := json.Unmarshal(rec.Body.Bytes(), &emptyBody); err != nil {
		t.Fatalf("decode empty response: %v", err)
	}
	if len(emptyBody.Health) != 0 {
		t.Errorf("health without ids has %d entries, want 0", len(emptyBody.Health))
	}
}
