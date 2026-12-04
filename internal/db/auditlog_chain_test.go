// 9RouterX — this file is part of a port maintained by https://github.com/yanstd888/ — https://t.me/aiclub_id
// ZRouterX — fork of 9RouterX by yanstd888 (https://github.com/yanstd888/9routerx), maintained by zaiyin (https://github.com/zaiyin/zrouterx)
package db

import (
	"bytes"
	"context"
	"database/sql"
	"os"
	"testing"
)

// TestAuditChainIntact pins the happy path: sequential entries verify clean.
func TestAuditChainIntact(t *testing.T) {
	repo := openEphemeralSchemaDB(t)
	if err := EnsureAdditiveColumns(repo.RawDB()); err != nil {
		t.Fatalf("ensure columns: %v", err)
	}
	ctx := context.Background()
	// Clear any bootstrap audit entries so the chain starts fresh.
	if _, err := repo.RawDB().Exec(`DELETE FROM auditLog`); err != nil {
		t.Fatal(err)
	}
	for i := 0; i < 5; i++ {
		entry := AuditLogEntry{
			Actor:  "test",
			Action: "write",
			Target: "key-" + string(rune('a'+i)),
		}
		if err := repo.RecordAuditChainEntry(ctx, entry); err != nil {
			t.Fatalf("entry %d: %v", i, err)
		}
	}
	status, err := repo.VerifyAuditChain(ctx)
	if err != nil {
		t.Fatalf("verify: %v", err)
	}
	if !status.Intact {
		t.Errorf("chain broken at %s (id %d)", status.BrokenAt, status.BrokenID)
	}
	if status.Total < 5 {
		t.Errorf("total = %d, want >= 5", status.Total)
	}
}

// TestAuditChainTamperDetection pins the security contract: a direct SQL
// update that changes an entry's action breaks the chain at that row.
func TestAuditChainTamperDetection(t *testing.T) {
	repo := openEphemeralSchemaDB(t)
	if err := EnsureAdditiveColumns(repo.RawDB()); err != nil {
		t.Fatalf("ensure columns: %v", err)
	}
	ctx := context.Background()
	if _, err := repo.RawDB().Exec(`DELETE FROM auditLog`); err != nil {
		t.Fatal(err)
	}
	for i := 0; i < 3; i++ {
		entry := AuditLogEntry{Actor: "test", Action: "write"}
		if err := repo.RecordAuditChainEntry(ctx, entry); err != nil {
			t.Fatalf("entry %d: %v", i, err)
		}
	}
	// Tamper with entry 2 (the middle one).
	if _, err := repo.RawDB().Exec(`UPDATE auditLog SET action = 'tampered' WHERE id = 2`); err != nil {
		t.Fatal(err)
	}
	status, err := repo.VerifyAuditChain(ctx)
	if err != nil {
		t.Fatalf("verify: %v", err)
	}
	if status.Intact {
		t.Error("tampered chain verified as intact")
	}
	if status.BrokenID == 0 {
		t.Error("broken location not reported")
	}
}

func TestEnsureAuditChainColumnsIsIdempotent(t *testing.T) {
	repo := openEphemeralSchemaDB(t)
	for i := 0; i < 2; i++ {
		if err := EnsureAuditChainColumns(repo.RawDB()); err != nil {
			t.Fatalf("call %d: %v", i, err)
		}
	}

	rows, err := repo.RawDB().Query(`PRAGMA table_info(auditLog)`)
	if err != nil {
		t.Fatalf("table info: %v", err)
	}
	defer rows.Close()
	found := map[string]bool{}
	for rows.Next() {
		var cid, notNull, pk int
		var name, colType string
		var dflt sql.NullString
		if err := rows.Scan(&cid, &name, &colType, &notNull, &dflt, &pk); err != nil {
			t.Fatalf("scan column: %v", err)
		}
		found[name] = true
	}
	if err := rows.Err(); err != nil {
		t.Fatalf("read table info: %v", err)
	}
	if !found["prevHash"] || !found["entryHash"] {
		t.Fatalf("chain columns missing: %v", found)
	}

	var indexes int
	if err := repo.RawDB().QueryRow(
		`SELECT COUNT(*) FROM sqlite_master WHERE type = 'index' AND name = 'idx_audit_prev_hash'`,
	).Scan(&indexes); err != nil {
		t.Fatalf("count index: %v", err)
	}
	if indexes != 1 {
		t.Fatalf("prevHash index count = %d, want 1", indexes)
	}
}

// TestVerifyAuditChain_ChecksRowsErr pins S2 deterministically: the loop must
// call rows.Err() after rows.Next() ends, otherwise a read that fails partway
// returns a silent "intact" verdict over the rows it happened to see. This is a
// source guard because a sqlite cancel cannot be made to fail mid-scan reliably
// in-process; the behavioural test below covers the readable path.
func TestVerifyAuditChain_ChecksRowsErr(t *testing.T) {
	src, err := os.ReadFile("auditlog_chain.go")
	if err != nil {
		t.Fatalf("read source: %v", err)
	}
	i := bytes.Index(src, []byte("func (r *Repo) VerifyAuditChain"))
	if i < 0 {
		t.Fatal("VerifyAuditChain not found")
	}
	body := src[i:]
	// Trim at the next top-level func to keep the check local.
	const nextFunc = "\nfunc "
	if j := bytes.Index(body[len("func (r *Repo) VerifyAuditChain"):], []byte(nextFunc)); j >= 0 {
		body = body[:len("func (r *Repo) VerifyAuditChain")+j]
	}
	if !bytes.Contains(body, []byte("rows.Next()")) {
		t.Fatal("VerifyAuditChain no longer loops rows.Next()")
	}
	if !bytes.Contains(body, []byte("rows.Err()")) {
		t.Error("VerifyAuditChain does not check rows.Err(); a truncated read would report intact")
	}
}
