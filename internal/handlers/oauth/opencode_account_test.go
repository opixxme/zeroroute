// 9RouterX — this file is part of a port maintained by https://github.com/yanstd888/ — https://t.me/aiclub_id
// ZRouterX — fork of 9RouterX by yanstd888 (https://github.com/yanstd888/9routerx), maintained by zaiyin (https://github.com/zaiyin/zrouterx)
package oauth

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync"
	"testing"

	"zrouterx/proxy/internal/db"
)

// fakeOpencodeConsole is an httptest stand-in for opencode.ai/console:
// device-code issue, token poll (pending until approved), workspaces.
type fakeOpencodeConsole struct {
	server   *httptest.Server
	mu       sync.Mutex
	approved bool
}

func newFakeOpencodeConsole(t *testing.T) *fakeOpencodeConsole {
	t.Helper()
	f := &fakeOpencodeConsole{}
	mux := http.NewServeMux()
	mux.HandleFunc("/auth/device/code", func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		_, _ = w.Write([]byte(`{"device_code":"dev-123","user_code":"ABCD-EFGH","verification_uri":"https://opencode.ai/console/device","verification_uri_complete":"https://opencode.ai/console/device?user_code=ABCD-EFGH","expires_in":600,"interval":5}`))
	})
	mux.HandleFunc("/auth/device/token", func(w http.ResponseWriter, r *http.Request) {
		_ = r.ParseForm()
		w.Header().Set("Content-Type", "application/json")
		f.mu.Lock()
		approved := f.approved
		f.mu.Unlock()
		if !approved {
			_, _ = w.Write([]byte(`{"error":"authorization_pending","error_description":"waiting"}`))
			return
		}
		if r.PostForm.Get("grant_type") == "refresh_token" {
			_, _ = w.Write([]byte(`{"access_token":"refreshed-access","refresh_token":"refreshed-refresh","expires_in":3600}`))
			return
		}
		_, _ = w.Write([]byte(`{"access_token":"oc-access","refresh_token":"oc-refresh","expires_in":3600,"token_type":"Bearer"}`))
	})
	mux.HandleFunc("/api/user/workspaces", func(w http.ResponseWriter, r *http.Request) {
		if r.Header.Get("Authorization") != "Bearer oc-access" {
			w.WriteHeader(http.StatusUnauthorized)
			return
		}
		w.Header().Set("Content-Type", "application/json")
		_, _ = w.Write([]byte(`{"workspaces":[{"id":"org-123","name":"Personal"}]}`))
	})
	f.server = httptest.NewServer(mux)
	t.Cleanup(f.server.Close)
	return f
}

func (f *fakeOpencodeConsole) approve() {
	f.mu.Lock()
	f.approved = true
	f.mu.Unlock()
}

func TestOpencodeDeviceFlowEndToEnd(t *testing.T) {
	console := newFakeOpencodeConsole(t)
	t.Setenv("OPENCODE_CONSOLE_URL", console.server.URL)

	database, cleanup := setupTestDB(t)
	defer cleanup()
	handler := NewOAuthHandler(db.NewRepo(database))

	call := func(method, body string) *httptest.ResponseRecorder {
		req := httptest.NewRequest(method, "/api/opencode-account", strings.NewReader(body))
		rec := httptest.NewRecorder()
		handler.HandleOpencodeAccount(rec, req)
		return rec
	}

	// Start: device code + user code + verification link.
	rec := call(http.MethodPost, `{"action":"start"}`)
	if rec.Code != http.StatusOK {
		t.Fatalf("start status = %d: %s", rec.Code, rec.Body.String())
	}
	var started map[string]any
	if err := json.Unmarshal(rec.Body.Bytes(), &started); err != nil {
		t.Fatalf("decode start: %v", err)
	}
	if started["device_code"] != "dev-123" || started["user_code"] != "ABCD-EFGH" {
		t.Fatalf("start = %v", started)
	}
	if uri, _ := started["verification_uri_complete"].(string); !strings.Contains(uri, "ABCD-EFGH") {
		t.Fatalf("verification_uri_complete = %q", uri)
	}

	// Poll while pending.
	rec = call(http.MethodPost, `{"action":"poll","device_code":"dev-123"}`)
	var polled map[string]any
	if err := json.Unmarshal(rec.Body.Bytes(), &polled); err != nil {
		t.Fatalf("decode poll: %v", err)
	}
	if polled["status"] != "pending" {
		t.Fatalf("poll = %v, want pending", polled)
	}

	// Approve in the console, poll again: authorized + saved.
	console.approve()
	rec = call(http.MethodPost, `{"action":"poll","device_code":"dev-123"}`)
	if err := json.Unmarshal(rec.Body.Bytes(), &polled); err != nil {
		t.Fatalf("decode poll: %v", err)
	}
	if polled["status"] != "authorized" {
		t.Fatalf("poll = %v, want authorized", polled)
	}
	connID, _ := polled["connectionId"].(string)
	if connID == "" {
		t.Fatalf("authorized poll has no connectionId: %v", polled)
	}
	if polled["orgId"] != "org-123" {
		t.Fatalf("orgId = %v, want org-123", polled["orgId"])
	}
	var raw string
	if err := database.QueryRow("SELECT data FROM providerConnections WHERE id = ?", connID).Scan(&raw); err != nil {
		t.Fatalf("read saved connection: %v", err)
	}
	var saved map[string]any
	if err := json.Unmarshal([]byte(raw), &saved); err != nil {
		t.Fatalf("decode saved connection: %v", err)
	}
	if saved["accessToken"] != "oc-access" || saved["refreshToken"] != "oc-refresh" {
		t.Fatalf("saved tokens = %v", saved)
	}
	psd, _ := saved["providerSpecificData"].(map[string]any)
	if psd["authMethod"] != "device" || psd["orgId"] != "org-123" {
		t.Fatalf("saved providerSpecificData = %v", psd)
	}

	// Status: connected with org + expiry.
	rec = call(http.MethodGet, "")
	var status map[string]any
	if err := json.Unmarshal(rec.Body.Bytes(), &status); err != nil {
		t.Fatalf("decode status: %v", err)
	}
	if status["connected"] != true || status["orgId"] != "org-123" || status["expired"] != false {
		t.Fatalf("status = %v", status)
	}
	if status["expiresAt"] == "" || status["connectedAt"] == "" {
		t.Fatalf("status missing expiry/connectedAt: %v", status)
	}

	// Logout deletes the account; a second status is disconnected.
	rec = call(http.MethodPost, `{"action":"logout"}`)
	if rec.Code != http.StatusOK {
		t.Fatalf("logout status = %d: %s", rec.Code, rec.Body.String())
	}
	rec = call(http.MethodGet, "")
	if err := json.Unmarshal(rec.Body.Bytes(), &status); err != nil {
		t.Fatalf("decode status: %v", err)
	}
	if status["connected"] != false {
		t.Fatalf("status after logout = %v", status)
	}
}

func TestOpencodeDeviceFlowViaGenericEndpoint(t *testing.T) {
	console := newFakeOpencodeConsole(t)
	t.Setenv("OPENCODE_CONSOLE_URL", console.server.URL)
	handler := NewOAuthHandler(nil)

	req := httptest.NewRequest(http.MethodPost, "/api/oauth/device/start", strings.NewReader(`{"provider":"opencode-server"}`))
	rec := httptest.NewRecorder()
	handler.HandleDeviceStart(rec, req)
	if rec.Code != http.StatusOK {
		t.Fatalf("generic device start status = %d: %s", rec.Code, rec.Body.String())
	}
	if !strings.Contains(rec.Body.String(), `"device_code":"dev-123"`) {
		t.Fatalf("generic device start body = %s", rec.Body.String())
	}
}

func TestOpencodeAccountBadActions(t *testing.T) {
	handler := NewOAuthHandler(nil)
	for _, body := range []string{`{"action":"bogus"}`, `{"action":"poll"}`, `{invalid json`} {
		req := httptest.NewRequest(http.MethodPost, "/api/opencode-account", strings.NewReader(body))
		rec := httptest.NewRecorder()
		handler.HandleOpencodeAccount(rec, req)
		if rec.Code == http.StatusOK {
			t.Errorf("action %q unexpectedly succeeded: %s", body, rec.Body.String())
		}
	}
}
