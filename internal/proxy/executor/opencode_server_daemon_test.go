// 9RouterX — this file is part of a port maintained by https://github.com/yanstd888/ — https://t.me/aiclub_id
// ZRouterX — fork of 9RouterX by yanstd888 (https://github.com/yanstd888/9routerx), maintained by zaiyin (https://github.com/zaiyin/zrouterx)
package executor

import (
	"context"
	"net/http/httptest"
	"testing"
)

// Wiring between the opencode-server lane and the managed daemon / console
// account. No real daemon or binary is involved: the daemon seams are
// overridden to point at the fixture server.

func overrideDaemonSeams(t *testing.T, baseURL string, enabled bool, ensureURL string) {
	t.Helper()
	oldBase, oldEnabled, oldEnsure := opencodeServerDaemonBaseURL, opencodeServerDaemonEnabled, opencodeServerDaemonEnsure
	opencodeServerDaemonBaseURL = func() string { return baseURL }
	opencodeServerDaemonEnabled = func() bool { return enabled }
	opencodeServerDaemonEnsure = func(context.Context) (string, error) { return ensureURL, nil }
	t.Cleanup(func() {
		opencodeServerDaemonBaseURL, opencodeServerDaemonEnabled, opencodeServerDaemonEnsure = oldBase, oldEnabled, oldEnsure
	})
}

func TestOpenCodeServerDaemonURL(t *testing.T) {
	t.Run("managed daemon fills the no-URL-configured slot", func(t *testing.T) {
		f := newOpenCodeServerFixture(t)
		overrideDaemonSeams(t, f.server.URL, true, "")
		req := opencodeServerRequest(f, "big-pickle", false, nil)
		req.Config.BaseURL = ""
		if got, err := opencodeServerBaseURL(req); err != nil || got != f.server.URL {
			t.Fatalf("base URL = %q, %v", got, err)
		}
		if err := ForwardOpenCodeServer(httptest.NewRecorder(), req); err != nil {
			t.Fatalf("execute via daemon URL: %v", err)
		}
	})
	t.Run("enabled-but-down daemon is respawned on the request path", func(t *testing.T) {
		f := newOpenCodeServerFixture(t)
		overrideDaemonSeams(t, "", true, f.server.URL)
		req := opencodeServerRequest(f, "big-pickle", false, nil)
		req.Config.BaseURL = ""
		if got, err := opencodeServerBaseURL(req); err != nil || got != f.server.URL {
			t.Fatalf("base URL = %q, %v", got, err)
		}
	})
	t.Run("dead daemon falls back to the 4096 default", func(t *testing.T) {
		overrideDaemonSeams(t, "", true, "")
		req := opencodeServerRequest(newOpenCodeServerFixture(t), "big-pickle", false, nil)
		req.Config.BaseURL = ""
		if got, err := opencodeServerBaseURL(req); err != nil || got != opencodeServerDefaultBase {
			t.Fatalf("base URL = %q, %v", got, err)
		}
	})
	t.Run("explicit URL still wins over a running daemon", func(t *testing.T) {
		f := newOpenCodeServerFixture(t)
		overrideDaemonSeams(t, "http://127.0.0.1:8772", true, "")
		req := opencodeServerRequest(f, "big-pickle", false, nil)
		if got, err := opencodeServerBaseURL(req); err != nil || got != f.server.URL {
			t.Fatalf("base URL = %q, %v", got, err)
		}
	})
}

func TestOpenCodeServerAccountAuth(t *testing.T) {
	t.Run("device account sends bearer + org id on session calls", func(t *testing.T) {
		f := newOpenCodeServerFixture(t)
		req := opencodeServerRequest(f, "big-pickle", false, nil)
		req.APIKey = "oc-access-token"
		req.ConnData = map[string]any{"authMethod": "device", "orgId": "org-123"}
		if err := ForwardOpenCodeServer(httptest.NewRecorder(), req); err != nil {
			t.Fatalf("execute: %v", err)
		}
		for _, path := range []string{"/session", "/session/ses_fixture/message", "/session/ses_fixture/abort"} {
			calls := f.calls(path)
			if len(calls) == 0 {
				t.Fatalf("no calls to %s", path)
			}
			for _, call := range calls {
				if call.header.Get("Authorization") != "Bearer oc-access-token" {
					t.Fatalf("%s Authorization = %q", path, call.header.Get("Authorization"))
				}
				if call.header.Get("x-opencode-org-id") != "org-123" {
					t.Fatalf("%s x-opencode-org-id = %q", path, call.header.Get("x-opencode-org-id"))
				}
			}
		}
	})
	t.Run("no auth without a device account, even with an API key", func(t *testing.T) {
		f := newOpenCodeServerFixture(t)
		req := opencodeServerRequest(f, "big-pickle", false, nil)
		req.APIKey = "some-manual-key"
		if err := ForwardOpenCodeServer(httptest.NewRecorder(), req); err != nil {
			t.Fatalf("execute: %v", err)
		}
		for _, call := range f.calls("/session/ses_fixture/message") {
			if call.header.Get("Authorization") != "" || call.header.Get("x-opencode-org-id") != "" {
				t.Fatalf("manual connection leaked account headers: %v", call.header)
			}
		}
	})
	t.Run("device PSD without a token sends nothing", func(t *testing.T) {
		f := newOpenCodeServerFixture(t)
		req := opencodeServerRequest(f, "big-pickle", false, nil)
		req.ConnData = map[string]any{"authMethod": "device", "orgId": "org-123"}
		if err := ForwardOpenCodeServer(httptest.NewRecorder(), req); err != nil {
			t.Fatalf("execute: %v", err)
		}
		for _, call := range f.calls("/session/ses_fixture/message") {
			if call.header.Get("Authorization") != "" {
				t.Fatalf("tokenless device connection sent Authorization")
			}
		}
	})
}
