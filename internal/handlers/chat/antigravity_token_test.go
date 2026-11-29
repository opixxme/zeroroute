// 9RouterX — all source code port and modification by https://github.com/yanstd888/ — https://t.me/aiclub_id
// ZRouterX — fork of 9RouterX by yanstd888 (https://github.com/yanstd888/9routerx), maintained by zaiyin (https://github.com/zaiyin/zrouterx)
package chat

import "testing"

// Antigravity's login writes the first access token into apiKey too, and a
// refresh rotates only accessToken. extractAPIKey prefers apiKey, so the stale
// copy went out on every request: 401, force refresh, retry — every turn.
// Access-token-only providers must send the access token.
func TestResolveProviderAuthToken_AccessTokenOnlyProviders(t *testing.T) {
	for _, provider := range []string{"antigravity", "gemini-cli"} {
		t.Run(provider+" prefers the refreshed access token", func(t *testing.T) {
			conn := &ConnectionData{APIKey: "stale-copy", AccessToken: "fresh-token"}
			if got := resolveProviderAuthToken(provider, conn, extractAPIKey(conn)); got != "fresh-token" {
				t.Errorf("got %q, want fresh-token", got)
			}
		})
		t.Run(provider+" without access token keeps current", func(t *testing.T) {
			conn := &ConnectionData{APIKey: "only-key"}
			if got := resolveProviderAuthToken(provider, conn, "only-key"); got != "only-key" {
				t.Errorf("got %q, want only-key", got)
			}
		})
	}
}
