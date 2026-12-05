// 9RouterX — this file is part of a port maintained by https://github.com/yanstd888/ — https://t.me/aiclub_id
// ZRouterX — fork of 9RouterX by yanstd888 (https://github.com/yanstd888/9routerx), maintained by zaiyin (https://github.com/zaiyin/zrouterx)
package dashboard

import (
	"context"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
)

func withClinepassUsageServer(t *testing.T, status int, body string) *string {
	t.Helper()
	var auth string
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		auth = r.Header.Get("Authorization")
		w.WriteHeader(status)
		_, _ = w.Write([]byte(body))
	}))
	t.Cleanup(srv.Close)
	prev := clinepassUsageURL
	clinepassUsageURL = srv.URL + "/api/v1/users/me/plan/usage-limits"
	t.Cleanup(func() { clinepassUsageURL = prev })
	return &auth
}

func TestFetchClinepassUsage_MapsWindows(t *testing.T) {
	auth := withClinepassUsageServer(t, http.StatusOK,
		`{"success":true,"data":{"limits":[
			{"type":"five_hour","percentUsed":12.5,"resetsAt":"2026-12-06T00:00:00Z"},
			{"type":"weekly","percentUsed":40,"resetsAt":1790000000000},
			{"type":"monthly","percentUsed":7},
			{"type":"daily","percentUsed":99,"resetsAt":"2026-12-06T00:00:00Z"}
		]}}`)

	res := fetchClinepassUsage(context.Background(), "", "clp_testkey")
	if res.plan != "ClinePass" {
		t.Errorf("plan = %q, want ClinePass", res.plan)
	}
	if len(res.quotas) != 3 {
		t.Fatalf("expected 3 quotas (unknown 'daily' window ignored), got %d (%+v)", len(res.quotas), res.quotas)
	}
	if *auth != "Bearer clp_testkey" {
		t.Errorf("expected Bearer clp_testkey, got %q", *auth)
	}
	session, _ := res.quotas["Session (5h)"].(map[string]any)
	if session["used"] != 12.5 || session["remaining"] != 87.5 || session["total"] != float64(100) {
		t.Errorf("session quota mis-mapped: %+v", session)
	}
	if session["resetAt"] != "2026-12-06T00:00:00Z" {
		t.Errorf("session resetAt = %v", session["resetAt"])
	}
	weekly, _ := res.quotas["Weekly (7d)"].(map[string]any)
	if weekly["used"] != 40.0 {
		t.Errorf("weekly used = %v, want 40", weekly["used"])
	}
	if weekly["resetAt"] != "2026-09-21T14:13:20Z" {
		t.Errorf("weekly resetAt = %v, want the epoch-ms value as RFC3339", weekly["resetAt"])
	}
	if _, ok := res.quotas["Monthly"]; !ok {
		t.Errorf("monthly quota missing: %+v", res.quotas)
	}
}

func TestFetchClinepassUsage_AuthAndErrors(t *testing.T) {
	tests := []struct {
		name        string
		accessToken string
		apiKey      string
		status      int
		body        string
		wantMsg     string
		wantAuth    string
	}{
		{name: "no credential", status: http.StatusOK, body: `{}`, wantMsg: "not available"},
		{name: "unauthorized", apiKey: "clp_x", status: http.StatusUnauthorized, body: `{}`, wantMsg: "authentication expired", wantAuth: "Bearer clp_x"},
		{name: "forbidden", apiKey: "clp_x", status: http.StatusForbidden, body: `{}`, wantMsg: "authentication expired"},
		{name: "server error", apiKey: "clp_x", status: http.StatusBadGateway, body: `{}`, wantMsg: "usage API error (502)"},
		{name: "not json", apiKey: "clp_x", status: http.StatusOK, body: `not json`, wantMsg: "was not JSON"},
		{name: "no limits", apiKey: "clp_x", status: http.StatusOK, body: `{"success":true,"data":{"limits":[]}}`, wantMsg: "No usage limits reported"},
		{name: "oauth token", accessToken: "eyJhbGciOiJIUzI1NiJ9.eyJzdWIiOiJ1In0.xxx", status: http.StatusOK, body: `{"success":true,"data":{"limits":[]}}`, wantMsg: "No usage limits reported", wantAuth: "Bearer workos:eyJhbGciOiJIUzI1NiJ9.eyJzdWIiOiJ1In0.xxx"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			auth := withClinepassUsageServer(t, tt.status, tt.body)
			res := fetchClinepassUsage(context.Background(), tt.accessToken, tt.apiKey)
			if !strings.Contains(res.message, tt.wantMsg) {
				t.Errorf("message = %q, want it to contain %q", res.message, tt.wantMsg)
			}
			if tt.wantAuth != "" && *auth != tt.wantAuth {
				t.Errorf("Authorization = %q, want %q", *auth, tt.wantAuth)
			}
		})
	}
}

func TestFetchClinepassUsage_ClampsPercent(t *testing.T) {
	withClinepassUsageServer(t, http.StatusOK,
		`{"success":true,"data":{"limits":[{"type":"monthly","percentUsed":150}]}}`)
	res := fetchClinepassUsage(context.Background(), "", "clp_x")
	monthly, _ := res.quotas["Monthly"].(map[string]any)
	if monthly["used"] != 100.0 || monthly["remaining"] != 0.0 {
		t.Errorf("monthly quota mis-clamped: %+v", monthly)
	}
}
