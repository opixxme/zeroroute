package dashboard

import (
	"net/http"
	"strings"
	"time"

	"zrouterx/proxy/internal/handlerutil"
	"zrouterx/proxy/internal/providers"
)

// HandleGetGatewayOverview returns inventory counts only, never provider
// connection payloads or gateway key secrets.
func (h *DashboardHandler) HandleGetGatewayOverview(w http.ResponseWriter, r *http.Request) {
	result, err := h.Repo.GetGatewayOverview(r.Context())
	if err != nil {
		handlerutil.WriteJSONError(w, http.StatusInternalServerError, "Gateway overview unavailable: "+err.Error())
		return
	}
	w.Header().Set("Cache-Control", "no-store")
	handlerutil.WriteJSON(w, http.StatusOK, result)
}

// HandleGetGatewayActivity is the compact recorded-traffic feed for Dashboard.
// Unlike the detailed Usage feed it does not hydrate connections or API keys.
func (h *DashboardHandler) HandleGetGatewayActivity(w http.ResponseWriter, r *http.Request) {
	window := 24 * time.Hour
	switch r.URL.Query().Get("errorWindow") {
	case "", "24h":
	case "15m":
		window = 15 * time.Minute
	case "1h":
		window = time.Hour
	case "6h":
		window = 6 * time.Hour
	default:
		handlerutil.WriteJSONError(w, http.StatusBadRequest, "errorWindow must be 15m, 1h, 6h or 24h")
		return
	}
	result, err := h.Repo.GetGatewayActivity(r.Context(), time.Now(), window)
	if err != nil {
		handlerutil.WriteJSONError(w, http.StatusInternalServerError, "Gateway activity unavailable: "+err.Error())
		return
	}
	for i := range result.RecentErrors {
		row := &result.RecentErrors[i]
		if row.ProviderID != "" {
			continue
		}
		if meta, ok := providers.GetProviderMeta(strings.ToLower(row.Provider)); ok && meta.Category != providers.CategoryCustom {
			row.ProviderID, row.ProviderName = meta.ID, meta.Name
		}
	}
	w.Header().Set("Cache-Control", "no-store")
	handlerutil.WriteJSON(w, http.StatusOK, result)
}
