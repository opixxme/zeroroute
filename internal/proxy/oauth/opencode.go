// 9RouterX — this file is part of a port maintained by https://github.com/yanstd888/ — https://t.me/aiclub_id
// ZRouterX — fork of 9RouterX by yanstd888 (https://github.com/yanstd888/9routerx), maintained by zaiyin (https://github.com/zaiyin/zrouterx)
package oauth

import (
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"os"
	"strings"
	"time"
)

func init() {
	Register("opencode-server", RefreshOpencode)
}

// opencodeConsoleBase is the OpenCode console origin (overridable via env,
// so tests can point it at an httptest server).
func opencodeConsoleBase() string {
	if v := strings.TrimSpace(os.Getenv("OPENCODE_CONSOLE_URL")); v != "" {
		return strings.TrimRight(v, "/")
	}
	return "https://opencode.ai/console"
}

// RefreshOpencode refreshes an OpenCode console token with the stored
// device-flow refresh token (grant_type refresh_token, client_id
// opencode-cli — the same token endpoint the device poll uses). The
// generic chat-path refresh runs this when the stored token is inside
// its 60s expiry margin.
func RefreshOpencode(ctx context.Context, p *Params) (*TokenResult, error) {
	return refreshOpencode(ctx, p, opencodeConsoleBase())
}

func refreshOpencode(ctx context.Context, p *Params, consoleBase string) (*TokenResult, error) {
	rt := strings.TrimSpace(p.RefreshToken)
	if rt == "" {
		return nil, fmt.Errorf("opencode: no refresh token stored; re-login via the dashboard")
	}
	if consoleBase == "" {
		consoleBase = opencodeConsoleBase()
	}
	form := url.Values{
		"grant_type":    {"refresh_token"},
		"refresh_token": {rt},
		"client_id":     {"opencode-cli"},
	}
	req, err := http.NewRequestWithContext(ctx, http.MethodPost,
		strings.TrimRight(consoleBase, "/")+"/auth/device/token", strings.NewReader(form.Encode()))
	if err != nil {
		return nil, fmt.Errorf("opencode: build refresh request: %w", err)
	}
	req.Header.Set("Content-Type", "application/x-www-form-urlencoded")
	req.Header.Set("Accept", "application/json")

	client := p.Client
	if client == nil {
		client = &http.Client{Timeout: 20 * time.Second}
	}
	resp, err := client.Do(req)
	if err != nil {
		return nil, fmt.Errorf("opencode: refresh request failed: %w", err)
	}
	defer func() { _ = resp.Body.Close() }()
	body, _ := io.ReadAll(io.LimitReader(resp.Body, 1<<20))

	var out struct {
		AccessToken  string `json:"access_token"`
		RefreshToken string `json:"refresh_token"`
		ExpiresIn    int    `json:"expires_in"`
		Error        string `json:"error"`
	}
	if err := json.Unmarshal(body, &out); err != nil || resp.StatusCode != http.StatusOK {
		return nil, fmt.Errorf("opencode: refresh rejected (re-login required): status=%d body=%s", resp.StatusCode, firstN(string(body), 300))
	}
	if strings.TrimSpace(out.AccessToken) == "" {
		if out.Error != "" {
			return nil, fmt.Errorf("opencode: refresh failed: %s", out.Error)
		}
		return nil, fmt.Errorf("opencode: refresh response missing access_token")
	}
	newRefresh := strings.TrimSpace(out.RefreshToken)
	if newRefresh == "" {
		newRefresh = rt // keep original if server doesn't rotate
	}
	return &TokenResult{
		AccessToken:  strings.TrimSpace(out.AccessToken),
		RefreshToken: newRefresh,
		ExpiresIn:    out.ExpiresIn,
	}, nil
}
