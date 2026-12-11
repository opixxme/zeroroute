// 9RouterX — this file is part of a port maintained by https://github.com/yanstd888/ — https://t.me/aiclub_id
package db

import (
	"context"
	"errors"
	"path/filepath"
	"testing"
)

// TestCreateComboWithMetaRollsBackOnRulesFailure pins F4: the row, its budget
// and its rules land in one transaction. A combos table without the rule column
// makes the rule write fail AFTER the insert, which used to leave a half-created
// combo behind.
func TestCreateComboWithMetaRollsBackOnRulesFailure(t *testing.T) {
	conn, err := OpenDatabase(filepath.Join(t.TempDir(), "legacy.sqlite"))
	if err != nil {
		t.Fatalf("open: %v", err)
	}
	defer conn.Close()
	if _, err := conn.Exec(`CREATE TABLE combos (
		id TEXT PRIMARY KEY,
		name TEXT UNIQUE NOT NULL,
		kind TEXT,
		models TEXT NOT NULL,
		createdAt TEXT NOT NULL,
		updatedAt TEXT NOT NULL,
		budgetLimitMicros INTEGER DEFAULT 0,
		budgetPeriod TEXT DEFAULT ''
	)`); err != nil {
		t.Fatalf("create combos: %v", err)
	}
	repo := NewRepo(conn)

	err = repo.CreateComboWithMeta(context.Background(), "half", "half", "", `["a/b"]`, ComboMeta{
		Rules: `[{"id":"r1","pattern":"a/*"}]`, SetRules: true,
	})
	if err == nil {
		t.Fatal("a rule write against a missing column must fail")
	}
	var n int
	if err := conn.QueryRow(`SELECT COUNT(*) FROM combos`).Scan(&n); err != nil {
		t.Fatalf("count: %v", err)
	}
	if n != 0 {
		t.Fatalf("combos rows = %d, want 0 (the failed create must roll back)", n)
	}
}

// TestUpdateComboIfVersionWithMetaRollsBackOnRulesFailure is the update half of
// the same contract: a rejected side write leaves the row exactly as it was.
func TestUpdateComboIfVersionWithMetaRollsBackOnRulesFailure(t *testing.T) {
	conn, err := OpenDatabase(filepath.Join(t.TempDir(), "legacy.sqlite"))
	if err != nil {
		t.Fatalf("open: %v", err)
	}
	defer conn.Close()
	if _, err := conn.Exec(`CREATE TABLE combos (
		id TEXT PRIMARY KEY,
		name TEXT UNIQUE NOT NULL,
		kind TEXT,
		models TEXT NOT NULL,
		createdAt TEXT NOT NULL,
		updatedAt TEXT NOT NULL,
		budgetLimitMicros INTEGER DEFAULT 0,
		budgetPeriod TEXT DEFAULT ''
	)`); err != nil {
		t.Fatalf("create combos: %v", err)
	}
	if _, err := conn.Exec(
		`INSERT INTO combos (id, name, models, createdAt, updatedAt) VALUES ('c1', 'orig', '["a/b"]', 'v0', 'v0')`,
	); err != nil {
		t.Fatalf("seed: %v", err)
	}
	repo := NewRepo(conn)
	updated, version, err := repo.UpdateComboIfVersionWithMeta(
		context.Background(), "c1", "v0", "renamed", "", `["a/b"]`,
		ComboMeta{Rules: `[{"id":"r1","pattern":"a/*"}]`, SetRules: true},
	)
	if err == nil {
		t.Fatal("a rule write against a missing column must fail")
	}
	if updated || version != "" {
		t.Fatalf("updated=%v version=%q, want false and empty", updated, version)
	}
	var name, updatedAt string
	if err := conn.QueryRow(`SELECT name, updatedAt FROM combos WHERE id = 'c1'`).Scan(&name, &updatedAt); err != nil {
		t.Fatalf("reload: %v", err)
	}
	if name != "orig" || updatedAt != "v0" {
		t.Fatalf("row = (%q, %q), want the pre-update (orig, v0)", name, updatedAt)
	}
}

// TestComboSaveVersionSurvivesSideWrites pins F2: the version returned by the
// CAS is the version the row carries afterwards, even when the same save also
// wrote the budget and the rules. The next save with that version must not 409.
func TestComboSaveVersionSurvivesSideWrites(t *testing.T) {
	repo := openEphemeralSchemaDB(t)
	ctx := context.Background()
	if err := repo.CreateComboWithMeta(ctx, "ver-1", "versioned", "", `["a/b"]`, ComboMeta{
		BudgetLimitMicros: 1_000_000, BudgetPeriod: "daily", SetBudget: true,
	}); err != nil {
		t.Fatalf("create: %v", err)
	}
	combo, err := repo.GetComboById("ver-1")
	if err != nil || combo == nil {
		t.Fatalf("get: %v", err)
	}
	updated, version, err := repo.UpdateComboIfVersionWithMeta(
		ctx, "ver-1", combo.UpdatedAt, "versioned-2", "", `["a/b", "a/c"]`,
		ComboMeta{
			BudgetLimitMicros: 2_000_000, BudgetPeriod: "weekly", SetBudget: true,
			Rules: `[{"id":"r1","pattern":"a/*"}]`, SetRules: true,
		},
	)
	if err != nil || !updated || version == "" {
		t.Fatalf("update: updated=%v version=%q err=%v", updated, version, err)
	}
	row, err := repo.GetComboById("ver-1")
	if err != nil || row == nil {
		t.Fatalf("reload: %v", err)
	}
	if row.UpdatedAt != version {
		t.Fatalf("row updatedAt = %q, returned version = %q (a side write clobbered it)", row.UpdatedAt, version)
	}
	if row.BudgetLimitMicros != 2_000_000 || row.BudgetPeriod != "weekly" {
		t.Fatalf("budget = (%d, %q), want (2000000, weekly)", row.BudgetLimitMicros, row.BudgetPeriod)
	}
	if rules, _ := repo.GetComboRules(ctx, "ver-1"); rules != `[{"id":"r1","pattern":"a/*"}]` {
		t.Fatalf("rules = %q", rules)
	}
	// The returned token is the one the client sends next: it must match.
	updated, _, err = repo.UpdateComboIfVersionWithMeta(
		ctx, "ver-1", version, "versioned-3", "", `["a/b"]`, ComboMeta{},
	)
	if err != nil || !updated {
		t.Fatalf("second save with the returned version: updated=%v err=%v (want no conflict)", updated, err)
	}
}

// TestDuplicateComboNameIsTyped pins F5: the UNIQUE name collision is reported
// as ErrComboNameExists (the handler's 409), not a raw 500-shaped error.
func TestDuplicateComboNameIsTyped(t *testing.T) {
	repo := openEphemeralSchemaDB(t)
	ctx := context.Background()
	if err := repo.CreateCombo("dup-1", "same", "", `["a/b"]`, ""); err != nil {
		t.Fatalf("seed: %v", err)
	}
	err := repo.CreateCombo("dup-2", "same", "", `["a/b"]`, "")
	if !errors.Is(err, ErrComboNameExists) {
		t.Fatalf("create duplicate: err = %v, want ErrComboNameExists", err)
	}
	// The same collision on an update (a rename onto an occupied name).
	updated, _, err := repo.UpdateComboIfVersionWithMeta(ctx, "dup-1", "", "same-2", "", `["a/b"]`, ComboMeta{})
	if err != nil || !updated {
		t.Fatalf("seed rename: updated=%v err=%v", updated, err)
	}
	if err := repo.CreateCombo("dup-3", "third", "", `["a/b"]`, ""); err != nil {
		t.Fatalf("seed third: %v", err)
	}
	_, _, err = repo.UpdateComboIfVersionWithMeta(ctx, "dup-3", "", "same-2", "", `["a/b"]`, ComboMeta{})
	if !errors.Is(err, ErrComboNameExists) {
		t.Fatalf("rename onto an occupied name: err = %v, want ErrComboNameExists", err)
	}
}

// TestDeleteComboStrategy pins F3's cleanup primitive.
func TestDeleteComboStrategy(t *testing.T) {
	repo := openEphemeralSchemaDB(t)
	if err := repo.SetComboStrategy("keep", ComboStrategy{Strategy: "round-robin"}); err != nil {
		t.Fatalf("seed: %v", err)
	}
	if err := repo.SetComboStrategy("drop", ComboStrategy{Strategy: "fusion", JudgeModel: "j"}); err != nil {
		t.Fatalf("seed: %v", err)
	}
	if err := repo.DeleteComboStrategy("drop"); err != nil {
		t.Fatalf("delete: %v", err)
	}
	settings, err := repo.GetSettings()
	if err != nil {
		t.Fatalf("settings: %v", err)
	}
	if _, ok := settings.ComboStrategies["drop"]; ok {
		t.Fatal("the deleted combo's entry survived")
	}
	if settings.ComboStrategies["keep"].Strategy != "round-robin" {
		t.Fatalf("the other entry changed: %+v", settings.ComboStrategies["keep"])
	}
}

// TestUpdateSettingsRawMergingComboStrategies pins F2's server-side merge: a
// patch touches only its own combos, and a null entry is the tombstone.
func TestUpdateSettingsRawMergingComboStrategies(t *testing.T) {
	repo := openEphemeralSchemaDB(t)
	patch := func(m map[string]any) {
		t.Helper()
		if err := repo.UpdateSettingsRawMergingComboStrategies(map[string]any{"comboStrategies": m}); err != nil {
			t.Fatalf("merge: %v", err)
		}
	}
	patch(map[string]any{"a": map[string]any{"strategy": "round-robin"}})
	patch(map[string]any{"b": map[string]any{"strategy": "fusion"}})
	settings, err := repo.GetSettings()
	if err != nil {
		t.Fatalf("settings: %v", err)
	}
	if settings.ComboStrategies["a"].Strategy != "round-robin" {
		t.Fatalf("a was clobbered by the b patch: %+v", settings.ComboStrategies)
	}
	if settings.ComboStrategies["b"].Strategy != "fusion" {
		t.Fatalf("b = %+v", settings.ComboStrategies["b"])
	}
	patch(map[string]any{"a": nil})
	settings, _ = repo.GetSettings()
	if _, ok := settings.ComboStrategies["a"]; ok {
		t.Fatal("a null entry must delete the combo's strategy")
	}
	if settings.ComboStrategies["b"].Strategy != "fusion" {
		t.Fatal("the tombstone deleted more than its own combo")
	}
}

// TestComboStrategyIsOwnedBySettings pins F1's decision: the combos table has
// no strategy column and the combo writes ignore the strategy argument. The
// routing strategy is settings.comboStrategies[name], then the global default.
func TestComboStrategyIsOwnedBySettings(t *testing.T) {
	repo := openEphemeralSchemaDB(t)
	rows, err := repo.RawDB().Query(`PRAGMA table_info(combos)`)
	if err != nil {
		t.Fatalf("pragma: %v", err)
	}
	defer rows.Close()
	for rows.Next() {
		var cid, notNull, pk int
		var name, ctype string
		var dflt any
		if err := rows.Scan(&cid, &name, &ctype, &notNull, &dflt, &pk); err != nil {
			t.Fatalf("scan: %v", err)
		}
		if name == "strategy" {
			t.Fatal("combos.strategy exists: the write and the read must agree on where strategy lives")
		}
	}
	if err := rows.Err(); err != nil {
		t.Fatalf("rows: %v", err)
	}
	if err := repo.CreateCombo("strat-1", "strat", "", `["a/b"]`, "round-robin"); err != nil {
		t.Fatalf("create: %v", err)
	}
	combo, err := repo.GetComboById("strat-1")
	if err != nil || combo == nil {
		t.Fatalf("get: %v", err)
	}
	if combo.Strategy != defaultComboStrategy {
		t.Fatalf("strategy = %q, want the fallback: a create argument must not become an override", combo.Strategy)
	}
	if err := repo.SetComboStrategy("strat", ComboStrategy{Strategy: "round-robin"}); err != nil {
		t.Fatalf("set: %v", err)
	}
	combo, _ = repo.GetComboById("strat-1")
	if combo.Strategy != "round-robin" {
		t.Fatalf("strategy = %q, want the settings override", combo.Strategy)
	}
}
