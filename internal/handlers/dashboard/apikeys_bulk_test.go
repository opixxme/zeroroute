// 9RouterX — derived from the work of https://github.com/yanstd888/ — port and modifications by the maintainers — https://t.me/aiclub_id
// ZRouterX — fork of 9RouterX by yanstd888 (https://github.com/yanstd888/9routerx), maintained by zaiyin (https://github.com/zaiyin/zrouterx)
package dashboard

import (
	"bytes"
	json "encoding/json/v2"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
)

func patchApiKeysBulk(t *testing.T, router http.Handler, body string) *httptest.ResponseRecorder {
	t.Helper()
	req := httptest.NewRequest(http.MethodPatch, "/api/keys/bulk", strings.NewReader(body))
	req.Header.Set("Content-Type", "application/json")
	rec := httptest.NewRecorder()
	router.ServeHTTP(rec, req)
	return rec
}

type bulkEditKeysResponse struct {
	Updated []string `json:"updated"`
	Missing []string `json:"missing"`
	Failed  []struct {
		ID    string `json:"id"`
		Error string `json:"error"`
	} `json:"failed"`
	Applied map[string]any `json:"applied"`
	Error   string         `json:"error"`
}

func decodeBulkEditKeys(t *testing.T, rec *httptest.ResponseRecorder) bulkEditKeysResponse {
	t.Helper()
	var out bulkEditKeysResponse
	if err := json.Unmarshal(rec.Body.Bytes(), &out); err != nil {
		t.Fatalf("decode bulk edit response %s: %v", rec.Body.String(), err)
	}
	return out
}

// listAllKeys reads GET /api/keys and returns every row keyed by id. Unlike
// listKeys (which fails unless the list holds exactly one key), a bulk test
// mints several.
func listAllKeys(t *testing.T, router http.Handler) map[string]map[string]any {
	t.Helper()
	req := httptest.NewRequest(http.MethodGet, "/api/keys", nil)
	rec := httptest.NewRecorder()
	router.ServeHTTP(rec, req)
	if rec.Code != http.StatusOK {
		t.Fatalf("list keys: status %d: %s", rec.Code, rec.Body.String())
	}
	var listed []map[string]any
	if err := json.Unmarshal(rec.Body.Bytes(), &listed); err != nil {
		t.Fatalf("unmarshal keys: %v", err)
	}
	out := make(map[string]map[string]any, len(listed))
	for _, row := range listed {
		id, _ := row["id"].(string)
		out[id] = row
	}
	return out
}

// A bulk edit applies the shared policy to every selected key, reports a key
// that disappeared between the tick and the Apply instead of failing the
// call, and leaves the fields the patch omits exactly as stored.
func TestBulkEditApiKeys_PartialSuccessReportsMissing(t *testing.T) {
	repo, cleanup := setupTestDB(t)
	defer cleanup()
	if err := repo.UpdateSettingsRaw(map[string]any{"requireLogin": false}); err != nil {
		t.Fatalf("disable requireLogin: %v", err)
	}
	router := setupTestRouter(repo)

	id1, _ := createTestKey(t, router, "Key One")
	id2, _ := createTestKey(t, router, "Key Two")

	// Seed a rate limit on the first key so the "omitted field is preserved"
	// assertion has something to protect.
	seed, _ := json.Marshal(map[string]any{"rateLimitRpm": 60, "tokenQuota": 500000})
	req := httptest.NewRequest(http.MethodPut, "/api/keys/"+id1, bytes.NewReader(seed))
	req.Header.Set("Content-Type", "application/json")
	rec := httptest.NewRecorder()
	router.ServeHTTP(rec, req)
	if rec.Code != http.StatusOK {
		t.Fatalf("seed update = %d, want 200 (body: %s)", rec.Code, rec.Body.String())
	}

	rec = patchApiKeysBulk(t, router, `{"ids":["`+id1+`","`+id2+`","no-such-key"],`+
		`"patch":{"limitKind":"cost","dailyCostLimit":2.5,"requestLimit":100,"requestResetInterval":60}}`)
	if rec.Code != http.StatusOK {
		t.Fatalf("bulk edit = %d, want 200 (body: %s)", rec.Code, rec.Body.String())
	}
	out := decodeBulkEditKeys(t, rec)
	if len(out.Updated) != 2 {
		t.Errorf("updated = %v, want both live keys", out.Updated)
	}
	if len(out.Missing) != 1 || out.Missing[0] != "no-such-key" {
		t.Errorf("missing = %v, want [no-such-key]", out.Missing)
	}
	if len(out.Failed) != 0 {
		t.Errorf("failed = %v, want none", out.Failed)
	}

	rows := listAllKeys(t, router)
	for _, id := range []string{id1, id2} {
		row := rows[id]
		if row["limitKind"] != "cost" {
			t.Errorf("key %s limitKind = %v, want cost", id, row["limitKind"])
		}
		if got := numFromJSON(row["dailyCostLimit"]); got != 2.5 {
			t.Errorf("key %s dailyCostLimit = %v, want 2.5", id, got)
		}
		if got := intFromJSON(row["requestLimit"]); got != 100 {
			t.Errorf("key %s requestLimit = %v, want 100", id, got)
		}
		if got := intFromJSON(row["requestResetInterval"]); got != 60 {
			t.Errorf("key %s requestResetInterval = %v, want 60", id, got)
		}
	}
	// The first key's seeded limits survive: the patch never named them.
	if got := intFromJSON(rows[id1]["rateLimitRpm"]); got != 60 {
		t.Errorf("key %s rateLimitRpm = %v, want 60 (untouched)", id1, got)
	}
	if got := intFromJSON(rows[id1]["tokenQuota"]); got != 500000 {
		t.Errorf("key %s tokenQuota = %v, want 500000 (untouched)", id1, got)
	}
	// The bulk edit never touches identity: names stay, and no secret leaks
	// into the listing.
	if rows[id1]["name"] != "Key One" || rows[id2]["name"] != "Key Two" {
		t.Errorf("names changed: %v / %v", rows[id1]["name"], rows[id2]["name"])
	}
	if rows[id1]["key"] != "" {
		t.Errorf("key listing exposes a secret after bulk edit: %v", rows[id1]["key"])
	}
}

func numFromJSON(v any) float64 {
	f, _ := v.(float64)
	return f
}

// The permission map, the key material and unknown fields are refused before
// any write, so a refused call leaves every key exactly as it was.
func TestBulkEditApiKeys_ForbiddenAndUnknownFieldsRefuseAll(t *testing.T) {
	repo, cleanup := setupTestDB(t)
	defer cleanup()
	if err := repo.UpdateSettingsRaw(map[string]any{"requireLogin": false}); err != nil {
		t.Fatalf("disable requireLogin: %v", err)
	}
	router := setupTestRouter(repo)

	id, _ := createTestKey(t, router, "Key One")
	before := listAllKeys(t, router)[id]

	tests := []struct {
		name string
		body string
	}{
		{"permission map", `{"ids":["` + id + `"],"patch":{"permissions":"{\"chat\":true}"}}`},
		{"key material", `{"ids":["` + id + `"],"patch":{"key":"sk-new"}}`},
		{"unknown field", `{"ids":["` + id + `"],"patch":{"frobnicate":1}}`},
		{"invalid limitKind", `{"ids":["` + id + `"],"patch":{"limitKind":"bananas"}}`},
		{"negative daily limit", `{"ids":["` + id + `"],"patch":{"dailyCostLimit":-1}}`},
		{"no keys selected", `{"ids":[],"patch":{"limitKind":"cost"}}`},
		{"no changes given", `{"ids":["` + id + `"],"patch":{}}`},
		{"unknown plan", `{"ids":["` + id + `"],"patch":{"planId":"no-such-plan"}}`},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			rec := patchApiKeysBulk(t, router, tt.body)
			if rec.Code != http.StatusBadRequest {
				t.Fatalf("bulk edit = %d, want 400 (body: %s)", rec.Code, rec.Body.String())
			}
		})
	}
	after := listAllKeys(t, router)[id]
	if after["limitKind"] != before["limitKind"] || after["name"] != before["name"] {
		t.Errorf("refused calls changed the row: before %v, after %v", before, after)
	}
}

// The ACL lists are part of the bulk scope: one body restricts every
// selected key to the same providers, combos and kinds.
func TestBulkEditApiKeys_ACLListsApplied(t *testing.T) {
	repo, cleanup := setupTestDB(t)
	defer cleanup()
	if err := repo.UpdateSettingsRaw(map[string]any{"requireLogin": false}); err != nil {
		t.Fatalf("disable requireLogin: %v", err)
	}
	router := setupTestRouter(repo)

	id, _ := createTestKey(t, router, "Key One")
	rec := patchApiKeysBulk(t, router, `{"ids":["`+id+`"],`+
		`"patch":{"allowedProviders":"[\"openai\"]","allowedCombos":"[]","allowedKinds":"[\"llm\"]"}}`)
	if rec.Code != http.StatusOK {
		t.Fatalf("bulk edit = %d, want 200 (body: %s)", rec.Code, rec.Body.String())
	}
	row := listAllKeys(t, router)[id]
	if row["allowedProviders"] != `["openai"]` {
		t.Errorf("allowedProviders = %v, want [\"openai\"]", row["allowedProviders"])
	}
	if row["allowedCombos"] != `[]` {
		t.Errorf("allowedCombos = %v, want []", row["allowedCombos"])
	}
	if row["allowedKinds"] != `["llm"]` {
		t.Errorf("allowedKinds = %v, want [\"llm\"]", row["allowedKinds"])
	}
}
