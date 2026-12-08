package dashboard

import (
	"net/http"
	"time"

	"zrouterx/proxy/internal/handlerutil"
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
	result, err := h.Repo.GetGatewayActivity(r.Context(), time.Now())
	if err != nil {
		handlerutil.WriteJSONError(w, http.StatusInternalServerError, "Gateway activity unavailable: "+err.Error())
		return
	}
	w.Header().Set("Cache-Control", "no-store")
	handlerutil.WriteJSON(w, http.StatusOK, result)
}
