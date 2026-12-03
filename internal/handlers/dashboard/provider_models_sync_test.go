// 9RouterX — derived from the work of https://github.com/yanstd888/ — port and modifications by the maintainers — https://t.me/aiclub_id
// ZRouterX — fork of 9RouterX by yanstd888 (https://github.com/yanstd888/9routerx), maintained by zaiyin (https://github.com/zaiyin/zrouterx)
package dashboard

import (
	"context"
	"errors"
	"fmt"
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/go-chi/chi/v5"

	json "encoding/json/v2"

	"zrouterx/proxy/internal/db"
	"zrouterx/proxy/internal/providers"
)

func syncedModelsRouter(t *testing.T, repo *db.Repo) http.Handler {
	t.Helper()
	h := NewDashboardHandler(repo)
	r := chi.NewRouter()
	r.Post("/api/providers/{id}/sync-models", h.HandleSyncProviderCatalog)
	r.Get("/api/providers/synced-models", h.HandleGetSyncedModels)
	r.Delete("/api/providers/{id}/sync-models", h.HandleClearSyncedModels)
	return r
}

func TestHandleSyncProviderCatalog(t *testing.T) {
	database, cleanup := setupTestDB(t)
	defer cleanup()
	if err := db.EnsureCoreSchema(database.RawDB()); err != nil {
		t.Fatalf("ensure schema: %v", err)
	}
	router := syncedModelsRouter(t, database)

	stubModels := []providers.SyncedModel{
		{ID: "big-pickle", Kind: "chat", Name: "Big Pickle"},
		{ID: "mimo-v2.6-flash-free", Kind: "chat", Name: "MiMo-V2.6-Flash Free"},
		{ID: "jev-1.13-free", Kind: "decision", Name: "Jev 1.13 Free"},
	}
	origFetch := syncCatalogFetch
	t.Cleanup(func() {
		syncCatalogFetch = origFetch
		providers.ClearSyncedModels("opencode")
	})
	syncCatalogFetch = func(ctx context.Context, url string) ([]providers.SyncedModel, error) {
		if url != "https://opencode.ai/zen/v1/models" {
			return nil, fmt.Errorf("unexpected catalog url %s", url)
		}
		return stubModels, nil
	}

	req := httptest.NewRequest(http.MethodPost, "/api/providers/opencode/sync-models", nil)
	rec := httptest.NewRecorder()
	router.ServeHTTP(rec, req)
	if rec.Code != http.StatusOK {
		t.Fatalf("POST sync opencode status = %d, body = %s", rec.Code, rec.Body.String())
	}
	var resp struct {
		Success  bool     `json:"success"`
		Provider string   `json:"provider"`
		Models   []string `json:"models"`
		Total    int      `json:"total"`
	}
	if err := json.Unmarshal(rec.Body.Bytes(), &resp); err != nil {
		t.Fatalf("decode sync response: %v", err)
	}
	if !resp.Success || resp.Provider != "opencode" || resp.Total != 3 {
		t.Errorf("sync response = %+v, want success/opencode/total 3", resp)
	}

	// The snapshot is stored and the override is live for every reader of
	// GetProviderModels, under both spellings.
	kv, err := database.GetKVScope(providers.SyncedModelsKVScope)
	if err != nil {
		t.Fatalf("GetKVScope: %v", err)
	}
	if _, ok := kv["opencode"]; !ok {
		t.Errorf("synced snapshot not stored in kv")
	}
	got := providers.GetProviderModels("oc")
	want := []string{"big-pickle", "mimo-v2.6-flash-free", "jev-1.13-free"}
	if fmt.Sprint(got) != fmt.Sprint(want) {
		t.Errorf("GetProviderModels(oc) after sync = %v, want %v", got, want)
	}

	// Unknown provider: 404. Provider without a catalog: 400.
	for _, tc := range []struct {
		path string
		want int
	}{
		{"/api/providers/no-such-provider/sync-models", http.StatusNotFound},
		{"/api/providers/gemini/sync-models", http.StatusBadRequest},
	} {
		req := httptest.NewRequest(http.MethodPost, tc.path, nil)
		rec := httptest.NewRecorder()
		router.ServeHTTP(rec, req)
		if rec.Code != tc.want {
			t.Errorf("POST %s status = %d, want %d (body %s)", tc.path, rec.Code, tc.want, rec.Body.String())
		}
	}
}

func TestHandleSyncProviderCatalogFetchFailure(t *testing.T) {
	database, cleanup := setupTestDB(t)
	defer cleanup()
	if err := db.EnsureCoreSchema(database.RawDB()); err != nil {
		t.Fatalf("ensure schema: %v", err)
	}
	router := syncedModelsRouter(t, database)

	origFetch := syncCatalogFetch
	t.Cleanup(func() {
		syncCatalogFetch = origFetch
		providers.ClearSyncedModels("opencode")
	})

	for _, tc := range []struct {
		name  string
		stub  func(context.Context, string) ([]providers.SyncedModel, error)
	}{
		{"fetch error", func(context.Context, string) ([]providers.SyncedModel, error) {
			return nil, errors.New("connection refused")
		}},
		{"empty catalog", func(context.Context, string) ([]providers.SyncedModel, error) {
			return []providers.SyncedModel{}, nil
		}},
	} {
		t.Run(tc.name, func(t *testing.T) {
			syncCatalogFetch = tc.stub
			req := httptest.NewRequest(http.MethodPost, "/api/providers/opencode/sync-models", nil)
			rec := httptest.NewRecorder()
			router.ServeHTTP(rec, req)
			if rec.Code != http.StatusBadGateway {
				t.Errorf("POST sync status = %d, want 502 (body %s)", rec.Code, rec.Body.String())
			}
			// Nothing stored, override untouched: an empty or failed sync
			// must not wipe the provider's models.
			if kv, _ := database.GetKVScope(providers.SyncedModelsKVScope); len(kv) != 0 {
				t.Errorf("failed sync stored %d kv rows, want 0", len(kv))
			}
			if got := providers.GetSyncedModels("opencode"); got != nil {
				t.Errorf("failed sync installed override %v, want nil", got)
			}
		})
	}
}

func TestHandleGetAndClearSyncedModels(t *testing.T) {
	database, cleanup := setupTestDB(t)
	defer cleanup()
	if err := db.EnsureCoreSchema(database.RawDB()); err != nil {
		t.Fatalf("ensure schema: %v", err)
	}
	router := syncedModelsRouter(t, database)

	origFetch := syncCatalogFetch
	t.Cleanup(func() {
		syncCatalogFetch = origFetch
		providers.ClearSyncedModels("opencode")
	})
	syncCatalogFetch = func(context.Context, string) ([]providers.SyncedModel, error) {
		return []providers.SyncedModel{{ID: "big-pickle", Kind: "chat"}}, nil
	}
	syncReq := httptest.NewRequest(http.MethodPost, "/api/providers/opencode/sync-models", nil)
	syncRec := httptest.NewRecorder()
	router.ServeHTTP(syncRec, syncReq)
	if syncRec.Code != http.StatusOK {
		t.Fatalf("setup sync status = %d", syncRec.Code)
	}

	get := func(path string) *httptest.ResponseRecorder {
		req := httptest.NewRequest(http.MethodGet, path, nil)
		rec := httptest.NewRecorder()
		router.ServeHTTP(rec, req)
		return rec
	}
	if rec := get("/api/providers/synced-models"); rec.Code != http.StatusOK {
		t.Fatalf("GET synced-models status = %d", rec.Code)
	} else {
		var body struct {
			Synced map[string]providers.SyncedSnapshot `json:"synced"`
		}
		if err := json.Unmarshal(rec.Body.Bytes(), &body); err != nil {
			t.Fatalf("decode synced list: %v", err)
		}
		if snap, ok := body.Synced["opencode"]; !ok || len(snap.Models) != 1 {
			t.Errorf("GET synced-models = %+v, want one opencode snapshot", body.Synced)
		}
	}
	if rec := get("/api/providers/synced-models?provider=oc"); rec.Code != http.StatusOK {
		t.Errorf("GET synced-models?provider=oc status = %d, want 200 (alias resolves)", rec.Code)
	}
	if rec := get("/api/providers/synced-models?provider=gemini"); rec.Code != http.StatusNotFound {
		t.Errorf("GET synced-models?provider=gemini status = %d, want 404", rec.Code)
	}

	delReq := httptest.NewRequest(http.MethodDelete, "/api/providers/opencode/sync-models", nil)
	delRec := httptest.NewRecorder()
	router.ServeHTTP(delRec, delReq)
	if delRec.Code != http.StatusOK {
		t.Fatalf("DELETE sync status = %d", delRec.Code)
	}
	if kv, _ := database.GetKVScope(providers.SyncedModelsKVScope); len(kv) != 0 {
		t.Errorf("clear left %d kv rows, want 0", len(kv))
	}
	if got := providers.GetSyncedModels("opencode"); got != nil {
		t.Errorf("clear left override %v, want nil", got)
	}
	if got := providers.GetProviderModels("opencode"); len(got) == 0 {
		t.Errorf("GetProviderModels(opencode) after clear is empty, want the shipped list back")
	}
}
