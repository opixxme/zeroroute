// 9RouterX — this file is part of a port maintained by https://github.com/yanstd888/ — https://t.me/aiclub_id
// ZRouterX — fork of 9RouterX by yanstd888 (https://github.com/yanstd888/9routerx), maintained by zaiyin (https://github.com/zaiyin/zrouterx)
package dashboard

import (
	"context"
	"fmt"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	json "encoding/json/v2"

	"zrouterx/proxy/internal/db"
	"zrouterx/proxy/internal/providers"
)

func syncPreviewTestSetup(t *testing.T) (*db.Repo, http.Handler) {
	t.Helper()
	database, cleanup := setupTestDB(t)
	t.Cleanup(cleanup)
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
		return stubModels, nil
	}
	return database, router
}

func postSync(t *testing.T, router http.Handler, body string) *httptest.ResponseRecorder {
	t.Helper()
	var req *http.Request
	if body == "" {
		req = httptest.NewRequest(http.MethodPost, "/api/providers/opencode/sync-models", nil)
	} else {
		req = httptest.NewRequest(http.MethodPost, "/api/providers/opencode/sync-models", strings.NewReader(body))
	}
	rec := httptest.NewRecorder()
	router.ServeHTTP(rec, req)
	return rec
}

// TestSyncProviderCatalogPreview pins the preview flow (VansRouter v0.92.1):
// a preview fetch returns the model ids but stores nothing, so the operator
// sees what an import would bring in before anything changes.
func TestSyncProviderCatalogPreview(t *testing.T) {
	database, router := syncPreviewTestSetup(t)

	rec := postSync(t, router, `{"preview": true}`)
	if rec.Code != http.StatusOK {
		t.Fatalf("POST preview status = %d, body = %s", rec.Code, rec.Body.String())
	}
	var resp struct {
		Success  bool     `json:"success"`
		Models   []string `json:"models"`
		Total    int      `json:"total"`
		Preview  bool     `json:"preview"`
		SyncedAt string   `json:"syncedAt"`
	}
	if err := json.Unmarshal(rec.Body.Bytes(), &resp); err != nil {
		t.Fatalf("decode preview response: %v", err)
	}
	if !resp.Success || !resp.Preview || resp.Total != 3 || len(resp.Models) != 3 {
		t.Errorf("preview response = %+v, want success/preview/total 3", resp)
	}
	if resp.SyncedAt != "" {
		t.Errorf("preview response carries syncedAt %q, want none (nothing was stored)", resp.SyncedAt)
	}
	kv, err := database.GetKVScope(providers.SyncedModelsKVScope)
	if err != nil {
		t.Fatalf("GetKVScope: %v", err)
	}
	if len(kv) != 0 {
		t.Errorf("preview stored %d kv rows, want 0", len(kv))
	}
	if got := providers.GetSyncedModels("opencode"); got != nil {
		t.Errorf("preview left override %v, want nil", got)
	}
}

// TestSyncProviderCatalogSelectedImport: the operator picks from the preview
// and only those ids are stored, grounded in a fresh fetch — an id the
// upstream no longer publishes is dropped and reported, never stored blind.
func TestSyncProviderCatalogSelectedImport(t *testing.T) {
	database, router := syncPreviewTestSetup(t)

	rec := postSync(t, router, `{"models": ["jev-1.13-free", "gone-model", "big-pickle"]}`)
	if rec.Code != http.StatusOK {
		t.Fatalf("POST selected import status = %d, body = %s", rec.Code, rec.Body.String())
	}
	var resp struct {
		Success  bool     `json:"success"`
		Models   []string `json:"models"`
		Total    int      `json:"total"`
		Selected int      `json:"selected"`
		Dropped  int      `json:"dropped"`
	}
	if err := json.Unmarshal(rec.Body.Bytes(), &resp); err != nil {
		t.Fatalf("decode selected response: %v", err)
	}
	if resp.Selected != 2 || resp.Dropped != 1 || resp.Total != 2 {
		t.Errorf("selected response = %+v, want selected 2 / dropped 1 / total 2", resp)
	}
	if fmt.Sprint(resp.Models) != "[big-pickle jev-1.13-free]" {
		t.Errorf("stored models = %v, want [big-pickle jev-1.13-free] (fresh-fetch order)", resp.Models)
	}
	got := providers.GetProviderModels("oc")
	if fmt.Sprint(got) != "[big-pickle jev-1.13-free]" {
		t.Errorf("GetProviderModels(oc) after selected import = %v, want the two chosen ids", got)
	}
	kv, _ := database.GetKVScope(providers.SyncedModelsKVScope)
	if _, ok := kv["opencode"]; !ok {
		t.Error("selected import did not store a snapshot")
	}
}

// A selection with no overlap at all is refused instead of storing an
// empty snapshot (which would wipe the provider's models).
func TestSyncProviderCatalogSelectedImportNoOverlap(t *testing.T) {
	_, router := syncPreviewTestSetup(t)
	rec := postSync(t, router, `{"models": ["gone-model"]}`)
	if rec.Code != http.StatusBadRequest {
		t.Errorf("POST selected import (no overlap) status = %d, want 400 (body %s)", rec.Code, rec.Body.String())
	}
	if got := providers.GetSyncedModels("opencode"); got != nil {
		t.Errorf("refused import left override %v, want nil", got)
	}
}
