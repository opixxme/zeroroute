// 9RouterX — source port and modifications by https://github.com/yanstd888/ — https://t.me/aiclub_id
// ZRouterX — fork of 9RouterX by yanstd888 (https://github.com/yanstd888/9routerx), maintained by zaiyin (https://github.com/zaiyin/zrouterx)
package dashboard

import (
	"encoding/json"
	"io"
	"net/http"
	"strings"

	"zrouterx/proxy/internal/handlerutil"
	"zrouterx/proxy/internal/proxyfitness"
)

// Proxy-pool fitness endpoints — port of the MIBP fork's
// /api/proxy-pools/fitness routes (mhiqrambg/9router-mibp-version).
// The registry is in-memory and advisory: these endpoints only read it,
// clear marks, or switch filtering on/off. A restart drops every mark.

// HandleGetProxyPoolFitness handles GET /api/proxy-pools/fitness.
// Returns { enabled, pools: { [poolId]: { [scope]: { until, reason } } } }.
func (h *DashboardHandler) HandleGetProxyPoolFitness(w http.ResponseWriter, r *http.Request) {
	handlerutil.WriteJSON(w, http.StatusOK, map[string]any{
		"enabled": proxyfitness.Enabled(),
		"pools":   proxyfitness.Snapshot(),
	})
}

// HandleClearProxyPoolFitness handles POST /api/proxy-pools/fitness/clear.
// Body: { poolId?: string, scope?: string, provider?: string }.
//   - poolId + scope clears one mark; poolId alone clears every mark on it.
//   - provider alone clears every mark scoped to that provider.
//   - an empty body clears every mark.
func (h *DashboardHandler) HandleClearProxyPoolFitness(w http.ResponseWriter, r *http.Request) {
	var body struct {
		PoolID   string `json:"poolId"`
		Scope    string `json:"scope"`
		Provider string `json:"provider"`
	}
	if raw, err := io.ReadAll(r.Body); err == nil && len(raw) > 0 {
		_ = json.Unmarshal(raw, &body)
	}
	poolID := strings.TrimSpace(body.PoolID)
	scope := strings.TrimSpace(body.Scope)
	provider := strings.TrimSpace(body.Provider)
	switch {
	case poolID != "":
		proxyfitness.Clear(poolID, scope)
	case provider != "":
		proxyfitness.ClearAll(provider)
	default:
		proxyfitness.ClearAll("")
	}
	handlerutil.WriteJSON(w, http.StatusOK, map[string]any{"ok": true})
}

// HandleSetProxyPoolFitnessConfig handles POST /api/proxy-pools/fitness/config.
// Body: { enabled: bool }. Disabling stops filtering (and marking) until
// re-enabled; marks recorded earlier are kept.
func (h *DashboardHandler) HandleSetProxyPoolFitnessConfig(w http.ResponseWriter, r *http.Request) {
	var body struct {
		Enabled *bool `json:"enabled"`
	}
	if raw, err := io.ReadAll(r.Body); err != nil || len(raw) == 0 {
		handlerutil.WriteJSONError(w, http.StatusBadRequest, "missing request body")
		return
	} else if err := json.Unmarshal(raw, &body); err != nil || body.Enabled == nil {
		handlerutil.WriteJSONError(w, http.StatusBadRequest, "body must carry {\"enabled\": bool}")
		return
	}
	proxyfitness.SetEnabled(*body.Enabled)
	handlerutil.WriteJSON(w, http.StatusOK, map[string]any{"ok": true, "enabled": proxyfitness.Enabled()})
}
