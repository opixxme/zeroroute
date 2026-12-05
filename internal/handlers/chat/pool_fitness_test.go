// 9RouterX — source port and modifications by https://github.com/yanstd888/ — https://t.me/aiclub_id
// ZRouterX — fork of 9RouterX by yanstd888 (https://github.com/yanstd888/9routerx), maintained by zaiyin (https://github.com/zaiyin/zrouterx)
package chat

import (
	"net/http"
	"strings"
	"testing"
)

func TestEgressBlockReason(t *testing.T) {
	tests := []struct {
		name     string
		provider string
		status   int
		body     string
		wantOK   bool
		wantSub  string
	}{
		{name: "opencode free-tier 403", provider: "opencode", status: 403, body: `{"error":{"type":"FreeTierError"}}`, wantOK: true, wantSub: "OpenCode free-tier"},
		{name: "opencode free-tier 429", provider: "opencode-zen", status: 429, body: `{"error":{"type":"FreeUsageLimitError"}}`, wantOK: true, wantSub: "OpenCode free-tier"},
		{name: "opencode 401 is not egress", provider: "opencode", status: 401, body: `invalid api key`, wantOK: false},
		{name: "302 redirect is egress", provider: "gemini-web", status: 302, body: ``, wantOK: true, wantSub: "redirect"},
		{name: "403 region block", provider: "freebuff", status: 403, body: `not available in your region`, wantOK: true, wantSub: "region"},
		{name: "403 sorry page", provider: "gemini-web", status: 403, body: `sorry, unusual traffic from your network`, wantOK: true, wantSub: "sorry"},
		{name: "403 bad key is not egress", provider: "gemini-web", status: 403, body: `API key not valid`, wantOK: false},
		{name: "403 balance is not egress", provider: "gonka", status: 403, body: `balance is zero, please deposit first`, wantOK: false},
		{name: "429 abuse text", provider: "freebuff", status: 429, body: `abuse detected on this egress`, wantOK: true, wantSub: "abuse"},
		{name: "429 bare on no-auth provider", provider: "opencode", status: 429, body: `too many requests`, wantOK: true, wantSub: "no-auth"},
		{name: "429 bare on keyed provider is not egress", provider: "gonka", status: 429, body: `too many requests`, wantOK: false},
		{name: "503 overloaded", provider: "freebuff", status: 503, body: `the model is overloaded`, wantOK: true, wantSub: "overloaded"},
		{name: "500 is not egress", provider: "freebuff", status: 500, body: `internal server error`, wantOK: false},
		{name: "nil error", provider: "freebuff", status: 0, body: ``, wantOK: false},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			var ue *upstreamError
			if tt.status != 0 {
				ue = &upstreamError{StatusCode: tt.status, Body: []byte(tt.body)}
			}
			reason, ok := egressBlockReason(tt.provider, ue)
			if ok != tt.wantOK {
				t.Fatalf("egressBlockReason(%q, %d) ok = %v, want %v (reason %q)", tt.provider, tt.status, ok, tt.wantOK, reason)
			}
			if tt.wantOK && tt.wantSub != "" && !strings.Contains(strings.ToLower(reason), strings.ToLower(tt.wantSub)) {
				t.Errorf("reason %q does not contain %q", reason, tt.wantSub)
			}
		})
	}
}

func TestMarkPoolUnfitOnEgressError(t *testing.T) {
	// The helper is a no-op without a pool, without an upstream error, and
	// when fitness is disabled — none of those may panic or mark anything.
	h := &ChatHandler{}
	h.markPoolUnfitOnEgressError(t.Context(), "gemini-web", "auto", nil, &upstreamError{StatusCode: http.StatusFound})
	h.markPoolUnfitOnEgressError(t.Context(), "gemini-web", "auto", &ConnectionData{}, &upstreamError{StatusCode: http.StatusFound})
	h.markPoolUnfitOnEgressError(t.Context(), "gemini-web", "auto", &ConnectionData{ProxyPoolID: "pool-1"}, nil)
	h.markPoolUnfitOnEgressError(t.Context(), "gemini-web", "auto", &ConnectionData{ProxyPoolID: "pool-1"}, &upstreamError{StatusCode: http.StatusUnauthorized, Body: []byte("bad key")})
}
