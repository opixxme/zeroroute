// 9RouterX — this file is part of a port maintained by https://github.com/yanstd888/ — https://t.me/aiclub_id
package dashboard

import (
	json "encoding/json/v2"
	"net/http"
	"net/http/httptest"
	"testing"

	"zrouterx/proxy/internal/db"
)

// TestComboUpdateReturnsUsableVersion pins F2 end to end: a save that also
// writes budget and rules returns the version the row now carries, and the next
// save with that version is accepted instead of 409ing.
func TestComboUpdateReturnsUsableVersion(t *testing.T) {
	repo, cleanup := setupTestDB(t)
	defer cleanup()
	router := setupTestRouter(repo)
	// A reachable provider makes the post-save reconcile actually rewrite the
	// row (the bzl rule selects its free model), which is what would clobber the
	// version if the handler returned the CAS token instead of the final one.
	seedConnection(t, repo.RawDB(), "bazaarlink")

	rec := postJSON(t, router, "/api/combos", map[string]any{
		"name": "versioned", "models": []string{"openai/gpt-4o"},
	})
	if rec.Code != http.StatusOK {
		t.Fatalf("create: %d %s", rec.Code, rec.Body.String())
	}
	var created map[string]any
	_ = json.Unmarshal(rec.Body.Bytes(), &created)
	id, _ := created["id"].(string)
	before, err := repo.GetComboById(id)
	if err != nil || before == nil {
		t.Fatalf("get: %v", err)
	}

	rec = putJSON(t, router, "/api/combos/"+id, map[string]any{
		"name": "versioned-2", "models": []string{"openai/gpt-4o"},
		"budgetLimitUsd": 2.5, "budgetPeriod": "daily",
		"matchRules": []map[string]any{{"id": "r1", "pattern": "bzl/*"}},
		"updatedAt":  before.UpdatedAt,
	})
	if rec.Code != http.StatusOK {
		t.Fatalf("first update: %d %s", rec.Code, rec.Body.String())
	}
	var saved map[string]any
	_ = json.Unmarshal(rec.Body.Bytes(), &saved)
	version, _ := saved["updatedAt"].(string)
	if version == "" {
		t.Fatal("the update response carries no updatedAt: the client has no version to send back")
	}
	row, err := repo.GetComboById(id)
	if err != nil || row == nil {
		t.Fatalf("reload: %v", err)
	}
	if row.UpdatedAt != version {
		t.Fatalf("row updatedAt = %q, response = %q (a post-CAS write clobbered it)", row.UpdatedAt, version)
	}
	if row.BudgetLimitMicros != 2_500_000 || row.BudgetPeriod != "daily" {
		t.Fatalf("budget = (%d, %q)", row.BudgetLimitMicros, row.BudgetPeriod)
	}

	rec = putJSON(t, router, "/api/combos/"+id, map[string]any{
		"name": "versioned-3", "updatedAt": version,
	})
	if rec.Code != http.StatusOK {
		t.Fatalf("second update with the returned version: %d %s (want 200, not a spurious 409)", rec.Code, rec.Body.String())
	}
}

// TestComboCreateAndUpdateValidateBudgetBeforeWriting pins F4: a refused
// budget must not leave a created or renamed row behind.
func TestComboCreateAndUpdateValidateBudgetBeforeWriting(t *testing.T) {
	repo, cleanup := setupTestDB(t)
	defer cleanup()
	router := setupTestRouter(repo)

	rec := postJSON(t, router, "/api/combos", map[string]any{
		"name": "never", "models": []string{"openai/gpt-4o"},
		"budgetLimitUsd": 1, "budgetPeriod": "fortnightly",
	})
	if rec.Code != http.StatusBadRequest {
		t.Fatalf("create with a bad period: %d %s, want 400", rec.Code, rec.Body.String())
	}
	if combo, _ := repo.GetComboByName("never"); combo != nil {
		t.Fatal("a 400 create left the combo row behind")
	}

	rec = postJSON(t, router, "/api/combos", map[string]any{
		"name": "kept", "models": []string{"openai/gpt-4o"},
	})
	if rec.Code != http.StatusOK {
		t.Fatalf("create: %d %s", rec.Code, rec.Body.String())
	}
	var created map[string]any
	_ = json.Unmarshal(rec.Body.Bytes(), &created)
	id, _ := created["id"].(string)

	rec = putJSON(t, router, "/api/combos/"+id, map[string]any{
		"name": "renamed", "budgetLimitUsd": -1,
	})
	if rec.Code != http.StatusBadRequest {
		t.Fatalf("update with a negative budget: %d %s, want 400", rec.Code, rec.Body.String())
	}
	row, _ := repo.GetComboById(id)
	if row == nil || row.Name != "kept" {
		t.Fatalf("a 400 update changed the row: %+v", row)
	}
}

// TestDuplicateComboNameIs409 pins F5 at the HTTP edge.
func TestDuplicateComboNameIs409(t *testing.T) {
	repo, cleanup := setupTestDB(t)
	defer cleanup()
	router := setupTestRouter(repo)

	if rec := postJSON(t, router, "/api/combos", map[string]any{"name": "twin", "models": []string{"openai/gpt-4o"}}); rec.Code != http.StatusOK {
		t.Fatalf("first create: %d %s", rec.Code, rec.Body.String())
	}
	rec := postJSON(t, router, "/api/combos", map[string]any{"name": "twin", "models": []string{"openai/gpt-4o"}})
	if rec.Code != http.StatusConflict {
		t.Fatalf("duplicate create: %d %s, want 409", rec.Code, rec.Body.String())
	}

	if rec := postJSON(t, router, "/api/combos", map[string]any{"name": "other", "models": []string{"openai/gpt-4o"}}); rec.Code != http.StatusOK {
		t.Fatalf("second create: %d %s", rec.Code, rec.Body.String())
	}
	other, _ := repo.GetComboByName("other")
	rec = putJSON(t, router, "/api/combos/"+other.ID, map[string]any{"name": "twin"})
	if rec.Code != http.StatusConflict {
		t.Fatalf("rename onto an occupied name: %d %s, want 409", rec.Code, rec.Body.String())
	}
}

// TestComboStrategyEntryFollowsItsCombo pins F3: rename, delete and create all
// keep settings.comboStrategies from leaking an entry to the next combo with the
// same name.
func TestComboStrategyEntryFollowsItsCombo(t *testing.T) {
	repo, cleanup := setupTestDB(t)
	defer cleanup()
	router := setupTestRouter(repo)

	strategies := func() map[string]any {
		t.Helper()
		raw, err := repo.GetSettingsRaw()
		if err != nil {
			t.Fatalf("settings: %v", err)
		}
		m, _ := raw["comboStrategies"].(map[string]any)
		return m
	}

	// Rename: the entry moves off the old name.
	if rec := postJSON(t, router, "/api/combos", map[string]any{"name": "old-name", "models": []string{"openai/gpt-4o"}}); rec.Code != http.StatusOK {
		t.Fatalf("create: %d %s", rec.Code, rec.Body.String())
	}
	old, _ := repo.GetComboByName("old-name")
	if err := repo.SetComboStrategy("old-name", db.ComboStrategy{Strategy: "round-robin"}); err != nil {
		t.Fatalf("seed strategy: %v", err)
	}
	if rec := putJSON(t, router, "/api/combos/"+old.ID, map[string]any{"name": "new-name"}); rec.Code != http.StatusOK {
		t.Fatalf("rename: %d %s", rec.Code, rec.Body.String())
	}
	if _, ok := strategies()["old-name"]; ok {
		t.Fatal("the old name kept its strategy entry after the rename")
	}

	// Delete: the entry goes with the combo.
	if err := repo.SetComboStrategy("new-name", db.ComboStrategy{Strategy: "fusion", JudgeModel: "j"}); err != nil {
		t.Fatalf("seed strategy: %v", err)
	}
	req, _ := http.NewRequest(http.MethodDelete, "/api/combos/"+old.ID, nil)
	rec := httptest.NewRecorder()
	router.ServeHTTP(rec, req)
	if rec.Code != http.StatusOK {
		t.Fatalf("delete: %d %s", rec.Code, rec.Body.String())
	}
	if _, ok := strategies()["new-name"]; ok {
		t.Fatal("the deleted combo kept its strategy entry")
	}

	// Create: a stale entry under the chosen name is cleared, so the new combo
	// does not inherit it.
	if err := repo.SetComboStrategy("fresh", db.ComboStrategy{Strategy: "round-robin"}); err != nil {
		t.Fatalf("seed strategy: %v", err)
	}
	if rec := postJSON(t, router, "/api/combos", map[string]any{"name": "fresh", "models": []string{"openai/gpt-4o"}}); rec.Code != http.StatusOK {
		t.Fatalf("create: %d %s", rec.Code, rec.Body.String())
	}
	if _, ok := strategies()["fresh"]; ok {
		t.Fatal("a new combo inherited a stale strategy entry")
	}
}

// TestRulesOnlyUpdateKeepsUnreadableModels pins F6: a legacy row whose models
// column cannot be parsed must not be rewritten as `null` by a rule-only edit.
func TestRulesOnlyUpdateKeepsUnreadableModels(t *testing.T) {
	repo, cleanup := setupTestDB(t)
	defer cleanup()
	router := setupTestRouter(repo)
	const legacy = `{"provider":"openai","model":"gpt-4o"}`
	if _, err := repo.RawDB().Exec(
		`INSERT INTO combos (id, name, kind, models, createdAt, updatedAt) VALUES ('legacy', 'legacy', NULL, ?, 'v0', 'v0')`,
		legacy,
	); err != nil {
		t.Fatalf("seed: %v", err)
	}
	rec := putJSON(t, router, "/api/combos/legacy", map[string]any{
		"matchRules": []map[string]any{{"id": "r1", "pattern": "openai/*"}},
	})
	if rec.Code != http.StatusOK {
		t.Fatalf("rules-only update: %d %s", rec.Code, rec.Body.String())
	}
	var models string
	if err := repo.RawDB().QueryRow(`SELECT models FROM combos WHERE id = 'legacy'`).Scan(&models); err != nil {
		t.Fatalf("read models: %v", err)
	}
	if models == "null" {
		t.Fatal("the rule-only update wrote models = null")
	}
	if models != legacy {
		t.Fatalf("models = %q, want the untouched %q", models, legacy)
	}
}
