// 9RouterX — ported & modified by https://github.com/yanstd888/ — https://t.me/aiclub_id
// ZRouterX — fork of 9RouterX by yanstd888 (https://github.com/yanstd888/9routerx), maintained by zaiyin (https://github.com/zaiyin/zrouterx)
package dashboard

import (
	"bytes"
	json "encoding/json/v2"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"
)

func TestHandleResetApiKeyQuotaWindows(t *testing.T) {
	repo, cleanup := setupTestDB(t)
	defer cleanup()
	router := setupTestRouter(repo)

	if err := repo.CreateApiKey("key-reset", "sk-test-reset", "Reset Key", "m"); err != nil {
		t.Fatalf("CreateApiKey: %v", err)
	}
	if err := repo.SetApiKeyRequestLimit("key-reset", 10, 60); err != nil {
		t.Fatalf("SetApiKeyRequestLimit: %v", err)
	}
	bump := func(n int) {
		for i := 0; i < n; i++ {
			if err := repo.BumpApiKeyRequests("key-reset", time.Now()); err != nil {
				t.Fatalf("BumpApiKeyRequests: %v", err)
			}
		}
	}
	call := func(window string) (int, map[string]any) {
		var body *bytes.Reader
		if window == "" {
			body = bytes.NewReader(nil)
		} else {
			raw, _ := json.Marshal(map[string]string{"window": window})
			body = bytes.NewReader(raw)
		}
		req := httptest.NewRequest(http.MethodPost, "/api/keys/key-reset/reset-quota", body)
		rec := httptest.NewRecorder()
		router.ServeHTTP(rec, req)
		var decoded map[string]any
		_ = json.Unmarshal(rec.Body.Bytes(), &decoded)
		return rec.Code, decoded
	}
	usedRequests := func() int64 {
		key, err := repo.GetApiKeyByID("key-reset")
		if err != nil {
			t.Fatalf("GetApiKeyByID: %v", err)
		}
		return key.UsedRequests
	}

	// 1. No body = the old tokens-only reset, still 200.
	if code, res := call(""); code != http.StatusOK || res["window"] != "tokens" {
		t.Fatalf("no-body reset = (%d, %v), want (200, window tokens)", code, res)
	}

	// 2. Requests reset zeroes the counter.
	bump(3)
	if usedRequests() != 3 {
		t.Fatalf("usedRequests before reset = %d, want 3", usedRequests())
	}
	if code, res := call("requests"); code != http.StatusOK || res["window"] != "requests" {
		t.Fatalf("requests reset = (%d, %v), want (200, window requests)", code, res)
	}
	if usedRequests() != 0 {
		t.Errorf("usedRequests after requests reset = %d, want 0", usedRequests())
	}

	// 3. Unknown window is a 400 and resets nothing.
	bump(2)
	if code, _ := call("bogus"); code != http.StatusBadRequest {
		t.Fatalf("bogus window status = %d, want 400", code)
	}
	if usedRequests() != 2 {
		t.Errorf("usedRequests after bogus window = %d, want 2 (unchanged)", usedRequests())
	}

	// 4. "all" resets the requests window too.
	if code, res := call("all"); code != http.StatusOK || res["window"] != "all" {
		t.Fatalf("all reset = (%d, %v), want (200, window all)", code, res)
	}
	if usedRequests() != 0 {
		t.Errorf("usedRequests after all reset = %d, want 0", usedRequests())
	}

	// 5. Unknown key is a 404.
	req := httptest.NewRequest(http.MethodPost, "/api/keys/key-nope/reset-quota", strings.NewReader(`{"window":"requests"}`))
	rec := httptest.NewRecorder()
	router.ServeHTTP(rec, req)
	if rec.Code != http.StatusNotFound {
		t.Fatalf("unknown key status = %d, want 404", rec.Code)
	}
}
