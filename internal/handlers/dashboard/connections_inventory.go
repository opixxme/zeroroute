package dashboard

import (
	"net/http"

	"zrouterx/proxy/internal/db"
	"zrouterx/proxy/internal/handlerutil"
)

// HandleGetConnectionSummary returns only aggregate operational metadata.
func (h *DashboardHandler) HandleGetConnectionSummary(w http.ResponseWriter, r *http.Request) {
	summary, err := h.Repo.GetConnectionSummary(r.Context())
	if err != nil {
		handlerutil.WriteJSONError(w, http.StatusInternalServerError, err.Error())
		return
	}
	handlerutil.WriteJSON(w, http.StatusOK, summary)
}

// HandleGetConnectionPage applies provider/search/status filters before LIMIT;
// only the bounded page is unsealed and passed through the existing sanitizer.
func (h *DashboardHandler) HandleGetConnectionPage(w http.ResponseWriter, r *http.Request) {
	q := r.URL.Query()
	result, err := h.Repo.GetConnectionPage(r.Context(), db.ConnectionPageOptions{
		Provider: q.Get("provider"), Search: q.Get("search"), Sort: q.Get("sort"),
		Page: parsePositiveIntQuery(q.Get("page"), 1), PageSize: parsePositiveIntQuery(q.Get("pageSize"), 50),
	})
	if err != nil {
		handlerutil.WriteJSONError(w, http.StatusInternalServerError, err.Error())
		return
	}
	connections := make([]map[string]any, 0, len(result.Connections))
	for _, conn := range result.Connections {
		safe := sanitizeProviderConnection(conn)
		safe["priorityPosition"] = result.PriorityPositions[conn.ID]
		connections = append(connections, safe)
	}
	handlerutil.WriteJSON(w, http.StatusOK, map[string]any{"connections": connections, "pagination": result.Pagination})
}
