// 9RouterX — derived from the work of https://github.com/yanstd888/ — port and modifications by the maintainers — https://t.me/aiclub_id
// ZRouterX — fork of 9RouterX by yanstd888 (https://github.com/yanstd888/9routerx), maintained by zaiyin (https://github.com/zaiyin/zrouterx)
package dashboard

import (
	json "encoding/json/v2"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"zrouterx/proxy/internal/db"
)

func patchCustomModelsBulk(t *testing.T, router http.Handler, body string) *httptest.ResponseRecorder {
	t.Helper()
	req := httptest.NewRequest(http.MethodPatch, "/api/models/custom/bulk", strings.NewReader(body))
	req.Header.Set("Content-Type", "application/json")
	rec := httptest.NewRecorder()
	router.ServeHTTP(rec, req)
	return rec
}

type bulkEditModelsResponse struct {
	Updated     []string          `json:"updated"`
	Missing     []string          `json:"missing"`
	Applied     map[string]any    `json:"applied"`
	Renamed     map[string]string `json:"renamed"`
	Reconciled  map[string]int    `json:"reconciled"`
	ReconcileEr string            `json:"reconcileError"`
	Error       string            `json:"error"`
}

func decodeBulkEditModels(t *testing.T, rec *httptest.ResponseRecorder) bulkEditModelsResponse {
	t.Helper()
	var out bulkEditModelsResponse
	if err := json.Unmarshal(rec.Body.Bytes(), &out); err != nil {
		t.Fatalf("decode bulk edit response %s: %v", rec.Body.String(), err)
	}
	return out
}

func seedCustomModel(t *testing.T, repo *db.Repo, key, value string) {
	t.Helper()
	if err := repo.SetKV("customModels", key, value); err != nil {
		t.Fatalf("seed custom model %s: %v", key, err)
	}
}

func customModelScope(t *testing.T, repo *db.Repo) map[string]string {
	t.Helper()
	scope, err := repo.GetKVScope("customModels")
	if err != nil {
		t.Fatalf("GetKVScope: %v", err)
	}
	return scope
}

// A shared patch lands on every selected model while the fields it does not
// name survive exactly as stored — caps, display name and max output are not
// the patch's business.
func TestBulkEditCustomModels_PatchAppliesToAllAndPreservesUntouched(t *testing.T) {
	repo, cleanup := setupTestDB(t)
	defer cleanup()
	router := setupTestRouter(repo)

	seedCustomModel(t, repo, "nara|glm-5.3|llm",
		`{"providerAlias":"nara","id":"glm-5.3","type":"llm","name":"GLM 5.3","caps":{"vision":true},"contextWindow":128000,"maxOutput":8192,"inputMultiplier":2}`)
	seedCustomModel(t, repo, "nara|glm-4.7|llm",
		`{"providerAlias":"nara","id":"glm-4.7","type":"llm","name":"GLM 4.7","contextWindow":64000,"maxOutput":4096}`)

	rec := patchCustomModelsBulk(t, router, `{"keys":["nara|glm-5.3|llm","nara|glm-4.7|llm"],`+
		`"patch":{"contextWindow":200000,"outputMultiplier":1.5,"ownedBy":"team-a"}}`)
	if rec.Code != http.StatusOK {
		t.Fatalf("bulk edit = %d, want 200 (body: %s)", rec.Code, rec.Body.String())
	}
	out := decodeBulkEditModels(t, rec)
	if len(out.Updated) != 2 {
		t.Fatalf("updated = %v, want both keys", out.Updated)
	}
	if len(out.Missing) != 0 {
		t.Errorf("missing = %v, want none", out.Missing)
	}

	scope := customModelScope(t, repo)
	for _, key := range []string{"nara|glm-5.3|llm", "nara|glm-4.7|llm"} {
		var cm db.CustomModel
		if err := json.Unmarshal([]byte(scope[key]), &cm); err != nil {
			t.Fatalf("unmarshal %s: %v", key, err)
		}
		if cm.ContextWindow != 200000 {
			t.Errorf("%s contextWindow = %d, want 200000", key, cm.ContextWindow)
		}
		if cm.OutputMultiplier != 1.5 {
			t.Errorf("%s outputMultiplier = %v, want 1.5", key, cm.OutputMultiplier)
		}
		if cm.OwnedBy != "team-a" {
			t.Errorf("%s ownedBy = %q, want team-a", key, cm.OwnedBy)
		}
	}
	// Untouched fields survive: the first model's input multiplier, name,
	// caps and max output were never in the patch.
	var first db.CustomModel
	if err := json.Unmarshal([]byte(scope["nara|glm-5.3|llm"]), &first); err != nil {
		t.Fatalf("unmarshal first: %v", err)
	}
	if first.InputMultiplier != 2 {
		t.Errorf("inputMultiplier = %v, want 2 (untouched)", first.InputMultiplier)
	}
	if first.Name != "GLM 5.3" || first.MaxOutput != 8192 || !first.Caps["vision"] {
		t.Errorf("untouched fields changed: %+v", first)
	}
}

// A multiplier set to 0 clears it, which is what the create form does with
// an empty field too.
func TestBulkEditCustomModels_ZeroClearsMultiplier(t *testing.T) {
	repo, cleanup := setupTestDB(t)
	defer cleanup()
	router := setupTestRouter(repo)

	seedCustomModel(t, repo, "nara|glm-5.3|llm",
		`{"providerAlias":"nara","id":"glm-5.3","type":"llm","name":"glm-5.3","inputMultiplier":2,"outputMultiplier":3}`)

	rec := patchCustomModelsBulk(t, router, `{"keys":["nara|glm-5.3|llm"],`+
		`"patch":{"inputMultiplier":0}}`)
	if rec.Code != http.StatusOK {
		t.Fatalf("bulk edit = %d, want 200 (body: %s)", rec.Code, rec.Body.String())
	}
	var cm db.CustomModel
	if err := json.Unmarshal([]byte(customModelScope(t, repo)["nara|glm-5.3|llm"]), &cm); err != nil {
		t.Fatalf("unmarshal: %v", err)
	}
	if cm.InputMultiplier != 0 {
		t.Errorf("inputMultiplier = %v, want 0 (cleared)", cm.InputMultiplier)
	}
	if cm.OutputMultiplier != 3 {
		t.Errorf("outputMultiplier = %v, want 3 (untouched)", cm.OutputMultiplier)
	}
}

// A model that disappeared between the tick and the Apply is reported and
// dropped, not a failure of the whole call.
func TestBulkEditCustomModels_MissingModelReportedNotFailed(t *testing.T) {
	repo, cleanup := setupTestDB(t)
	defer cleanup()
	router := setupTestRouter(repo)

	seedCustomModel(t, repo, "nara|glm-5.3|llm",
		`{"providerAlias":"nara","id":"glm-5.3","type":"llm","name":"glm-5.3"}`)

	rec := patchCustomModelsBulk(t, router, `{"keys":["nara|glm-5.3|llm","nara|gone|llm"],`+
		`"patch":{"contextWindow":99000}}`)
	if rec.Code != http.StatusOK {
		t.Fatalf("bulk edit = %d, want 200 (body: %s)", rec.Code, rec.Body.String())
	}
	out := decodeBulkEditModels(t, rec)
	if len(out.Updated) != 1 || out.Updated[0] != "nara|glm-5.3|llm" {
		t.Errorf("updated = %v, want only the live model", out.Updated)
	}
	if len(out.Missing) != 1 || out.Missing[0] != "nara|gone|llm" {
		t.Errorf("missing = %v, want [nara|gone|llm]", out.Missing)
	}
	var cm db.CustomModel
	if err := json.Unmarshal([]byte(customModelScope(t, repo)["nara|glm-5.3|llm"]), &cm); err != nil {
		t.Fatalf("unmarshal: %v", err)
	}
	if cm.ContextWindow != 99000 {
		t.Errorf("contextWindow = %d, want 99000", cm.ContextWindow)
	}
}

// A rename onto an id another model on the same provider already holds
// refuses the whole call before any write — a half-renamed selection would
// leave two rows answering to one address.
func TestBulkEditCustomModels_RenameCollisionWithModelRefusesAll(t *testing.T) {
	repo, cleanup := setupTestDB(t)
	defer cleanup()
	router := setupTestRouter(repo)

	seedCustomModel(t, repo, "nara|glm-5.3|llm",
		`{"providerAlias":"nara","id":"glm-5.3","type":"llm","name":"glm-5.3","contextWindow":1000}`)
	seedCustomModel(t, repo, "nara|glm-4.7|llm",
		`{"providerAlias":"nara","id":"glm-4.7","type":"llm","name":"glm-4.7","contextWindow":2000}`)

	rec := patchCustomModelsBulk(t, router, `{"keys":["nara|glm-5.3|llm"],`+
		`"renames":{"nara|glm-5.3|llm":"glm-4.7"}}`)
	if rec.Code != http.StatusBadRequest {
		t.Fatalf("bulk edit = %d, want 400 (body: %s)", rec.Code, rec.Body.String())
	}
	scope := customModelScope(t, repo)
	if len(scope) != 2 {
		t.Fatalf("scope = %v, want both original rows untouched", scope)
	}
	if !strings.Contains(scope["nara|glm-5.3|llm"], `"contextWindow":1000`) {
		t.Errorf("original row was rewritten: %s", scope["nara|glm-5.3|llm"])
	}
}

// A rename onto a combo name is refused the same way: the combo answers to
// its bare name, so the renamed model would share its spelling.
func TestBulkEditCustomModels_RenameCollisionWithComboRefusesAll(t *testing.T) {
	repo, cleanup := setupTestDB(t)
	defer cleanup()
	router := setupTestRouter(repo)

	seedCustomModel(t, repo, "nara|glm-5.3|llm",
		`{"providerAlias":"nara","id":"glm-5.3","type":"llm","name":"glm-5.3"}`)
	if err := repo.CreateCombo("combo-1", "my-combo", "llm", `["nara/glm-5.3"]`, "fallback"); err != nil {
		t.Fatalf("seed combo: %v", err)
	}

	rec := patchCustomModelsBulk(t, router, `{"keys":["nara|glm-5.3|llm"],`+
		`"renames":{"nara|glm-5.3|llm":"my-combo"}}`)
	if rec.Code != http.StatusBadRequest {
		t.Fatalf("bulk edit = %d, want 400 (body: %s)", rec.Code, rec.Body.String())
	}
	if _, ok := customModelScope(t, repo)["nara|glm-5.3|llm"]; !ok {
		t.Errorf("original row is gone after a refused rename")
	}
}

// A rename moves the row and follows every reference to the old address:
// the combo member, the per-key allowlist, the model alias pointing at it
// and the provider's disabled list. The display name follows only when it
// was the old id.
func TestBulkEditCustomModels_RenameMovesRowAndReconcilesReferences(t *testing.T) {
	repo, cleanup := setupTestDB(t)
	defer cleanup()
	router := setupTestRouter(repo)

	seedCustomModel(t, repo, "nara|glm-5.3|llm",
		`{"providerAlias":"nara","id":"glm-5.3","type":"llm","name":"glm-5.3","contextWindow":128000}`)
	if err := repo.CreateCombo("combo-1", "c1", "llm", `["nara/glm-5.3","openai/gpt-4o"]`, "fallback"); err != nil {
		t.Fatalf("seed combo: %v", err)
	}
	if err := repo.SetAllowedModels("key-1", []string{"nara/glm-5.3", "openai/gpt-4o"}); err != nil {
		t.Fatalf("seed allowlist: %v", err)
	}
	if err := repo.SetKV("modelAliases", "glm-alias", `"nara/glm-5.3"`); err != nil {
		t.Fatalf("seed alias: %v", err)
	}
	if err := repo.SetKV("disabledModels", "nara", `["glm-5.3","other"]`); err != nil {
		t.Fatalf("seed disabled: %v", err)
	}

	rec := patchCustomModelsBulk(t, router, `{"keys":["nara|glm-5.3|llm"],`+
		`"renames":{"nara|glm-5.3|llm":"glm-5.4"}}`)
	if rec.Code != http.StatusOK {
		t.Fatalf("bulk edit = %d, want 200 (body: %s)", rec.Code, rec.Body.String())
	}
	out := decodeBulkEditModels(t, rec)
	if out.Renamed["nara|glm-5.3|llm"] != "nara|glm-5.4|llm" {
		t.Errorf("renamed = %v, want old -> nara|glm-5.4|llm", out.Renamed)
	}
	if out.ReconcileEr != "" {
		t.Errorf("reconcileError = %q, want none", out.ReconcileEr)
	}

	scope := customModelScope(t, repo)
	if _, ok := scope["nara|glm-5.3|llm"]; ok {
		t.Errorf("old key still present after rename")
	}
	var moved db.CustomModel
	if err := json.Unmarshal([]byte(scope["nara|glm-5.4|llm"]), &moved); err != nil {
		t.Fatalf("unmarshal moved row: %v", err)
	}
	if moved.ID != "glm-5.4" || moved.Name != "glm-5.4" || moved.ContextWindow != 128000 {
		t.Errorf("moved row = %+v, want id/name glm-5.4 with limits kept", moved)
	}

	combo, err := repo.GetComboByName("c1")
	if err != nil || combo == nil {
		t.Fatalf("read combo: %v", err)
	}
	if combo.Models != `["nara/glm-5.4","openai/gpt-4o"]` {
		t.Errorf("combo members = %s, want the renamed address in place", combo.Models)
	}
	allowed, err := repo.GetAllowedModels("key-1")
	if err != nil {
		t.Fatalf("read allowlist: %v", err)
	}
	if len(allowed) != 2 || allowed[0] != "nara/glm-5.4" || allowed[1] != "openai/gpt-4o" {
		t.Errorf("allowlist = %v, want the renamed address in place", allowed)
	}
	alias, err := repo.GetModelAlias("glm-alias")
	if err != nil || alias != "nara/glm-5.4" {
		t.Errorf("alias = %q (err %v), want nara/glm-5.4", alias, err)
	}
	disabled, err := repo.GetKVScope("disabledModels")
	if err != nil {
		t.Fatalf("read disabled: %v", err)
	}
	if disabled["nara"] != `["glm-5.4","other"]` {
		t.Errorf("disabled = %s, want the renamed id in place", disabled["nara"])
	}
}

// A rename-only call has no shared patch and still succeeds.
func TestBulkEditCustomModels_RenameOnlyCall(t *testing.T) {
	repo, cleanup := setupTestDB(t)
	defer cleanup()
	router := setupTestRouter(repo)

	seedCustomModel(t, repo, "nara|glm-5.3|llm",
		`{"providerAlias":"nara","id":"glm-5.3","type":"llm","name":"Hand-picked label"}`)

	rec := patchCustomModelsBulk(t, router, `{"keys":["nara|glm-5.3|llm"],`+
		`"renames":{"nara|glm-5.3|llm":"glm-5.4"}}`)
	if rec.Code != http.StatusOK {
		t.Fatalf("bulk edit = %d, want 200 (body: %s)", rec.Code, rec.Body.String())
	}
	scope := customModelScope(t, repo)
	var moved db.CustomModel
	if err := json.Unmarshal([]byte(scope["nara|glm-5.4|llm"]), &moved); err != nil {
		t.Fatalf("unmarshal moved row: %v", err)
	}
	// A hand-picked label stays what the operator picked; only a name that
	// was the old id follows the rename.
	if moved.Name != "Hand-picked label" {
		t.Errorf("name = %q, want the hand-picked label kept", moved.Name)
	}
}

// A target that names a combo containing the model itself would loop, so the
// call is refused before any write.
func TestBulkEditCustomModels_TargetCycleRefused(t *testing.T) {
	repo, cleanup := setupTestDB(t)
	defer cleanup()
	router := setupTestRouter(repo)

	seedCustomModel(t, repo, "nara|glm-5.3|llm",
		`{"providerAlias":"nara","id":"glm-5.3","type":"llm","name":"glm-5.3","contextWindow":1000}`)
	if err := repo.CreateCombo("combo-1", "loop-combo", "llm", `["nara/glm-5.3"]`, "fallback"); err != nil {
		t.Fatalf("seed combo: %v", err)
	}

	rec := patchCustomModelsBulk(t, router, `{"keys":["nara|glm-5.3|llm"],`+
		`"patch":{"targetModel":"loop-combo"}}`)
	if rec.Code != http.StatusBadRequest {
		t.Fatalf("bulk edit = %d, want 400 (body: %s)", rec.Code, rec.Body.String())
	}
	if !strings.Contains(rec.Body.String(), "would loop") {
		t.Errorf("body = %s, want a loop explanation", rec.Body.String())
	}
	var cm db.CustomModel
	if err := json.Unmarshal([]byte(customModelScope(t, repo)["nara|glm-5.3|llm"]), &cm); err != nil {
		t.Fatalf("unmarshal: %v", err)
	}
	if cm.ContextWindow != 1000 || cm.TargetModel != "" {
		t.Errorf("row changed after a refused re-point: %+v", cm)
	}
}

// A non-looping target is stored on the row.
func TestBulkEditCustomModels_TargetStored(t *testing.T) {
	repo, cleanup := setupTestDB(t)
	defer cleanup()
	router := setupTestRouter(repo)

	seedCustomModel(t, repo, "nara|glm-5.3|llm",
		`{"providerAlias":"nara","id":"glm-5.3","type":"llm","name":"glm-5.3"}`)

	rec := patchCustomModelsBulk(t, router, `{"keys":["nara|glm-5.3|llm"],`+
		`"patch":{"targetModel":"openai/gpt-4o"}}`)
	if rec.Code != http.StatusOK {
		t.Fatalf("bulk edit = %d, want 200 (body: %s)", rec.Code, rec.Body.String())
	}
	var cm db.CustomModel
	if err := json.Unmarshal([]byte(customModelScope(t, repo)["nara|glm-5.3|llm"]), &cm); err != nil {
		t.Fatalf("unmarshal: %v", err)
	}
	if cm.TargetModel != "openai/gpt-4o" {
		t.Errorf("targetModel = %q, want openai/gpt-4o", cm.TargetModel)
	}
}

func TestBulkEditCustomModels_RejectsBadBodies(t *testing.T) {
	repo, cleanup := setupTestDB(t)
	defer cleanup()
	router := setupTestRouter(repo)

	seedCustomModel(t, repo, "nara|glm-5.3|llm",
		`{"providerAlias":"nara","id":"glm-5.3","type":"llm","name":"glm-5.3"}`)

	tests := []struct {
		name string
		body string
	}{
		{"no models selected", `{"keys":[],"patch":{"contextWindow":1}}`},
		{"no changes given", `{"keys":["nara|glm-5.3|llm"],"patch":{}}`},
		{"non-whitelisted field", `{"keys":["nara|glm-5.3|llm"],"patch":{"maxOutput":100}}`},
		{"negative multiplier", `{"keys":["nara|glm-5.3|llm"],"patch":{"inputMultiplier":-1}}`},
		{"empty target", `{"keys":["nara|glm-5.3|llm"],"patch":{"targetModel":"  "}}`},
		{"invalid rename id", `{"keys":["nara|glm-5.3|llm"],"renames":{"nara|glm-5.3|llm":"bad id"}}`},
		{"rename not selected", `{"keys":["nara|glm-5.3|llm"],"renames":{"nara|other|llm":"glm-9"}}`},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			rec := patchCustomModelsBulk(t, router, tt.body)
			if rec.Code != http.StatusBadRequest {
				t.Fatalf("bulk edit = %d, want 400 (body: %s)", rec.Code, rec.Body.String())
			}
		})
	}
	// Every refusal above wrote nothing.
	if got := customModelScope(t, repo)["nara|glm-5.3|llm"]; !strings.Contains(got, `"name":"glm-5.3"`) {
		t.Errorf("seed row changed by refused calls: %s", got)
	}
}

// The bulk edit must not clobber a row's unknown fields: a hand-added key in
// the stored JSON travels back untouched.
func TestBulkEditCustomModels_PreservesUnknownStoredFields(t *testing.T) {
	repo, cleanup := setupTestDB(t)
	defer cleanup()
	router := setupTestRouter(repo)

	seedCustomModel(t, repo, "nara|glm-5.3|llm",
		`{"providerAlias":"nara","id":"glm-5.3","type":"llm","name":"glm-5.3","thinkingFormat":"effort","contextWindow":1000}`)

	rec := patchCustomModelsBulk(t, router, `{"keys":["nara|glm-5.3|llm"],`+
		`"patch":{"contextWindow":2000}}`)
	if rec.Code != http.StatusOK {
		t.Fatalf("bulk edit = %d, want 200 (body: %s)", rec.Code, rec.Body.String())
	}
	if got := customModelScope(t, repo)["nara|glm-5.3|llm"]; !strings.Contains(got, `"thinkingFormat":"effort"`) {
		t.Errorf("unknown stored field lost: %s", got)
	}
}

// Old rows without the new fields read as unset, and a bulk edit can set
// them: no migration is needed for data written before the fields existed.
func TestBulkEditCustomModels_OldRowsReadNewFieldsAsUnset(t *testing.T) {
	repo, cleanup := setupTestDB(t)
	defer cleanup()
	router := setupTestRouter(repo)

	seedCustomModel(t, repo, "nara|glm-5.3|llm",
		`{"providerAlias":"nara","id":"glm-5.3","type":"llm","name":"glm-5.3"}`)
	models, err := repo.GetCustomModels()
	if err != nil || len(models) != 1 {
		t.Fatalf("GetCustomModels = %v, %v", models, err)
	}
	if models[0].OwnedBy != "" || models[0].InputMultiplier != 0 || models[0].TargetModel != "" {
		t.Errorf("old row reads new fields as %+v, want zero values", models[0])
	}

	rec := patchCustomModelsBulk(t, router, `{"keys":["nara|glm-5.3|llm"],`+
		`"patch":{"ownedBy":"team-a","inputMultiplier":1.25}}`)
	if rec.Code != http.StatusOK {
		t.Fatalf("bulk edit = %d, want 200 (body: %s)", rec.Code, rec.Body.String())
	}
	// The bulk edit is visible through the typed reader too, not just the
	// raw JSON, so the dialog can show what it just wrote.
	after, err := repo.GetCustomModels()
	if err != nil || len(after) != 1 {
		t.Fatalf("GetCustomModels after edit = %v, %v", after, err)
	}
	if after[0].OwnedBy != "team-a" || after[0].InputMultiplier != 1.25 {
		t.Errorf("typed row after edit = %+v, want ownedBy team-a and multiplier 1.25", after[0])
	}
}
