// 9RouterX — this file is part of a port maintained by https://github.com/yanstd888/ — https://t.me/aiclub_id
// ZRouterX — fork of 9RouterX by yanstd888 (https://github.com/yanstd888/9routerx), maintained by zaiyin (https://github.com/zaiyin/zrouterx)
package oauth

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"os"
	"strings"
	"time"

	"zrouterx/proxy/internal/handlerutil"
)

// OpenCode console account (serenhope port of src/lib/opencodeAccount.js +
// src/app/api/opencode-account/route.js). The device flow signs in to
// https://opencode.ai/console and the executor sends the token as bearer +
// x-opencode-org-id on the opencode-server lane whenever the request rides
// the account connection. The token itself is stored like every other
// device-flow token: on the providerConnections row for provider
// "opencode-server" (authType oauth, providerSpecificData.authMethod
// "device"), never in settings and never in logs.

// opencodeConsoleBase is the OpenCode console origin (overridable via env,
// so tests can point it at an httptest server).
func opencodeConsoleBase() string {
	if v := strings.TrimSpace(os.Getenv("OPENCODE_CONSOLE_URL")); v != "" {
		return strings.TrimRight(v, "/")
	}
	return "https://opencode.ai/console"
}

const opencodeDeviceClientID = "opencode-cli"

// opencodeStart begins the OpenCode device-code flow: POST
// /auth/device/code {client_id} -> device_code / user_code /
// verification_uri. The device_code is the poll key; no extra session
// state is needed.
func opencodeStart(ctx context.Context) (map[string]any, error) {
	data, status, err := postJSON(ctx, opencodeConsoleBase()+"/auth/device/code",
		map[string]string{"client_id": opencodeDeviceClientID}, nil)
	if err != nil || status != http.StatusOK {
		return nil, fmt.Errorf("OpenCode device code request failed: %v status=%d", err, status)
	}
	if strVal(data, "device_code") == "" || strVal(data, "user_code") == "" {
		return nil, fmt.Errorf("OpenCode device code response missing device_code or user_code")
	}
	return map[string]any{
		"device_code":               strVal(data, "device_code"),
		"user_code":                 strVal(data, "user_code"),
		"verification_uri":          strVal(data, "verification_uri"),
		"verification_uri_complete": strVal(data, "verification_uri_complete", "verification_uri"),
		"expires_in":                data["expires_in"],
		"interval":                  data["interval"],
		"session":                   map[string]any{},
	}, nil
}

// opencodePoll polls one tick of the OpenCode device flow. Pending stays
// pending (empty tokens); an approval returns the tokens plus the first
// workspace id as orgId.
func opencodePoll(ctx context.Context, code string) (deviceTokens, error) {
	var t deviceTokens
	form := url.Values{
		"grant_type":  {"urn:ietf:params:oauth:grant-type:device_code"},
		"device_code": {code},
		"client_id":   {opencodeDeviceClientID},
	}
	data, _, err := postForm(ctx, opencodeConsoleBase()+"/auth/device/token", form, nil)
	if err != nil {
		return t, fmt.Errorf("poll_failed: %v", err)
	}
	if e := strVal(data, "error"); e == "authorization_pending" || e == "slow_down" {
		if inv, ok := data["interval"].(float64); ok && inv > 0 {
			t.interval = int(inv)
		}
		return t, errors.New(e)
	}
	t.access = strVal(data, "access_token")
	t.refresh = strVal(data, "refresh_token")
	if t.access == "" {
		if e := strVal(data, "error"); e != "" {
			return t, fmt.Errorf("%s: %s", e, strVal(data, "error_description"))
		}
		return t, fmt.Errorf("authorization_pending")
	}
	if exp, ok := data["expires_in"].(float64); ok && exp > 0 {
		t.expiresIn = int(exp)
	}
	if orgID := opencodeFetchOrgID(ctx, t.access); orgID != "" {
		t.extra = map[string]any{"orgId": orgID}
	}
	return t, nil
}

// opencodeFetchOrgID resolves the account's org id: GET /api/user/workspaces
// first, falling back to /api/orgs, taking the first id either returns.
func opencodeFetchOrgID(ctx context.Context, accessToken string) string {
	headers := map[string]string{"Authorization": "Bearer " + accessToken}
	for _, path := range []string{"/api/user/workspaces", "/api/orgs"} {
		data, status, err := getJSON(ctx, opencodeConsoleBase()+path, headers)
		if err != nil || status != http.StatusOK || data == nil {
			continue
		}
		if id := opencodeFirstOrgID(data); id != "" {
			return id
		}
	}
	return ""
}

func opencodeFirstOrgID(data map[string]any) string {
	// The workspaces call returns a bare array or {workspaces:[...]}; the
	// orgs call returns {orgs:[...]} or a bare array. Both carry id.
	for _, key := range []string{"workspaces", "orgs", "organizations"} {
		if list, ok := data[key].([]any); ok {
			for _, item := range list {
				if m, ok := item.(map[string]any); ok && strVal(m, "id") != "" {
					return strVal(m, "id")
				}
			}
		}
	}
	if strVal(data, "id") != "" {
		return strVal(data, "id")
	}
	return ""
}

// opencodeAccountStatus is the stored OpenCode account state, or
// connected=false when no device-flow connection exists.
type opencodeAccountStatus struct {
	Connected   bool   `json:"connected"`
	OrgID       string `json:"orgId,omitempty"`
	Email       string `json:"email,omitempty"`
	ExpiresAt   string `json:"expiresAt,omitempty"`
	ConnectedAt string `json:"connectedAt,omitempty"`
	Expired     bool   `json:"expired"`
}

// opencodeAccountRow finds the device-flow connection for opencode-server.
// A URL-only opencode-server connection is not an account and is ignored.
func (h *OAuthHandler) opencodeAccountRow() (id string, status opencodeAccountStatus) {
	status = opencodeAccountStatus{}
	if h.Repo == nil || h.Repo.RawDB() == nil {
		return "", status
	}
	rows, err := h.Repo.RawDB().QueryContext(context.Background(),
		"SELECT id, data, createdAt FROM providerConnections WHERE provider = 'opencode-server' AND authType = 'oauth' AND isActive = 1 ORDER BY updatedAt DESC")
	if err != nil {
		return "", status
	}
	defer func() { _ = rows.Close() }()
	for rows.Next() {
		var rowID, raw, createdAt string
		if rows.Scan(&rowID, &raw, &createdAt) != nil {
			continue
		}
		var connMap map[string]any
		if json.Unmarshal([]byte(raw), &connMap) != nil {
			continue
		}
		psd, _ := connMap["providerSpecificData"].(map[string]any)
		if method, _ := psd["authMethod"].(string); method != "device" {
			continue
		}
		access, _ := connMap["accessToken"].(string)
		if strings.TrimSpace(access) == "" {
			continue
		}
		status.Connected = true
		status.OrgID, _ = psd["orgId"].(string)
		status.Email, _ = connMap["email"].(string)
		status.ExpiresAt, _ = connMap["expiresAt"].(string)
		status.ConnectedAt = createdAt
		if status.ExpiresAt != "" {
			if exp, err := time.Parse(time.RFC3339, status.ExpiresAt); err == nil {
				// Same 60s margin as the refresh check: a token inside
				// the margin is already expired for request purposes.
				status.Expired = time.Now().After(exp.Add(-60 * time.Second))
			}
		}
		return rowID, status
	}
	return "", status
}

// HandleOpencodeAccount serves the OpenCode console account endpoint
// (serenhope /api/opencode-account):
//
//   - GET  /api/opencode-account — status (connected, orgId, expiresAt,
//     connectedAt, expired).
//   - POST /api/opencode-account {"action":"start"} — begin the device
//     flow, returns device_code / user_code / verification_uri.
//   - POST /api/opencode-account {"action":"poll","device_code":...} — one
//     poll tick; "authorized" also saves the connection.
//   - POST /api/opencode-account {"action":"logout"} — deletes the stored
//     account connection. URL-only opencode-server connections survive.
func (h *OAuthHandler) HandleOpencodeAccount(w http.ResponseWriter, r *http.Request) {
	if r.Method == http.MethodGet {
		_, status := h.opencodeAccountRow()
		handlerutil.WriteJSON(w, http.StatusOK, status)
		return
	}
	if r.Method != http.MethodPost {
		handlerutil.WriteJSONError(w, http.StatusMethodNotAllowed, "method not allowed")
		return
	}
	body, err := io.ReadAll(io.LimitReader(r.Body, 1<<20))
	if err != nil {
		handlerutil.WriteJSONError(w, http.StatusBadRequest, "failed to read body")
		return
	}
	defer func() { _ = r.Body.Close() }()
	var req struct {
		Action     string         `json:"action"`
		DeviceCode string         `json:"device_code"`
		Devicecode string         `json:"deviceCode"`
		Session    map[string]any `json:"session"`
	}
	if len(body) > 0 {
		if err := json.Unmarshal(body, &req); err != nil {
			handlerutil.WriteJSONError(w, http.StatusBadRequest, "invalid JSON")
			return
		}
	}
	switch strings.ToLower(strings.TrimSpace(req.Action)) {
	case "start":
		out, err := opencodeStart(r.Context())
		if err != nil {
			handlerutil.WriteJSONError(w, http.StatusBadGateway, err.Error())
			return
		}
		out["provider"] = "opencode-server"
		handlerutil.WriteJSON(w, http.StatusOK, out)
	case "poll":
		code := req.DeviceCode
		if code == "" {
			code = req.Devicecode
		}
		if code == "" {
			handlerutil.WriteJSONError(w, http.StatusBadRequest, "missing device_code")
			return
		}
		if req.Session == nil {
			req.Session = map[string]any{}
		}
		tokens, status, errMsg := devicePoll(r.Context(), "opencode-server", code, req.Session)
		if errMsg != "" {
			handlerutil.WriteJSON(w, http.StatusOK, map[string]any{"status": status, "error": errMsg, "provider": "opencode-server"})
			return
		}
		if status != "authorized" || strings.TrimSpace(tokens.access) == "" {
			resp := map[string]any{"status": "pending", "provider": "opencode-server"}
			if tokens.interval > 0 {
				resp["interval"] = tokens.interval
			}
			handlerutil.WriteJSON(w, http.StatusOK, resp)
			return
		}
		conn := h.saveDeviceConnection("opencode-server", tokens)
		orgID, _ := tokens.extra["orgId"].(string)
		handlerutil.WriteJSON(w, http.StatusOK, map[string]any{
			"status": "authorized", "id": conn.id, "connectionId": conn.id,
			"provider": "opencode-server", "name": conn.name, "email": conn.email, "orgId": orgID,
		})
	case "logout":
		if h.Repo == nil || h.Repo.RawDB() == nil {
			handlerutil.WriteJSONError(w, http.StatusInternalServerError, "no repository")
			return
		}
		id, _ := h.opencodeAccountRow()
		if id != "" {
			_, _ = h.Repo.RawDB().ExecContext(r.Context(),
				"DELETE FROM providerConnections WHERE id = ?", id)
		}
		handlerutil.WriteJSON(w, http.StatusOK, map[string]any{"status": "logged_out", "provider": "opencode-server"})
	default:
		handlerutil.WriteJSONError(w, http.StatusBadRequest, "action must be \"start\", \"poll\" or \"logout\"")
	}
}
