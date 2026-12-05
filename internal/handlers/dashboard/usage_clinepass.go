// 9RouterX — ported & modified by https://github.com/yanstd888/ — https://t.me/aiclub_id
// ZRouterX — fork of 9RouterX by yanstd888 (https://github.com/yanstd888/9routerx), maintained by zaiyin (https://github.com/zaiyin/zrouterx)
package dashboard

import (
	"context"
	"fmt"
	"math"
	"net/http"
	"strings"
)

// ClinePass usage fetcher — port of 9capn
// open-sse/services/usage/clinepass.js (getClinepassUsage). ClinePass reports
// its plan windows through the usage-limits endpoint rather than response
// headers, so without this case the tracker showed "Account active. No quota
// limits tracked." for every ClinePass account.
//
// Response shape (verified against app.cline.bot dashboard):
//   { success: true, data: { limits: [{ type, percentUsed, resetsAt }] } }
//   type ∈ five_hour | weekly | monthly

// clinepassUsageURL is a var, not a const, so tests can point it at a stub
// server (same seam as openCodeZenUsageURL).
var clinepassUsageURL = "https://api.cline.bot/api/v1/users/me/plan/usage-limits"

var clinepassWindowLabels = map[string]string{
	"five_hour": "Session (5h)",
	"weekly":    "Weekly (7d)",
	"monthly":   "Monthly",
}

var clinepassWindowOrder = []string{"five_hour", "weekly", "monthly"}

func fetchClinepassUsage(ctx context.Context, accessToken, apiKey string) usageResult {
	const plan = "ClinePass"
	headers := map[string]string{"Accept": "application/json"}
	switch {
	case strings.TrimSpace(apiKey) != "":
		// An API key rides plain Bearer; a WorkOS JWT rides the workos:
		// prefix (clineAuthHeader), the same split the chat path uses.
		headers["Authorization"] = "Bearer " + strings.TrimSpace(apiKey)
	case strings.TrimSpace(accessToken) != "":
		headers["Authorization"] = "Bearer " + clineAuthHeader(accessToken)
	default:
		return usageResult{message: "ClinePass access token or API key not available."}
	}

	status, _, out, err := usageGet(ctx, clinepassUsageURL, headers)
	if err != nil {
		return usageResult{message: fmt.Sprintf("ClinePass usage error: %v", err)}
	}
	switch status {
	case http.StatusUnauthorized, http.StatusForbidden:
		return usageResult{plan: plan, message: "ClinePass authentication expired. Please re-authorize."}
	}
	if status < 200 || status >= 300 {
		return usageResult{plan: plan, message: fmt.Sprintf("ClinePass usage API error (%d).", status)}
	}

	body := usageJSON(out)
	if body == nil {
		return usageResult{message: "ClinePass usage response was not JSON."}
	}
	data, _ := body["data"].(map[string]any)
	limits, _ := data["limits"].([]any)
	byType := make(map[string]map[string]any, len(limits))
	for _, item := range limits {
		entry, ok := item.(map[string]any)
		if !ok {
			continue
		}
		typ, _ := entry["type"].(string)
		if _, known := clinepassWindowLabels[typ]; !known {
			continue
		}
		byType[typ] = entry
	}

	quotas := make(map[string]any, len(byType))
	for _, typ := range clinepassWindowOrder {
		entry, ok := byType[typ]
		if !ok {
			continue
		}
		percent, ok := usageFiniteNum(entry["percentUsed"])
		if !ok {
			continue
		}
		used := math.Max(0, math.Min(100, percent))
		quota := map[string]any{
			"used":                used,
			"total":               float64(100),
			"remaining":           100 - used,
			"remainingPercentage": 100 - used,
			"resetAt":             nil,
			"unlimited":           false,
		}
		if reset := usageResetTime(entry["resetsAt"]); reset != "" {
			quota["resetAt"] = reset
		}
		quotas[clinepassWindowLabels[typ]] = quota
	}
	if len(quotas) == 0 {
		return usageResult{
			plan:    plan,
			message: "ClinePass connected. No usage limits reported for this plan.",
			quotas:  map[string]any{},
		}
	}
	return usageResult{plan: plan, quotas: quotas}
}
