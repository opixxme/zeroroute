package dashboard

import (
	json "encoding/json/v2"
	"net/http"
	"net/http/httptest"
	"reflect"
	"testing"

	"zrouterx/proxy/internal/db"
)

func TestApiKeyPagePreservesLegacySanitizationAndPolicy(t *testing.T) {
	repo, cleanup := setupTestDB(t)
	defer cleanup()
	router := setupTestRouter(repo)
	if err := repo.UpdateSettingsRaw(map[string]any{"requireLogin": false}); err != nil {
		t.Fatal(err)
	}
	const legacySecret = "sk-paging-legacy-plaintext-00000001"
	if err := repo.CreateApiKey("legacy-page", legacySecret, "Legacy", "machine"); err != nil {
		t.Fatal(err)
	}
	hashedID, hashedSecret := createTestKey(t, router, "Hashed")
	putKeyAccess(t, router, hashedID, map[string]any{"restricted": true, "allow": []any{"gpt-4o"}})
	plan := doJSON(t, router, http.MethodPost, "/api/plans", planBody(map[string]any{
		"name": "paged-plan", "allowedModels": []string{"cc/claude-opus-5"},
	}))
	if plan.Code != http.StatusOK {
		t.Fatalf("create plan: %d: %s", plan.Code, plan.Body.String())
	}
	planID, _ := decodePlan(t, plan)["id"].(string)
	if planID == "" {
		t.Fatal("plan id missing")
	}
	if rec := doJSON(t, router, http.MethodPut, "/api/keys/"+hashedID, planBody(map[string]any{"planId": planID})); rec.Code != http.StatusOK {
		t.Fatalf("assign plan: %d: %s", rec.Code, rec.Body.String())
	}
	if _, err := repo.RawDB().Exec(`UPDATE apiKeys SET rateLimitRpm = 17, tokenQuota = 1000, requestLimit = 5,
		rateLimitRPH = 42, rateLimitRPD = 91, rollingTokenQuota = 700, rollingTokenQuotaWindow = '7d',
		permissions = '{"chat":true}' WHERE id = ?`, hashedID); err != nil {
		t.Fatal(err)
	}
	for _, privileged := range []bool{true, false} {
		t.Run(map[bool]string{true: "dashboard", false: "engine key"}[privileged], func(t *testing.T) {
			if err := repo.UpdateSettingsRaw(map[string]any{"requireLogin": !privileged}); err != nil {
				t.Fatal(err)
			}
			get := func(path string) *httptest.ResponseRecorder {
				t.Helper()
				req := httptest.NewRequest(http.MethodGet, path, nil)
				if !privileged {
					req.Header.Set("Authorization", "Bearer "+hashedSecret)
				}
				rec := httptest.NewRecorder()
				router.ServeHTTP(rec, req)
				if rec.Code != http.StatusOK {
					t.Fatalf("GET %s: %d: %s", path, rec.Code, rec.Body.String())
				}
				return rec
			}
			legacy := get("/api/keys")
			var rows []map[string]any
			if err := json.Unmarshal(legacy.Body.Bytes(), &rows); err != nil {
				t.Fatalf("legacy endpoint must remain an array: %v", err)
			}
			if len(rows) != 2 {
				t.Fatalf("legacy rows = %d, want 2", len(rows))
			}
			byID := make(map[string]map[string]any, len(rows))
			for _, row := range rows {
				byID[row["id"].(string)] = row
			}
			for _, test := range []struct{ search, id string }{{"Legacy", "legacy-page"}, {"Hashed", hashedID}} {
				rec := get("/api/keys?page=1&pageSize=1&search=" + test.search)
				var page struct {
					Keys       []map[string]any          `json:"keys"`
					Pagination db.ConnectionPagination   `json:"pagination"`
					Metrics    db.APIKeyInventoryMetrics `json:"metrics"`
				}
				if err := json.Unmarshal(rec.Body.Bytes(), &page); err != nil {
					t.Fatal(err)
				}
				if len(page.Keys) != 1 || !reflect.DeepEqual(page.Keys[0], byID[test.id]) {
					t.Errorf("page must preserve every sanitized field and effective policy: page=%v legacy=%v", page.Keys, byID[test.id])
				}
				if page.Pagination != (db.ConnectionPagination{Page: 1, PageSize: 1, Total: 1, TotalPages: 1}) {
					t.Errorf("pagination = %+v", page.Pagination)
				}
				if page.Metrics.Total != 2 || page.Metrics.Active != 2 || page.Metrics.Unused != 2 {
					t.Errorf("metrics must describe the full inventory: %+v", page.Metrics)
				}
			}
			access, ok := byID[hashedID]["access"].(map[string]any)
			for field, want := range map[string]any{
				"rateLimitRph": float64(42), "rateLimitRpd": float64(91),
				"rollingTokenQuota": float64(700), "rollingTokenQuotaWindow": "7d",
			} {
				if got := byID[hashedID][field]; got != want {
					t.Errorf("%s = %v, want %v", field, got, want)
				}
			}
			if !ok || access["restricted"] != true || len(access["allow"].([]any)) != 2 {
				t.Errorf("effective own/plan union = %v", access)
			}
		})
	}
}

func TestApiKeyPageValidationAndEmptyResult(t *testing.T) {
	repo, cleanup := setupTestDB(t)
	defer cleanup()
	router := setupTestRouter(repo)
	for _, query := range []string{
		"page=-1", "page=word", "page=1&pageSize=0", "page=1&active=maybe",
		"page=1&requests=maybe", "page=1&tokens=maybe", "page=1&unused=maybe", "page=1&sort=maybe",
	} {
		t.Run(query, func(t *testing.T) {
			rec := httptest.NewRecorder()
			router.ServeHTTP(rec, httptest.NewRequest(http.MethodGet, "/api/keys?"+query, nil))
			if rec.Code != http.StatusBadRequest {
				t.Errorf("status = %d, want 400: %s", rec.Code, rec.Body.String())
			}
		})
	}
	rec := httptest.NewRecorder()
	router.ServeHTTP(rec, httptest.NewRequest(http.MethodGet, "/api/keys?page=1", nil))
	if rec.Code != http.StatusOK {
		t.Fatalf("empty page: %d: %s", rec.Code, rec.Body.String())
	}
	var page struct {
		Keys       []map[string]any          `json:"keys"`
		Pagination db.ConnectionPagination   `json:"pagination"`
		Metrics    db.APIKeyInventoryMetrics `json:"metrics"`
	}
	if err := json.Unmarshal(rec.Body.Bytes(), &page); err != nil {
		t.Fatal(err)
	}
	if page.Keys == nil || len(page.Keys) != 0 || page.Pagination.Total != 0 || page.Pagination.TotalPages != 1 || page.Metrics.Total != 0 {
		t.Errorf("empty page contract = %+v", page)
	}
}

func TestApiKeyPagePolicyReadFailureStaysClosed(t *testing.T) {
	repo, cleanup := setupTestDB(t)
	defer cleanup()
	router := setupTestRouter(repo)
	if err := repo.CreateApiKey("closed-page", "sk-paging-closed-00000000001", "closed", ""); err != nil {
		t.Fatal(err)
	}
	if _, err := repo.RawDB().Exec(`DROP TABLE api_key_model_access`); err != nil {
		t.Fatal(err)
	}
	rec := httptest.NewRecorder()
	router.ServeHTTP(rec, httptest.NewRequest(http.MethodGet, "/api/keys?page=1", nil))
	if rec.Code != http.StatusOK {
		t.Fatalf("page: %d: %s", rec.Code, rec.Body.String())
	}
	var page struct {
		Keys []struct {
			Access keyAccess `json:"access"`
		} `json:"keys"`
	}
	if err := json.Unmarshal(rec.Body.Bytes(), &page); err != nil {
		t.Fatal(err)
	}
	if len(page.Keys) != 1 || !page.Keys[0].Access.Restricted || len(page.Keys[0].Access.Allow) != 0 {
		t.Errorf("failed policy read must stay closed: %+v", page)
	}
}
