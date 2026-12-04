// 9RouterX — ported & modified by https://github.com/yanstd888/ — https://t.me/aiclub_id
package dashboard

import (
	"context"
	"encoding/json"

	"zrouterx/proxy/internal/db"
	"net/http"
	"net/http/httptest"
	"testing"
)

// seedWorkbuddyConn inserts one WorkBuddy connection carrying an accessToken,
// the credential the /v3/config catalogue requires.
func seedWorkbuddyConn(t *testing.T, repo *db.Repo, connID string) {
	t.Helper()
	data, _ := json.Marshal(map[string]any{"accessToken": "wb-token", "baseUrl": "https://www.workbuddy.ai/v2/chat/completions"})
	if err := repo.CreateProviderConnectionFull(connID, "workbuddy", "oauth", "WB", nil, string(data)); err != nil {
		t.Fatalf("seed workbuddy connection: %v", err)
	}
}

// TestSyncWorkbuddyCreatesCustomRows pins W-5a: a WorkBuddy sync must CREATE
// custom-model rows for the live roster. Before this, sync only called
// RetainLiveModels (which clears deprecation marks) and never created rows, so
// a successful sync returned synced=1 with the Available Models panel still
// empty — a silent dead end, because WorkBuddy is a PassthroughModels provider
// with no built-in list to fall back on.
func TestSyncWorkbuddyCreatesCustomRows(t *testing.T) {
	repo, cleanup := setupTestDB(t)
	t.Cleanup(cleanup)
	seedWorkbuddyConn(t, repo, "conn-wb")
	h := NewDashboardHandler(repo)

	var upstreamCalls int
	origFetch := workbuddyCatalogFetchFn
	t.Cleanup(func() { workbuddyCatalogFetchFn = origFetch })
	workbuddyCatalogFetchFn = func(ctx context.Context, rawURL, token string) ([]byte, int, error) {
		upstreamCalls++
		body := `{"code":0,"data":{"models":[
			{"id":"wb-claude","name":"WB Claude"},
			{"id":"wb-gpt","name":"WB GPT"}
		]}}`
		return []byte(body), http.StatusOK, nil
	}

	req := httptest.NewRequest(http.MethodPost, "/api/providers/models/sync?provider=workbuddy", nil)
	rec := httptest.NewRecorder()
	h.HandleSyncProviderModels(rec, req)
	if rec.Code != http.StatusOK {
		t.Fatalf("sync status = %d, body = %s", rec.Code, rec.Body.String())
	}

	var resp struct {
		Synced int `json:"synced"`
		Added  int `json:"added"`
	}
	if err := json.Unmarshal(rec.Body.Bytes(), &resp); err != nil {
		t.Fatalf("decode sync response: %v", err)
	}
	if resp.Synced != 1 {
		t.Fatalf("synced = %d, want 1", resp.Synced)
	}
	if resp.Added != 2 {
		t.Fatalf("added = %d, want 2 rows created for the live roster (W-5a)", resp.Added)
	}
	rows, err := repo.GetCustomModels()
	if err != nil {
		t.Fatalf("GetCustomModels: %v", err)
	}
	got := map[string]bool{}
	for _, r := range rows {
		if r.ProviderAlias == "workbuddy" {
			got[r.ID] = true
		}
	}
	for _, want := range []string{"wb-claude", "wb-gpt"} {
		if !got[want] {
			t.Errorf("custom row %q missing after sync; panel stays empty (got %v)", want, got)
		}
	}
	if upstreamCalls == 0 {
		t.Error("the workbuddy catalogue was never fetched")
	}
}

// TestSyncWorkbuddySecondSyncRemovesRows pins the second half of W-5a: when the
// live roster shrinks, the row that disappeared must be DEPRECATED, not
// silently deleted — an operator may have a combo referencing it.
func TestSyncWorkbuddySecondSyncRemovesRows(t *testing.T) {
	repo, cleanup := setupTestDB(t)
	t.Cleanup(cleanup)
	seedWorkbuddyConn(t, repo, "conn-wb2")
	h := NewDashboardHandler(repo)

	var page int
	origFetch := workbuddyCatalogFetchFn
	t.Cleanup(func() { workbuddyCatalogFetchFn = origFetch })
	workbuddyCatalogFetchFn = func(ctx context.Context, rawURL, token string) ([]byte, int, error) {
		page++
		var body string
		if page == 1 {
			body = `{"code":0,"data":{"models":[
				{"id":"wb-keep","name":"Keep"},
				{"id":"wb-gone","name":"Gone"}
			]}}`
		} else {
			body = `{"code":0,"data":{"models":[{"id":"wb-keep","name":"Keep"}]}}`
		}
		return []byte(body), http.StatusOK, nil
	}

	for i := 0; i < 2; i++ {
		req := httptest.NewRequest(http.MethodPost, "/api/providers/models/sync?provider=workbuddy", nil)
		rec := httptest.NewRecorder()
		h.HandleSyncProviderModels(rec, req)
		if rec.Code != http.StatusOK {
			t.Fatalf("sync %d status = %d", i+1, rec.Code)
		}
	}

	rows, err := repo.GetCustomModels()
	if err != nil {
		t.Fatalf("GetCustomModels: %v", err)
	}
	var keep, gone *db.CustomModel
	for _, r := range rows {
		if r.ProviderAlias != "workbuddy" {
			continue
		}
		switch r.ID {
		case "wb-keep":
			keep = r
		case "wb-gone":
			gone = r
		}
	}
	if keep == nil {
		t.Error("wb-keep row missing after the second sync")
	}
	if gone == nil {
		t.Error("wb-gone was deleted; a row the operator may reference must be deprecated, not removed")
	}
}
