// 9RouterX — ported & modified by https://github.com/yanstd888/ — https://t.me/aiclub_id
// ZRouterX — fork of 9RouterX by yanstd888 (https://github.com/yanstd888/9routerx), maintained by zaiyin (https://github.com/zaiyin/zrouterx)
package dashboard

import (
	"context"
	"fmt"
	"io"
	"net/http"
	"strings"
	"sync"
	"time"

	json "encoding/json/v2"

	"zrouterx/proxy/internal/handlerutil"
	"zrouterx/proxy/internal/models"
)

// ZCode bonus vouchers (port of serenhope's zcodeClaimService +
// /api/providers/glm/bonus route). Preview lists the promotional plans
// claimable for a ZCode / GLM account; claim redeems one plan for that
// account. The wire contract — endpoints, headers, envelope codes — is the
// reference's; the transport reuses the dashboard usage helpers
// (usageGet/usagePost over usageHTTPClient) and the device id reuses
// zcodeDeviceMid, so no second HTTP client or second machine-id scheme is
// introduced.
//
// The reference's headless-browser captcha solver is deliberately NOT
// ported: it shells out to a Playwright install at a hardcoded host path,
// which cannot run inside this gateway. When the claim endpoint answers
// 3007 the handler instead returns verifyRequired with the ZCode site and
// app deep link, so the operator verifies in the ZCode app and retries.
//
// One deliberate divergence from the reference route: a parsed claim
// outcome (success, already-claimed, exhausted, captcha-required, or any
// other upstream code) always answers HTTP 200 with the structured result.
// The reference answers 400 for its ok:false results, but this dashboard's
// client (web/src/api/client.ts request()) throws on any non-2xx and keeps
// only the error message — the verifyRequired payload would never reach
// the UI. Request-level failures (unknown connection, missing token or
// plan, transport error) still answer 4xx/5xx.

const (
	// zcodeBonusAppVersion is the ZCode client version the billing endpoints
	// expect in the User-Agent and X-ZCode-App-Version headers.
	zcodeBonusAppVersion = "3.16.3"
	zcodeBonusPlatform   = "linux-x64"
	zcodeBonusUserAgent  = "ZCode/" + zcodeBonusAppVersion

	zcodeBonusPreviewPath = "/api/v1/zcode-plan/billing/preview"
	zcodeBonusClaimPath   = "/api/v1/zcode-plan/billing/claim"

	// zcodeBonusVerifyURL / zcodeBonusAppDeepLink are handed to the operator
	// when a claim needs Aliyun verification (code 3007): the challenge can
	// only be completed inside the ZCode app, never by this gateway.
	zcodeBonusVerifyURL    = "https://zcode.z.ai"
	zcodeBonusAppDeepLink  = "zcode://"
	zcodeBonusNoCampaign   = "No promotional campaign currently active."
	zcodeBonusNoAccountMsg = "No connected ZCode / GLM account found."
)

// zcodeBonusFamily is the provider family the reference route accepts:
// ZCode's own lane plus the GLM lanes whose connections carry the same
// ZCode plan JWT (see internal/handlers/oauth/glm.go).
var zcodeBonusFamily = map[string]bool{"glm": true, "zcode": true, "zc": true}

// zcodeBonusPlan is one claimable promotional plan, mapped from the
// preview payload's plans[] (or previews[]) entries.
type zcodeBonusPlan struct {
	PlanID      string  `json:"planId"`
	Name        string  `json:"name"`
	Description string  `json:"description"`
	Priority    float64 `json:"priority"`
	Status      string  `json:"status"`
	Grants      float64 `json:"grants"`
	StartsAt    string  `json:"startsAt,omitempty"`
	EndsAt      string  `json:"endsAt,omitempty"`
}

// zcodeBonusClaimResult is the claim outcome the dashboard renders. Code is
// the upstream envelope code (0 on success); AlreadyClaimed marks 1003;
// VerifyRequired marks 3007, in which case VerifyURL/AppDeepLink tell the
// operator where to complete the challenge.
type zcodeBonusClaimResult struct {
	OK             bool           `json:"ok"`
	Code           int            `json:"code"`
	Message        string         `json:"message,omitempty"`
	Error          string         `json:"error,omitempty"`
	AlreadyClaimed bool           `json:"alreadyClaimed,omitempty"`
	Plan           map[string]any `json:"plan,omitempty"`
	VerifyRequired bool           `json:"verifyRequired,omitempty"`
	VerifyURL      string         `json:"verifyUrl,omitempty"`
	AppDeepLink    string         `json:"appDeepLink,omitempty"`
}

var (
	zcodeBonusClaimMu       sync.Mutex
	zcodeBonusClaimInFlight = make(map[string]bool)
)

// zcodeBonusHeaders is the header face the billing endpoints expect: the
// ZCode client identity plus the per-connection device id.
func zcodeBonusHeaders(token, deviceID string) map[string]string {
	return map[string]string{
		"Authorization":       "Bearer " + strings.TrimSpace(token),
		"User-Agent":          zcodeBonusUserAgent,
		"X-Device-Mid":        zcodeDeviceMid(deviceID),
		"X-ZCode-App-Version": zcodeBonusAppVersion,
		"X-Platform":          zcodeBonusPlatform,
		"Accept":              "application/json",
	}
}

// getZCodeBonusPlans fetches the claimable plans for one ZCode session JWT.
// It returns noCampaign=true (with no error and no plans) when the preview
// endpoint answers 404 — the reference's "no campaign" signal, not a
// failure. The 10s timeout is the reference's preview budget; usageDo adds
// its own 15s ceiling, so the shorter of the two wins.
func getZCodeBonusPlans(ctx context.Context, token, deviceID string) (plans []zcodeBonusPlan, noCampaign bool, err error) {
	plans = []zcodeBonusPlan{}
	if strings.TrimSpace(token) == "" {
		return plans, false, fmt.Errorf("no token provided")
	}
	ctx, cancel := context.WithTimeout(ctx, 10*time.Second)
	defer cancel()
	url := zcodeBillingOrigin + zcodeBonusPreviewPath + "?app_version=" + zcodeBonusAppVersion + "&platform=" + zcodeBonusPlatform
	status, _, out, err := usageGet(ctx, url, zcodeBonusHeaders(token, deviceID))
	if err != nil {
		return plans, false, err
	}
	if status == http.StatusNotFound {
		return plans, true, nil
	}
	if status < 200 || status >= 300 {
		return plans, false, fmt.Errorf("Preview returned HTTP %d", status)
	}
	env := usageJSON(out)
	if env == nil {
		return plans, false, fmt.Errorf("preview response was not JSON")
	}
	code, ok := zcodeBonusCode(env["code"])
	if !ok || (code != 0 && code != 200) {
		msg := usageStr(env["msg"])
		if msg == "" {
			msg = fmt.Sprintf("ZCode error code %d", code)
		}
		return plans, false, fmt.Errorf("%s", msg)
	}
	data, _ := env["data"].(map[string]any)
	return parseZCodeBonusPlans(data), false, nil
}

// parseZCodeBonusPlans maps the preview payload's plans[] — falling back to
// previews[] the way the reference does — onto the dashboard plan shape.
func parseZCodeBonusPlans(data map[string]any) []zcodeBonusPlan {
	plans := []zcodeBonusPlan{}
	if data == nil {
		return plans
	}
	rows, _ := data["plans"].([]any)
	if len(rows) == 0 {
		rows, _ = data["previews"].([]any)
	}
	for _, row := range rows {
		p, ok := row.(map[string]any)
		if !ok {
			continue
		}
		planID := firstNonEmptyStr(usageStr(p["plan_id"]), usageStr(p["id"]))
		if planID == "" {
			continue
		}
		status := usageStr(p["status"])
		if status == "" {
			status = "available"
		}
		plans = append(plans, zcodeBonusPlan{
			PlanID:      planID,
			Name:        firstNonEmptyStr(usageStr(p["name"]), usageStr(p["title"]), planID),
			Description: usageStr(p["description"]),
			Priority:    usageNum(p["priority"], 0),
			Status:      status,
			Grants:      usageNum(p["grants"], usageNum(p["grant_units"], 0)),
			StartsAt:    zcodeBonusTime(p["starts_at"]),
			EndsAt:      zcodeBonusTime(p["ends_at"]),
		})
	}
	return plans
}

// zcodeBonusTime normalises a plan window bound: epoch seconds/millis and
// ISO strings become RFC3339 UTC (usageResetTime), anything else passes
// through as-is, and a missing bound stays "".
func zcodeBonusTime(v any) string {
	if s := usageResetTime(v); s != "" {
		return s
	}
	return usageStr(v)
}

// zcodeBonusCode reads the {code,msg,data} envelope code, accepting the
// numeric and numeric-string spellings.
func zcodeBonusCode(v any) (int, bool) {
	f, ok := usageFiniteNum(v)
	if !ok {
		return 0, false
	}
	return int(f), true
}

// claimZCodeBonusPlan redeems one plan for a ZCode session JWT. The result
// carries every upstream outcome code the reference distinguishes (0/200
// success, 1003 already claimed, 1005 exhausted, 3007 captcha required);
// only a transport failure or an unparsable reply comes back as an error.
func claimZCodeBonusPlan(ctx context.Context, token, planID, deviceID, captchaParam string) (zcodeBonusClaimResult, error) {
	if strings.TrimSpace(token) == "" {
		return zcodeBonusClaimResult{}, fmt.Errorf("no token provided")
	}
	if strings.TrimSpace(planID) == "" {
		return zcodeBonusClaimResult{}, fmt.Errorf("plan ID is required")
	}
	headers := zcodeBonusHeaders(token, deviceID)
	headers["Content-Type"] = "application/json"
	if strings.TrimSpace(captchaParam) != "" {
		headers["X-Aliyun-Captcha-Verify-Param"] = strings.TrimSpace(captchaParam)
	}
	status, body, err := usagePost(ctx, zcodeBillingOrigin+zcodeBonusClaimPath, map[string]any{"plan_id": strings.TrimSpace(planID)}, headers)
	if err != nil {
		return zcodeBonusClaimResult{}, err
	}
	if body == nil {
		return zcodeBonusClaimResult{}, fmt.Errorf("claim response was not JSON")
	}
	code, ok := zcodeBonusCode(body["code"])
	if !ok {
		return zcodeBonusClaimResult{}, fmt.Errorf("Claim failed with HTTP %d", status)
	}
	msg := usageStr(body["msg"])
	switch code {
	case 0, 200:
		result := zcodeBonusClaimResult{OK: true, Code: 0, Message: "Bonus plan successfully claimed!"}
		if data, _ := body["data"].(map[string]any); data != nil {
			if plan, _ := data["plan"].(map[string]any); plan != nil {
				result.Plan = plan
			}
		}
		return result, nil
	case 1003:
		return zcodeBonusClaimResult{
			OK: true, Code: 1003, AlreadyClaimed: true,
			Message: "This bonus plan has already been claimed for your account.",
		}, nil
	case 1005:
		return zcodeBonusClaimResult{
			OK: false, Code: 1005,
			Error: "Quota for this campaign has been exhausted.",
		}, nil
	case 3007:
		return zcodeBonusClaimResult{
			OK: false, Code: 3007,
			Error:          "Aliyun verification challenge required.",
			VerifyRequired: true,
			VerifyURL:      zcodeBonusVerifyURL,
			AppDeepLink:    zcodeBonusAppDeepLink,
		}, nil
	default:
		if msg == "" {
			msg = fmt.Sprintf("Claim failed with HTTP %d", status)
		}
		return zcodeBonusClaimResult{OK: false, Code: code, Error: msg}, nil
	}
}

// zcodeBonusCredentials resolves the token and device id for one connection,
// following the precedence fetchProviderUsage uses for the zcode lane
// (zcodeJwtToken, zaiBusinessToken, accessToken, apiKey) and the device id
// the usage fetcher and the executor read (deviceId, with the reference's
// machineId key as fallback).
func zcodeBonusCredentials(conn *models.ProviderConnection) (token, deviceID string) {
	var data map[string]any
	if conn != nil && conn.Data != "" {
		_ = json.Unmarshal([]byte(conn.Data), &data)
	}
	accessToken, apiKey, psd := usageCreds(data)
	token = firstNonEmptyStr(psdStr(psd, "zcodeJwtToken"), psdStr(psd, "zaiBusinessToken"), accessToken, apiKey)
	deviceID = psdStr(psd, "deviceId", "machineId")
	return token, deviceID
}

// zcodeBonusAccountName names a connection the way the reference does: its
// stored name, else its email, else "ZCode Account".
func zcodeBonusAccountName(conn *models.ProviderConnection) string {
	if conn == nil {
		return "ZCode Account"
	}
	if conn.Name != nil && strings.TrimSpace(*conn.Name) != "" {
		return strings.TrimSpace(*conn.Name)
	}
	if conn.Email != nil && strings.TrimSpace(*conn.Email) != "" {
		return strings.TrimSpace(*conn.Email)
	}
	return "ZCode Account"
}

// zcodeBonusConnections lists the active connections in the ZCode family,
// in rotation order.
func (h *DashboardHandler) zcodeBonusConnections() ([]*models.ProviderConnection, error) {
	all, err := h.Repo.GetProviderConnections("", true)
	if err != nil {
		return nil, err
	}
	out := make([]*models.ProviderConnection, 0, len(all))
	for _, conn := range all {
		if conn != nil && zcodeBonusFamily[conn.Provider] {
			out = append(out, conn)
		}
	}
	return out, nil
}

func zcodeBonusError(w http.ResponseWriter, status int, message string) {
	handlerutil.WriteJSON(w, status, map[string]any{"ok": false, "error": message})
}

// HandleGetZCodeBonus handles GET /api/providers/glm/bonus.
//
// Without ?connectionId= it mirrors the reference: every connected ZCode /
// GLM account is previewed and the accounts with claimable plans are
// listed under "available". With ?connectionId= only that connection is
// previewed — the shape the quota-tracker's per-row Bonus button uses —
// and its entry is always present (empty plans + message when no campaign
// is active), so the UI can tell "no campaign" apart from an error.
func (h *DashboardHandler) HandleGetZCodeBonus(w http.ResponseWriter, r *http.Request) {
	connID := strings.TrimSpace(r.URL.Query().Get("connectionId"))
	if connID != "" {
		conn, err := h.Repo.GetProviderConnectionByID(connID)
		if err != nil {
			zcodeBonusError(w, http.StatusInternalServerError, err.Error())
			return
		}
		if conn == nil {
			zcodeBonusError(w, http.StatusNotFound, "ZCode connection not found")
			return
		}
		if !zcodeBonusFamily[conn.Provider] {
			zcodeBonusError(w, http.StatusBadRequest, "Bonus vouchers are only available for ZCode / GLM connections.")
			return
		}
		token, deviceID := zcodeBonusCredentials(conn)
		if token == "" {
			zcodeBonusError(w, http.StatusBadRequest, "No valid ZCode token on this connection")
			return
		}
		plans, _, err := getZCodeBonusPlans(r.Context(), token, deviceID)
		if err != nil {
			zcodeBonusError(w, http.StatusBadGateway, err.Error())
			return
		}
		entry := map[string]any{
			"connectionId": conn.ID,
			"accountName":  zcodeBonusAccountName(conn),
			"plans":        plans,
		}
		resp := map[string]any{"ok": true, "hasConnectedAccount": true, "available": []any{entry}}
		if len(plans) == 0 {
			entry["message"] = zcodeBonusNoCampaign
			resp["message"] = zcodeBonusNoCampaign
		}
		handlerutil.WriteJSON(w, http.StatusOK, resp)
		return
	}

	conns, err := h.zcodeBonusConnections()
	if err != nil {
		zcodeBonusError(w, http.StatusInternalServerError, err.Error())
		return
	}
	if len(conns) == 0 {
		handlerutil.WriteJSON(w, http.StatusOK, map[string]any{
			"ok": true, "hasConnectedAccount": false,
			"plans": []any{}, "message": zcodeBonusNoAccountMsg,
		})
		return
	}
	available := []any{}
	for _, conn := range conns {
		token, deviceID := zcodeBonusCredentials(conn)
		if token == "" {
			continue
		}
		plans, noCampaign, err := getZCodeBonusPlans(r.Context(), token, deviceID)
		if err != nil || noCampaign || len(plans) == 0 {
			continue
		}
		available = append(available, map[string]any{
			"connectionId": conn.ID,
			"accountName":  zcodeBonusAccountName(conn),
			"plans":        plans,
		})
	}
	resp := map[string]any{"ok": true, "hasConnectedAccount": true, "available": available}
	if len(available) == 0 {
		resp["message"] = zcodeBonusNoCampaign
	}
	handlerutil.WriteJSON(w, http.StatusOK, resp)
}

// HandleClaimZCodeBonus handles POST /api/providers/glm/bonus.
//
// Body: {"plan_id": "...", "connectionId": "<optional>", "captchaVerifyParam":
// "<optional>"}. "planId" and "captchaParam" are accepted as aliases. Without
// connectionId the first ZCode-family connection in rotation order is used,
// matching the reference. A claim already in flight for the same connection
// and plan answers 409 instead of double-submitting.
func (h *DashboardHandler) HandleClaimZCodeBonus(w http.ResponseWriter, r *http.Request) {
	raw, err := io.ReadAll(io.LimitReader(r.Body, 8*1024))
	if err != nil {
		zcodeBonusError(w, http.StatusBadRequest, "failed to read request body")
		return
	}
	var body struct {
		PlanID             string `json:"plan_id"`
		PlanIDAlt          string `json:"planId"`
		ConnectionID       string `json:"connectionId"`
		CaptchaVerifyParam string `json:"captchaVerifyParam"`
		CaptchaParam       string `json:"captchaParam"`
	}
	if len(raw) > 0 {
		if uerr := json.Unmarshal(raw, &body); uerr != nil {
			zcodeBonusError(w, http.StatusBadRequest, "invalid JSON body")
			return
		}
	}
	planID := firstNonEmptyStr(strings.TrimSpace(body.PlanID), strings.TrimSpace(body.PlanIDAlt))
	captchaParam := firstNonEmptyStr(strings.TrimSpace(body.CaptchaVerifyParam), strings.TrimSpace(body.CaptchaParam))
	connID := strings.TrimSpace(body.ConnectionID)

	var target *models.ProviderConnection
	if connID != "" {
		conn, err := h.Repo.GetProviderConnectionByID(connID)
		if err != nil {
			zcodeBonusError(w, http.StatusInternalServerError, err.Error())
			return
		}
		if conn == nil || !zcodeBonusFamily[conn.Provider] {
			zcodeBonusError(w, http.StatusNotFound, "ZCode connection not found")
			return
		}
		target = conn
	} else {
		conns, err := h.zcodeBonusConnections()
		if err != nil {
			zcodeBonusError(w, http.StatusInternalServerError, err.Error())
			return
		}
		if len(conns) > 0 {
			target = conns[0]
		}
	}
	if target == nil {
		zcodeBonusError(w, http.StatusNotFound, "ZCode connection not found")
		return
	}
	token, deviceID := zcodeBonusCredentials(target)
	if token == "" {
		zcodeBonusError(w, http.StatusBadRequest, "No valid ZCode token on this connection")
		return
	}
	if planID == "" {
		zcodeBonusError(w, http.StatusBadRequest, "Plan ID is required")
		return
	}

	claimKey := target.ID + "|" + planID
	zcodeBonusClaimMu.Lock()
	if zcodeBonusClaimInFlight[claimKey] {
		zcodeBonusClaimMu.Unlock()
		zcodeBonusError(w, http.StatusConflict, "A bonus claim is already in progress for this connection and plan.")
		return
	}
	zcodeBonusClaimInFlight[claimKey] = true
	zcodeBonusClaimMu.Unlock()
	defer func() {
		zcodeBonusClaimMu.Lock()
		delete(zcodeBonusClaimInFlight, claimKey)
		zcodeBonusClaimMu.Unlock()
	}()

	result, err := claimZCodeBonusPlan(r.Context(), token, planID, deviceID, captchaParam)
	if err != nil {
		zcodeBonusError(w, http.StatusBadGateway, err.Error())
		return
	}
	handlerutil.WriteJSON(w, http.StatusOK, result)
}
