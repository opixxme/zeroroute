// 9RouterX — source port and modifications by https://github.com/yanstd888/ — https://t.me/aiclub_id
// ZRouterX — fork of 9RouterX by yanstd888 (https://github.com/yanstd888/9routerx), maintained by zaiyin (https://github.com/zaiyin/zrouterx)
package dashboard

import (
	"testing"
)

func TestUsageHasCredential(t *testing.T) {
	tests := []struct {
		name string
		data map[string]any
		want bool
	}{
		{"nil data", nil, false},
		{"empty data", map[string]any{}, false},
		{"apiKey present", map[string]any{"apiKey": "sk-x"}, true},
		{"apiKey empty", map[string]any{"apiKey": ""}, false},
		{"apiKey whitespace", map[string]any{"apiKey": "   "}, false},
		{"accessToken present", map[string]any{"accessToken": "tok"}, true},
		{"refreshToken present", map[string]any{"refreshToken": "rt"}, true},
		{"clientSecret present", map[string]any{"clientSecret": "s"}, true},
		{"psd zcodeJwtToken present", map[string]any{"providerSpecificData": map[string]any{"zcodeJwtToken": "jwt"}}, true},
		{"psd zaiBusinessToken present", map[string]any{"providerSpecificData": map[string]any{"zaiBusinessToken": "biz"}}, true},
		// Anything else in the blob — proxy pool ids, base URLs, lock
		// timestamps — is not a credential and must not hold the gate.
		{"psd proxyPoolId only", map[string]any{"providerSpecificData": map[string]any{"proxyPoolId": "pool-1"}}, false},
		{"psd baseUrl only", map[string]any{"providerSpecificData": map[string]any{"baseUrl": "https://example.com"}}, false},
		{"rateLimitedUntil only", map[string]any{"rateLimitedUntil": "2026-12-02T00:00:00Z"}, false},
		{"modelLock only", map[string]any{"modelLock_foo": "2026-12-02T00:00:00Z"}, false},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			if got := usageHasCredential(tt.data); got != tt.want {
				t.Errorf("usageHasCredential() = %v, want %v", got, tt.want)
			}
		})
	}
}

func TestUsageNoCredentialResult(t *testing.T) {
	tests := []struct {
		name         string
		provider     string
		data         map[string]any
		wantOK       bool
		wantMessage  string
		wantBare     bool
		wantPlan     string
		wantQuotaKey string
	}{
		{
			name: "tokenharbor without fetcher falls back to locks",
			provider: "tokenharbor",
			data: map[string]any{
				// Future resets: the fallback only reports locks that have
				// not expired yet (expired ones are skipped — see
				// TestUsageLocalFallbackQuotas_SkipsExpiredResets).
				"rateLimitedUntil":    "2027-01-02T00:00:00Z",
				"modelLock_gpt-6-sol": "2027-01-02T01:00:00Z",
			},
			wantOK: true, wantPlan: "tokenharbor", wantQuotaKey: "default",
		},
		{
			name: "tokenharbor with no data falls back to empty quotas",
			provider: "tokenharbor", data: map[string]any{},
			wantOK: true, wantPlan: "tokenharbor",
		},
		{
			name: "dahl without fetcher falls back",
			provider: "dahl", data: map[string]any{},
			wantOK: true, wantPlan: "dahl",
		},
		{
			name: "custom provider without base URL keeps its message",
			provider: "openai-compatible-chat-abc", data: map[string]any{},
			wantOK: true, wantMessage: "openai-compatible-chat-abc: base URL is missing.", wantBare: true,
		},
		{
			name: "custom provider with base URL but no key keeps its message",
			provider: "openai-compatible-chat-abc",
			data: map[string]any{"baseUrl": "https://example.com/v1"},
			wantOK: true, wantMessage: "openai-compatible-chat-abc: API key is missing.", wantBare: true,
		},
		{
			name: "custom provider with base URL in psd but no key keeps its message",
			provider: "anthropic-compatible-xyz",
			data: map[string]any{"providerSpecificData": map[string]any{"baseUrl": "https://example.com"}},
			wantOK: true, wantMessage: "anthropic-compatible-xyz: API key is missing.", wantBare: true,
		},
		{
			name: "custom provider with quotaPath but no base URL keeps its message",
			provider: "some-provider",
			data: map[string]any{"providerSpecificData": map[string]any{"quotaPath": "/quota"}},
			wantOK: true, wantMessage: "some-provider: base URL is missing.", wantBare: true,
		},
		{
			name: "dedicated fetcher falls through to the gated path",
			provider: "grok-cli", data: map[string]any{},
			wantOK: false,
		},
		{
			name: "dedicated fetcher falls through to the gated path (deepseek)",
			provider: "deepseek", data: map[string]any{},
			wantOK: false,
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			res, ok := usageNoCredentialResult(tt.provider, tt.data)
			if ok != tt.wantOK {
				t.Fatalf("usageNoCredentialResult() ok = %v, want %v", ok, tt.wantOK)
			}
			if !tt.wantOK {
				return
			}
			if res.message != tt.wantMessage {
				t.Errorf("message = %q, want %q", res.message, tt.wantMessage)
			}
			if res.bare != tt.wantBare {
				t.Errorf("bare = %v, want %v", res.bare, tt.wantBare)
			}
			if res.plan != tt.wantPlan {
				t.Errorf("plan = %q, want %q", res.plan, tt.wantPlan)
			}
			if tt.wantQuotaKey != "" {
				if _, ok := res.quotas[tt.wantQuotaKey]; !ok {
					t.Errorf("quotas missing key %q: %#v", tt.wantQuotaKey, res.quotas)
				}
			}
			// The serialized shape must match what the handler returns
			// today: a bare message carries no quotas key, a fallback
			// carries plan + quotas.
			resp := res.toResponse()
			if tt.wantMessage != "" {
				if _, hasQuotas := resp["quotas"]; hasQuotas {
					t.Errorf("bare message response must not carry quotas: %#v", resp)
				}
				if resp["message"] != tt.wantMessage {
					t.Errorf("response message = %v, want %q", resp["message"], tt.wantMessage)
				}
			}
			if tt.wantPlan != "" {
				if resp["plan"] != tt.wantPlan {
					t.Errorf("response plan = %v, want %q", resp["plan"], tt.wantPlan)
				}
			}
		})
	}
}
