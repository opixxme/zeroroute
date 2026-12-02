// 9RouterX — this file is part of a port maintained by https://github.com/yanstd888/ — https://t.me/aiclub_id
// ZRouterX — fork of 9RouterX by yanstd888 (https://github.com/yanstd888/9routerx), maintained by zaiyin (https://github.com/zaiyin/zrouterx)
package proxy

import (
	"net/http"
	"net/http/httptest"
	"testing"

	"zrouterx/proxy/internal/providers"
)

// TestForwardOpenAI_omitsAuthorizationWithoutKey pins upstream parity for
// the keyless-forward path: executor buildHeaders only sets Authorization
// when a key exists, so a request without one must carry no Authorization
// header at all — never an empty `Bearer ` credential.
func TestForwardOpenAI_omitsAuthorizationWithoutKey(t *testing.T) {
	t.Setenv("ALLOW_PRIVATE_NETWORKING", "true")
	var gotAuth string
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		gotAuth = r.Header.Get("Authorization")
		w.WriteHeader(http.StatusOK)
	}))
	defer srv.Close()

	cfg := &providers.ProviderConfig{
		BaseURL:    srv.URL,
		AuthHeader: "Authorization",
		AuthScheme: "bearer",
	}
	resp, err := ForwardOpenAI(t.Context(), srv.Client(), cfg, "", []byte(`{}`), false)
	if err != nil {
		t.Fatalf("ForwardOpenAI() error = %v", err)
	}
	resp.Body.Close()

	if gotAuth != "" {
		t.Errorf("Authorization = %q, want empty (header omitted)", gotAuth)
	}
}

// header shape: default User-Agent "node", Accept "*/*", and operator
// StaticHeaders always winning, even when written lowercase.
func TestForwardOpenAI_defaultHeadersMatchNode(t *testing.T) {
	tests := []struct {
		name       string
		static     map[string]string
		isStream   bool
		wantAgent  string
		wantAccept string
	}{
		{
			name:       "defaults when unset",
			wantAgent:  "node",
			wantAccept: "*/*",
		},
		{
			name:       "operator values win",
			static:     map[string]string{"User-Agent": "custom-ua", "Accept": "application/json"},
			wantAgent:  "custom-ua",
			wantAccept: "application/json",
		},
		{
			name:       "lowercase operator values win",
			static:     map[string]string{"user-agent": "custom-ua", "accept": "application/json"},
			wantAgent:  "custom-ua",
			wantAccept: "application/json",
		},
		{
			name:       "streaming asks for event-stream",
			isStream:   true,
			wantAgent:  "node",
			wantAccept: "text/event-stream",
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			// The dispatch guard refuses loopback upstreams by default, and the
			// httptest server is exactly the loopback endpoint this test dials.
			t.Setenv("ALLOW_PRIVATE_NETWORKING", "true")
			var gotAgent, gotAccept string
			srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
				gotAgent = r.Header.Get("User-Agent")
				gotAccept = r.Header.Get("Accept")
				w.WriteHeader(http.StatusOK)
			}))
			defer srv.Close()

			cfg := &providers.ProviderConfig{
				BaseURL:       srv.URL,
				AuthHeader:    "Authorization",
				AuthScheme:    "bearer",
				StaticHeaders: tt.static,
			}
			resp, err := ForwardOpenAI(t.Context(), srv.Client(), cfg, "sk-test", []byte(`{}`), tt.isStream)
			if err != nil {
				t.Fatalf("ForwardOpenAI() error = %v", err)
			}
			resp.Body.Close()

			if gotAgent != tt.wantAgent {
				t.Errorf("User-Agent = %q, want %q", gotAgent, tt.wantAgent)
			}
			if gotAccept != tt.wantAccept {
				t.Errorf("Accept = %q, want %q", gotAccept, tt.wantAccept)
			}
		})
	}
}
