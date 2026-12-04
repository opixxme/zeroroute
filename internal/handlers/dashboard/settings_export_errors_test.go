// 9RouterX — ported & modified by https://github.com/yanstd888/ — https://t.me/aiclub_id
// ZRouterX — fork of 9RouterX by yanstd888 (https://github.com/yanstd888/9routerx), maintained by zaiyin (https://github.com/zaiyin/zrouterx)
package dashboard

import (
	"context"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"zrouterx/proxy/internal/auth"
)

// A live instance failed its backup download with a bare HTTP 500 and no clue
// which read broke, because exportDatabase returned the raw driver error and
// the handler answered with a generic message. Every step now wraps its error
// with its name, so the gateway log names the failing table; the UI message
// stays generic. Dropping a table is the cheapest way to break exactly one
// step: the error must name that step and no other.
func TestExportDatabase_NamesFailingStep(t *testing.T) {
	tests := []struct {
		name      string
		dropTable string
		wantStep  string
	}{
		{name: "settings", dropTable: "settings", wantStep: "export settings"},
		{name: "providerConnections", dropTable: "providerConnections", wantStep: "export providerConnections"},
		{name: "providerNodes", dropTable: "providerNodes", wantStep: "export providerNodes"},
		{name: "proxyPools", dropTable: "proxyPools", wantStep: "export proxyPools"},
		{name: "apiKeys", dropTable: "apiKeys", wantStep: "export apiKeys"},
		{name: "api_key_model_access", dropTable: "api_key_model_access", wantStep: "export api_key_model_access"},
		{name: "combos", dropTable: "combos", wantStep: "export combos"},
		{name: "kv", dropTable: "kv", wantStep: "export kv"},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			repo, cleanup := setupSettingsTestDB(t)
			defer cleanup()
			h := NewDashboardHandler(repo)

			if _, err := repo.RawDB().Exec("DROP TABLE " + tt.dropTable); err != nil {
				t.Fatalf("failed to drop %s: %v", tt.dropTable, err)
			}

			_, err := h.exportDatabase(context.Background())
			if err == nil {
				t.Fatalf("exportDatabase() with %s dropped must fail", tt.dropTable)
			}
			if !strings.Contains(err.Error(), tt.wantStep) {
				t.Errorf("exportDatabase() error = %q, must name the step %q", err.Error(), tt.wantStep)
			}
		})
	}
}

// The step name is for the gateway log, not the browser: the download button
// must still answer with the same generic message and never leak internals.
func TestHandleExportDatabase_FailureKeepsGenericMessage(t *testing.T) {
	authTestEnv(t)
	auth.ResetLoginLimiter()

	repo, cleanup := setupSettingsTestDB(t)
	defer cleanup()
	h := NewDashboardHandler(repo)
	storePassword(t, repo, "correct-horse")

	login := postLogin(t, h, "correct-horse")
	if login.Code != http.StatusOK {
		t.Fatalf("login failed: %d %s", login.Code, login.Body.String())
	}

	if _, err := repo.RawDB().Exec("DROP TABLE providerNodes"); err != nil {
		t.Fatalf("failed to drop providerNodes: %v", err)
	}

	req := httptest.NewRequest(http.MethodGet, "/api/settings/database", nil)
	for _, c := range login.Result().Cookies() {
		req.AddCookie(c)
	}
	rec := httptest.NewRecorder()
	h.HandleExportDatabase(rec, req)

	if rec.Code != http.StatusInternalServerError {
		t.Fatalf("expected 500 for a broken export, got %d: %s", rec.Code, rec.Body.String())
	}
	if !strings.Contains(rec.Body.String(), "Failed to export database") {
		t.Errorf("the UI message must stay generic, got %s", rec.Body.String())
	}
	if strings.Contains(rec.Body.String(), "providerNodes") {
		t.Errorf("the step name must not leak to the UI, got %s", rec.Body.String())
	}
}
