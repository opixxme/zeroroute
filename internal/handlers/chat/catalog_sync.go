// 9RouterX — source port and modifications by https://github.com/yanstd888/ — https://t.me/aiclub_id
// ZRouterX — fork of 9RouterX by yanstd888 (https://github.com/yanstd888/9routerx), maintained by zaiyin (https://github.com/zaiyin/zrouterx)
package chat

import (
	"net/http"

	"zrouterx/proxy/internal/handlerutil"
	"zrouterx/proxy/internal/providers"
)

// HandleCatalogSyncStatus returns current models.dev sync status (GET /api/models/catalog-sync).
func (h *ChatHandler) HandleCatalogSyncStatus(w http.ResponseWriter, r *http.Request) {
	state := providers.GetCatalogState()
	handlerutil.WriteJSON(w, http.StatusOK, map[string]any{
		"running":    state.Running,
		"lastSync":   state.LastSync,
		"lastError":  state.LastError,
		"etag":       state.ETag,
		"modelCount": state.ModelCount,
		"url":        providers.ModelsDevCatalogURL,
		"intervalMs": providers.CatalogSyncInterval.Milliseconds(),
	})
}

// HandleCatalogSyncTrigger triggers a manual catalog sync (POST /api/models/catalog-sync).
func (h *ChatHandler) HandleCatalogSyncTrigger(w http.ResponseWriter, r *http.Request) {
	err := providers.SyncModelCatalog(r.Context(), h.Client, "")
	if err != nil {
		handlerutil.WriteJSONError(w, http.StatusServiceUnavailable, err.Error())
		return
	}
	state := providers.GetCatalogState()
	handlerutil.WriteJSON(w, http.StatusOK, map[string]any{
		"success": true,
		"result": map[string]any{
			"syncedAt":   state.LastSync,
			"modelCount": state.ModelCount,
		},
	})
}
