package db

import (
	"context"
	"testing"
)

// The nil-map class on the persistence side: these read a JSON blob out of a
// SQLite column and unmarshal it into a map. A column holding the JSON literal
// `null` unmarshals successfully and leaves the map nil, so the first write
// panics. Unlike the request-path shapers, the input here is stored data — a
// row written by an older schema version, a hand-edited DB, or a migration that
// left `data` as `null` — so the panic lands on a dashboard read or on
// connection activation, not behind a request validation gate.
func TestNilJSONColumnDoesNotPanic(t *testing.T) {
	dbh, cleanup := setupTestDB(t)
	defer cleanup()

	if _, err := dbh.Exec(`CREATE TABLE IF NOT EXISTS proxyPools (
		id TEXT PRIMARY KEY,
		isActive INTEGER DEFAULT 1,
		testStatus TEXT,
		data TEXT NOT NULL,
		createdAt TEXT NOT NULL,
		updatedAt TEXT NOT NULL
	);`); err != nil {
		t.Fatalf("create proxyPools: %v", err)
	}
	repo := NewRepo(dbh)

	t.Run("rewriteCustomModelValue", func(t *testing.T) {
		defer func() {
			if p := recover(); p != nil {
				t.Fatalf("rewriteCustomModelValue PANIC on \"null\": %v", p)
			}
		}()
		got, changed := rewriteCustomModelValue("null", "old-id", "new-id")
		if changed {
			t.Fatalf("rewriteCustomModelValue(\"null\") changed = true, want false")
		}
		if got != "null" {
			t.Fatalf("rewriteCustomModelValue(\"null\") = %q, want the value untouched", got)
		}
	})

	t.Run("ListProxyPools", func(t *testing.T) {
		if _, err := dbh.Exec(
			`INSERT INTO proxyPools (id, isActive, testStatus, data, createdAt, updatedAt) VALUES (?,?,?,?,?,?)`,
			"pool-null", 1, "unknown", "null", "2026-01-01", "2026-01-01",
		); err != nil {
			t.Fatalf("insert pool: %v", err)
		}
		defer func() {
			if p := recover(); p != nil {
				t.Fatalf("ListProxyPools PANIC on data=\"null\": %v", p)
			}
		}()
		if _, err := repo.ListProxyPools(); err != nil {
			t.Fatalf("ListProxyPools error = %v, want the row listed", err)
		}
	})

	t.Run("ResetConnectionHealthState", func(t *testing.T) {
		if _, err := dbh.Exec(
			`INSERT INTO providerConnections (id, provider, authType, name, data, createdAt, updatedAt) VALUES (?,?,?,?,?,?,?)`,
			"conn-null", "openai", "apikey", "n", "null", "2026-01-01", "2026-01-01",
		); err != nil {
			t.Fatalf("insert connection: %v", err)
		}
		defer func() {
			if p := recover(); p != nil {
				t.Fatalf("ResetConnectionHealthState PANIC on data=\"null\": %v", p)
			}
		}()
		if err := repo.ResetConnectionHealthState("conn-null"); err == nil {
			t.Fatal("ResetConnectionHealthState error = nil, want an unreadable-blob error")
		}
	})

	// ClearConnectionModelLocks only ranges over the map, which is a no-op on a
	// nil map — asserted here so a future write inside that loop is caught.
	t.Run("ClearConnectionModelLocks", func(t *testing.T) {
		defer func() {
			if p := recover(); p != nil {
				t.Fatalf("ClearConnectionModelLocks PANIC on data=\"null\": %v", p)
			}
		}()
		if err := repo.ClearConnectionModelLocks(context.Background(), "conn-null"); err != nil {
			t.Fatalf("ClearConnectionModelLocks error = %v, want nil", err)
		}
	})
}
