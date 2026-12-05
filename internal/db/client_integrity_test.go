// 9RouterX — this file is part of a port maintained by https://github.com/yanstd888/ — https://t.me/aiclub_id
// ZRouterX — fork of 9RouterX by yanstd888 (https://github.com/yanstd888/9routerx), maintained by zaiyin (https://github.com/zaiyin/zrouterx)
package db

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

// TestOpenDatabaseRefusesCorruptFile pins the startup integrity check
// (VansRouter v0.92.4): a database with a damaged page must fail at open
// with a message that names the recovery path, instead of booting and then
// crash-looping on a bare "database disk image is malformed" from a
// migration or an export.
func TestOpenDatabaseRefusesCorruptFile(t *testing.T) {
	path := filepath.Join(t.TempDir(), "corrupt.sqlite")
	db, err := OpenDatabase(path)
	if err != nil {
		t.Fatalf("OpenDatabase(fresh): %v", err)
	}
	if _, err := db.Exec(`CREATE TABLE t (id INTEGER PRIMARY KEY, v TEXT)`); err != nil {
		t.Fatalf("create table: %v", err)
	}
	if _, err := db.Exec(`INSERT INTO t (v) VALUES ('one'), ('two'), ('three'), ('four'), ('five')`); err != nil {
		t.Fatalf("insert: %v", err)
	}
	if err := db.Close(); err != nil {
		t.Fatalf("close: %v", err)
	}
	// Damage a data page, not the header: flipping the page-2 type byte
	// (0x0D leaf-table → garbage) leaves page 1 — and the journal_mode
	// pragma — intact, so only the integrity check can catch it. (Flipping
	// a byte in the middle of the page only touches free space in a tiny
	// database, which quick_check legitimately ignores.)
	raw, err := os.ReadFile(path)
	if err != nil {
		t.Fatalf("read db: %v", err)
	}
	if len(raw) < 8192 {
		t.Fatalf("db file is %d bytes, want at least 8192", len(raw))
	}
	raw[4096] ^= 0xFF
	if err := os.WriteFile(path, raw, 0600); err != nil {
		t.Fatalf("write corrupt db: %v", err)
	}
	// A stale WAL sidecar would mask the file; there is none here (the
	// close checkpointed it), but remove any just in case.
	_ = os.Remove(path + "-wal")
	_ = os.Remove(path + "-shm")

	if _, err := OpenDatabase(path); err == nil {
		t.Fatal("OpenDatabase(corrupt) succeeded, want an integrity error")
	} else if !strings.Contains(err.Error(), "integrity check failed") {
		t.Errorf("OpenDatabase(corrupt) error = %v, want it to mention the integrity check", err)
	} else if !strings.Contains(err.Error(), "pre-restore-") || !strings.Contains(err.Error(), "pre-vault-") {
		t.Errorf("OpenDatabase(corrupt) error = %v, want it to name the pre-restore/pre-vault recovery path", err)
	}
}

// TestOpenDatabaseAcceptsHealthyFile guards the other half: the check must
// not refuse a normal database, or every boot would fail.
func TestOpenDatabaseAcceptsHealthyFile(t *testing.T) {
	path := filepath.Join(t.TempDir(), "healthy.sqlite")
	db, err := OpenDatabase(path)
	if err != nil {
		t.Fatalf("OpenDatabase(fresh): %v", err)
	}
	if _, err := db.Exec(`CREATE TABLE t (id INTEGER PRIMARY KEY)`); err != nil {
		t.Fatalf("create table: %v", err)
	}
	if err := db.Close(); err != nil {
		t.Fatalf("close: %v", err)
	}
	db, err = OpenDatabase(path)
	if err != nil {
		t.Fatalf("OpenDatabase(healthy): %v", err)
	}
	_ = db.Close()
}

// TestConnectionBackoffLevel pins the backoff-level reader the selector uses
// to keep maxed-out accounts out of rotation (9capn): a missing or
// malformed counter fails open to 0, never to "skip".
func TestConnectionBackoffLevel(t *testing.T) {
	tests := []struct {
		name string
		raw  string
		want int
	}{
		{name: "level present", raw: `{"backoffLevel": 7}`, want: 7},
		{name: "ceiling", raw: `{"backoffLevel": 15}`, want: 15},
		{name: "missing counter", raw: `{"status": "active"}`, want: 0},
		{name: "empty blob", raw: ``, want: 0},
		{name: "not json", raw: `not json`, want: 0},
		{name: "negative counter", raw: `{"backoffLevel": -3}`, want: 0},
		{name: "string counter", raw: `{"backoffLevel": "15"}`, want: 0},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			if got := ConnectionBackoffLevel(tt.raw); got != tt.want {
				t.Errorf("ConnectionBackoffLevel(%s) = %d, want %d", tt.raw, got, tt.want)
			}
		})
	}
}
