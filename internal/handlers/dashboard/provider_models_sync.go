// 9RouterX — source port and modifications by https://github.com/yanstd888/ — https://t.me/aiclub_id
// ZRouterX — fork of 9RouterX by yanstd888 (https://github.com/yanstd888/9routerx), maintained by zaiyin (https://github.com/zaiyin/zrouterx)
package dashboard

import (
	"context"
	"fmt"
	"io"
	"net/http"
	"strings"
	"time"

	json "encoding/json/v2"

	"zrouterx/proxy/internal/handlerutil"
	"zrouterx/proxy/internal/log"
	"zrouterx/proxy/internal/providers"
	"zrouterx/proxy/internal/proxy"
)

// syncCatalogFetch fetches one provider catalog and returns the free models
// in it. A variable (not a direct call) so handler tests can stub the
// network without touching the registry — the same pattern as
// connectionProbeDo — keeping the unit suite offline per §5.C.
var syncCatalogFetch = func(ctx context.Context, url string) ([]providers.SyncedModel, error) {
	client := &http.Client{
		Timeout:   30 * time.Second,
		Transport: proxy.NewFallbackTransport(http.DefaultTransport),
	}
	return providers.FetchOpencodeFreeCatalog(ctx, client, url)
}

// HandleSyncProviderCatalog handles POST /api/providers/{id}/sync-models.
//
// It reads the provider's upstream catalog (the ModelsFetcher the registry
// already declares for it — opencode's is the Zen /v1/models feed) and stores
// the free models as that provider's effective model list, replacing the
// shipped list until the sync is cleared. Unlike POST /api/models/sync, which
// only revives deprecation badges for providers with connections, this needs
// no connection at all: a keyless provider's catalog is public.
//
// A catalog that yields no free models is never stored: an empty list would
// wipe the provider's models on a transient upstream outage.
//
// The request body is optional and carries the preview flow (VansRouter
// v0.92.1): `{"preview": true}` returns the fetched model ids WITHOUT
// storing anything, so the dashboard can show what an import would bring in
// and let the operator pick; `{"models": [...]}` then stores only the
// chosen ids, intersected with a fresh fetch — an id the upstream no longer
// publishes is dropped and reported, never stored blind.
func (h *DashboardHandler) HandleSyncProviderCatalog(w http.ResponseWriter, r *http.Request) {
	provider := getURLParam(r, "id")
	if provider == "" {
		handlerutil.WriteJSONError(w, http.StatusBadRequest, "missing provider id")
		return
	}
	canonical := providers.ResolveAlias(provider)
	meta, ok := providers.ProviderRegistry[canonical]
	if !ok {
		handlerutil.WriteJSONError(w, http.StatusNotFound, "unknown provider: "+provider)
		return
	}
	fetcher := meta.ModelsFetcher
	if fetcher == nil || fetcher.URL == "" {
		handlerutil.WriteJSONError(w, http.StatusBadRequest, "provider has no upstream catalog to sync from")
		return
	}
	var req struct {
		Preview bool     `json:"preview"`
		Models  []string `json:"models"`
	}
	if raw, err := io.ReadAll(io.LimitReader(r.Body, 1<<20)); err == nil && len(raw) > 0 {
		if err := json.Unmarshal(raw, &req); err != nil {
			handlerutil.WriteJSONError(w, http.StatusBadRequest, "invalid JSON")
			return
		}
	}
	var models []providers.SyncedModel
	var err error
	switch fetcher.Type {
	case "opencode-free":
		models, err = syncCatalogFetch(r.Context(), fetcher.URL)
	default:
		handlerutil.WriteJSONError(w, http.StatusBadRequest, "catalog type "+fetcher.Type+" is not supported for sync yet")
		return
	}
	if err != nil {
		log.Warn("models-sync", "catalog sync fetch failed", "provider", canonical, "error", err)
		handlerutil.WriteJSONError(w, http.StatusBadGateway, "failed to fetch upstream catalog: "+err.Error())
		return
	}
	if len(models) == 0 {
		handlerutil.WriteJSONError(w, http.StatusBadGateway, "upstream catalog returned no free models")
		return
	}
	ids := make([]string, len(models))
	for i, m := range models {
		ids[i] = m.ID
	}
	if req.Preview {
		handlerutil.WriteJSON(w, http.StatusOK, map[string]any{
			"success":  true,
			"provider": canonical,
			"models":   ids,
			"total":    len(ids),
			"source":   fetcher.URL,
			"preview":  true,
		})
		return
	}
	selected := len(models)
	dropped := 0
	if len(req.Models) > 0 {
		want := make(map[string]bool, len(req.Models))
		for _, id := range req.Models {
			want[strings.TrimSpace(id)] = true
		}
		have := make(map[string]bool, len(models))
		for _, m := range models {
			have[m.ID] = true
		}
		for id := range want {
			if !have[id] {
				dropped++
			}
		}
		kept := models[:0]
		for _, m := range models {
			if want[m.ID] {
				kept = append(kept, m)
			}
		}
		if len(kept) == 0 {
			handlerutil.WriteJSONError(w, http.StatusBadRequest, "none of the selected models are in the upstream catalog")
			return
		}
		models = kept
		selected = len(kept)
		ids = ids[:0]
		for _, m := range models {
			ids = append(ids, m.ID)
		}
	}
	snapshot := providers.SyncedSnapshot{
		Provider:    canonical,
		Models:      models,
		SyncedAt:    time.Now().UTC().Format(time.RFC3339),
		Source:      fetcher.URL,
		FetcherType: fetcher.Type,
	}
	raw, err := json.Marshal(snapshot)
	if err != nil {
		handlerutil.WriteJSONError(w, http.StatusInternalServerError, err.Error())
		return
	}
	if err := h.Repo.SetKV(providers.SyncedModelsKVScope, canonical, string(raw)); err != nil {
		handlerutil.WriteJSONError(w, http.StatusInternalServerError, err.Error())
		return
	}
	providers.SetSyncedModels(canonical, models)
	log.Info("models-sync", "provider catalog synced", "provider", canonical, "models", len(ids), "source", fetcher.URL)
	handlerutil.WriteJSON(w, http.StatusOK, map[string]any{
		"success":  true,
		"provider": canonical,
		"models":   ids,
		"total":    len(ids),
		"selected": selected,
		"dropped":  dropped,
		"syncedAt": snapshot.SyncedAt,
		"source":   snapshot.Source,
	})
}

// HandleGetSyncedModels handles GET /api/providers/synced-models.
//
// With ?provider= it returns that provider's snapshot (404 when never
// synced); without it, every stored snapshot. The dashboard reads this on
// the provider detail page and in the combo picker, so both show the synced
// list without a rebuild.
func (h *DashboardHandler) HandleGetSyncedModels(w http.ResponseWriter, r *http.Request) {
	provider := strings.TrimSpace(r.URL.Query().Get("provider"))
	kv, err := h.Repo.GetKVScope(providers.SyncedModelsKVScope)
	if err != nil {
		handlerutil.WriteJSONError(w, http.StatusInternalServerError, err.Error())
		return
	}
	out := make(map[string]any, len(kv))
	for key, raw := range kv {
		if provider != "" && key != provider && providers.ResolveAlias(key) != providers.ResolveAlias(provider) {
			continue
		}
		var snap providers.SyncedSnapshot
		if err := json.Unmarshal([]byte(raw), &snap); err != nil {
			continue
		}
		out[key] = snap
	}
	if provider != "" && len(out) == 0 {
		handlerutil.WriteJSONError(w, http.StatusNotFound, fmt.Sprintf("no synced catalog for provider: %s", provider))
		return
	}
	handlerutil.WriteJSON(w, http.StatusOK, map[string]any{"synced": out})
}

// HandleClearSyncedModels handles DELETE /api/providers/{id}/sync-models.
//
// It drops the stored snapshot and the in-memory override, restoring the
// provider's shipped model list. The operator's custom models and disabled
// list are untouched: a sync never deletes operator data, so clearing one
// must not either.
func (h *DashboardHandler) HandleClearSyncedModels(w http.ResponseWriter, r *http.Request) {
	provider := getURLParam(r, "id")
	if provider == "" {
		handlerutil.WriteJSONError(w, http.StatusBadRequest, "missing provider id")
		return
	}
	canonical := providers.ResolveAlias(provider)
	if err := h.Repo.DeleteKV(providers.SyncedModelsKVScope, canonical); err != nil {
		handlerutil.WriteJSONError(w, http.StatusInternalServerError, err.Error())
		return
	}
	providers.ClearSyncedModels(canonical)
	handlerutil.WriteJSON(w, http.StatusOK, map[string]any{"success": true, "provider": canonical})
}
