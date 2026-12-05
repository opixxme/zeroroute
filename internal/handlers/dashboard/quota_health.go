// 9RouterX — this file is part of a port maintained by https://github.com/yanstd888/ — https://t.me/aiclub_id
// ZRouterX — fork of 9RouterX by yanstd888 (https://github.com/yanstd888/9routerx), maintained by zaiyin (https://github.com/zaiyin/zrouterx)
package dashboard

import (
	"net/http"
	"strings"

	"zrouterx/proxy/internal/handlerutil"
)

// maxAccountHealthIDs caps one health read: the tracker polls the visible
// page (20 rows), so 200 leaves headroom without letting a crafted query fan
// the response out to every connection at once.
const maxAccountHealthIDs = 200

// HandleGetAccountHealth handles GET /api/quota/health?ids=a,b,c — the
// per-account health monitor (port of n9router's account-health.json).
// Returns the stored last-100-outcomes window per requested connection id;
// ids without a recorded window are absent from the map.
func (h *DashboardHandler) HandleGetAccountHealth(w http.ResponseWriter, r *http.Request) {
	raw := strings.TrimSpace(r.URL.Query().Get("ids"))
	if raw == "" {
		handlerutil.WriteJSON(w, http.StatusOK, map[string]any{"health": map[string]any{}})
		return
	}
	var ids []string
	for _, id := range strings.Split(raw, ",") {
		if id = strings.TrimSpace(id); id != "" {
			ids = append(ids, id)
		}
	}
	if len(ids) > maxAccountHealthIDs {
		ids = ids[:maxAccountHealthIDs]
	}
	health, err := h.Repo.GetAccountHealth(ids)
	if err != nil {
		handlerutil.WriteJSONError(w, http.StatusInternalServerError, err.Error())
		return
	}
	handlerutil.WriteJSON(w, http.StatusOK, map[string]any{"health": health})
}
