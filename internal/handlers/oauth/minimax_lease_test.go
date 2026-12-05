// 9RouterX — source port and modifications by https://github.com/yanstd888/ — https://t.me/aiclub_id
// ZRouterX — fork of 9RouterX by yanstd888 (https://github.com/yanstd888/9routerx), maintained by zaiyin (https://github.com/zaiyin/zrouterx)
package oauth

import (
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
)

func TestHandleMinimaxLeaseStatus_UnsupportedProvider(t *testing.T) {
	handler := NewOAuthHandler(nil)
	req := httptest.NewRequest(http.MethodGet, "/api/oauth/gonka/lease-status", nil)
	req.SetPathValue("provider", "gonka")
	rec := httptest.NewRecorder()
	handler.HandleMinimaxLeaseStatus(rec, req)
	if rec.Code != http.StatusBadRequest {
		t.Errorf("status = %d, want 400 for a non-minimax provider", rec.Code)
	}
}

func TestHandleMinimaxLeaseStatus_NoBrokerFailsFast(t *testing.T) {
	// No desktop app on this machine: the probe must fail with a plain
	// 502, not hang.
	handler := NewOAuthHandler(nil)
	req := httptest.NewRequest(http.MethodGet, "/api/oauth/minimax-code/lease-status?dataDir=/tmp/zrouterx-no-such-minimax-dir", nil)
	req.SetPathValue("provider", "minimax-code")
	rec := httptest.NewRecorder()
	handler.HandleMinimaxLeaseStatus(rec, req)
	if rec.Code != http.StatusBadGateway {
		t.Errorf("status = %d, want 502 when the broker is absent", rec.Code)
	}
	if body := rec.Body.String(); !strings.Contains(body, "MiniMax Code desktop app") {
		t.Errorf("body = %s, want a plain message naming the desktop app", body)
	}
}

func TestHandleMinimaxLeaseConnect_NoBrokerFailsFast(t *testing.T) {
	handler := NewOAuthHandler(nil)
	req := httptest.NewRequest(http.MethodPost, "/api/oauth/minimax-code/lease-connect",
		strings.NewReader(`{"dataDir":"/tmp/zrouterx-no-such-minimax-dir"}`))
	req.SetPathValue("provider", "minimax-code")
	rec := httptest.NewRecorder()
	handler.HandleMinimaxLeaseConnect(rec, req)
	if rec.Code != http.StatusBadGateway {
		t.Errorf("status = %d, want 502 when the broker is absent", rec.Code)
	}
}

func TestHandleMinimaxLeaseConnect_UnsupportedProvider(t *testing.T) {
	handler := NewOAuthHandler(nil)
	req := httptest.NewRequest(http.MethodPost, "/api/oauth/gonka/lease-connect",
		strings.NewReader(`{}`))
	req.SetPathValue("provider", "gonka")
	rec := httptest.NewRecorder()
	handler.HandleMinimaxLeaseConnect(rec, req)
	if rec.Code != http.StatusBadRequest {
		t.Errorf("status = %d, want 400 for a non-minimax provider", rec.Code)
	}
}
