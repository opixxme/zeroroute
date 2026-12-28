// 9RouterX — derived from the work of https://github.com/yanstd888/ — port and modifications by the maintainers — https://t.me/aiclub_id
// ZRouterX — fork of 9RouterX by yanstd888 (https://github.com/yanstd888/9routerx), maintained by zaiyin (https://github.com/zaiyin/zrouterx)
package dashboard

import (
	"net/http"
	"time"

	"zrouterx/proxy/internal/handlerutil"
	"zrouterx/proxy/internal/quota"
)

// HandleGetApiKeyTokenQuotaUsage handles GET /api/keys/{id}/token-quota-usage.
//
// It reports the live rolling token quota usage the Endpoint page renders —
// the ceiling, the sliding window, the tokens spent inside that window
// right now, and when the window next rolls — read from the same ledger
// the data plane enforces, so the numbers the operator sees are the window
// a request is actually judged against. A key with no rolling quota
// configured answers its ceiling as 0 and usage as 0, not an error: the
// dashboard renders no bar for it.
func (h *DashboardHandler) HandleGetApiKeyTokenQuotaUsage(w http.ResponseWriter, r *http.Request) {
	id := getURLParam(r, "id")
	if id == "" {
		handlerutil.WriteJSONError(w, http.StatusBadRequest, "missing apiKey id")
		return
	}
	existing, err := h.Repo.GetApiKeyByID(id)
	if err != nil {
		handlerutil.WriteJSONError(w, http.StatusInternalServerError, err.Error())
		return
	}
	if existing == nil {
		handlerutil.WriteJSONError(w, http.StatusNotFound, "api key not found")
		return
	}
	used, err := h.Repo.GetRollingTokenUsageByID(r.Context(), id)
	if err != nil {
		handlerutil.WriteJSONError(w, http.StatusInternalServerError, err.Error())
		return
	}
	window := existing.RollingTokenQuotaWindow
	resetAt := ""
	if quota.IsValidWindow(window) {
		if resolved := quota.ResolveWindow(window, time.Now()); !resolved.ResetAt.IsZero() {
			resetAt = resolved.ResetAt.UTC().Format(time.RFC3339)
		}
	}
	handlerutil.WriteJSON(w, http.StatusOK, map[string]any{
		"id":                      id,
		"rollingTokenQuota":       intOrZero(existing.RollingTokenQuota),
		"rollingTokenQuotaWindow": window,
		"usage":                   used,
		"resetAt":                 resetAt,
	})
}
