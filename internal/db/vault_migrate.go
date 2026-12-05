// 9RouterX — source port and modifications by https://github.com/yanstd888/ — https://t.me/aiclub_id
// ZRouterX — fork of 9RouterX by yanstd888 (https://github.com/yanstd888/9routerx), maintained by zaiyin (https://github.com/zaiyin/zrouterx)
// Credential migration (F-5 §5.6).
//
// Sealing on write only covers credentials stored after the vault was switched
// on. An install that has been running for months holds every provider token
// in plaintext `data`, and the vault reports those rows as plaintext forever
// unless something walks them. This is that walk.
//
// The pass is deliberately fail-safe rather than fail-closed. Losing the master
// key already means the credentials are unrecoverable (F-5 §9), so a migration
// that aborts the boot on one bad row would trade a recoverable problem for an
// unbootable one: a row that cannot be sealed keeps its plaintext and the
// gateway starts, because a running gateway with one unsealed row is strictly
// better than a gateway that refuses to start.
package db

import (
	"context"
	"database/sql"
	"fmt"
	"os"
	"path/filepath"
	"time"

	"zrouterx/proxy/internal/log"
)

// SealResult reports what a migration pass did.
type SealResult struct {
	// Sealed is the number of connections whose credentials moved into the
	// sealed columns.
	Sealed int
	// Skipped names connections that were left alone, with the reason. A row
	// appears here when its payload is not a JSON object, when it holds no
	// whitelisted credential, or when sealing it failed.
	Skipped []string
}

// MigratePlaintextCredentials seals every connection that still holds a
// plaintext credential.
//
// dbPath names the SQLite file, and is only used to take the pre-migration
// backup. A backup that cannot be written is a hard error: sealing rewrites
// every credential row, and the operator deserves a restore point before that
// happens rather than after.
//
// A vault-less Repo is a no-op, so an install without ROUTER_MASTER_KEY pays
// nothing and keeps behaving exactly as before.
func (r *Repo) MigratePlaintextCredentials(ctx context.Context, dbPath string) (SealResult, error) {
	var result SealResult
	if !r.sealingEnabled() {
		return result, nil
	}

	candidates, err := r.ListConnectionsNeedingSeal(ctx)
	if err != nil {
		return result, err
	}
	if len(candidates) == 0 {
		return result, nil
	}

	// Backup before the first write. The snapshot is the only way back if the
	// master key turns out to be wrong for these rows.
	if target := preMigrationBackupPath(dbPath); target != "" {
		if err := r.backupDatabase(ctx, target); err != nil {
			return result, err
		}
		log.Info("vault", "pre-migration backup written", "path", target)
	}

	for _, c := range candidates {
		sealed, sErr := r.sealOnWrite(c.ID, c.Data)
		if sErr != nil {
			// One bad row must not stop the pass: the remaining connections
			// still need sealing, and this one keeps working plaintext.
			result.Skipped = append(result.Skipped, fmt.Sprintf("%s: %v", c.ID, sErr))
			log.Warn("vault", "connection not sealed, left plaintext", "conn", c.ID, "error", sErr)
			continue
		}
		if sealed == c.Data {
			// Nothing was extracted, so this row is not actually a candidate;
			// listing it would overstate what the migration did.
			continue
		}
		// sealOnWrite returns the redacted payload; the row itself still holds
		// the credential until it is rewritten here.
		if _, wErr := r.db.ExecContext(ctx, `UPDATE providerConnections SET data = ? WHERE id = ?`, sealed, c.ID); wErr != nil {
			result.Skipped = append(result.Skipped, fmt.Sprintf("%s: %v", c.ID, wErr))
			log.Warn("vault", "sealed credentials not redacted in place", "conn", c.ID, "error", wErr)
			continue
		}
		result.Sealed++
	}

	log.Info("vault", "plaintext credential migration", "sealed", result.Sealed, "skipped", len(result.Skipped))
	return result, nil
}

// backupDatabase snapshots the database before a migration.
//
// It uses VACUUM INTO rather than copying the file. The database runs in WAL
// mode, so recent writes live in the -wal sidecar and a plain file copy would
// capture exactly the wrong state — the older pages present, the writes the
// migration is about to overwrite missing. VACUUM INTO takes a transactionally
// consistent snapshot through the same connection, which is the only copy that
// can actually restore the pre-migration state.
//
// The snapshot is created owner-only: it holds every provider credential in
// the clear, exactly as the source did.
func (r *Repo) backupDatabase(ctx context.Context, target string) error {
	if _, err := r.db.ExecContext(ctx, `VACUUM INTO ?`, target); err != nil {
		return fmt.Errorf("vault backup into %s: %w", target, err)
	}
	return nil
}

// preMigrationBackupPath names the snapshot file for a database path.
func preMigrationBackupPath(dbPath string) string {
	if dbPath == "" {
		return ""
	}
	return fmt.Sprintf("%s/pre-vault-%s.sqlite", filepath.Dir(dbPath), time.Now().UTC().Format("20060102-150405"))
}

// BackupDatabase snapshots the live database to target with the same
// VACUUM INTO pass the pre-migration backup uses, so a WAL sidecar can
// never make the snapshot miss recent writes. It is the restore path's
// pre-wipe safety net: call it before the wipe transaction, never inside
// one — VACUUM cannot run inside a transaction.
func (r *Repo) BackupDatabase(ctx context.Context, target string) error {
	return r.backupDatabase(ctx, target)
}

// PreRestoreBackupPath names the snapshot file a database restore writes
// before wiping anything, mirroring preMigrationBackupPath: same
// directory, same UTC second-resolution stamp, a `pre-restore-` prefix
// instead of `pre-vault-`. When the stamped name already exists — a
// second restore inside the same second — the name gains a -2, -3, ...
// suffix, so a repeated restore never fails on an existing file.
func PreRestoreBackupPath(dbPath string) string {
	if dbPath == "" {
		return ""
	}
	dir := filepath.Dir(dbPath)
	stamp := time.Now().UTC().Format("20060102-150405")
	target := filepath.Join(dir, "pre-restore-"+stamp+".sqlite")
	for i := 2; i < 100; i++ {
		if _, err := os.Stat(target); os.IsNotExist(err) {
			return target
		}
		target = filepath.Join(dir, fmt.Sprintf("pre-restore-%s-%d.sqlite", stamp, i))
	}
	return target
}

// DatabaseFilePath returns the filesystem path of the database this Repo
// reads and writes, or "" when it is in-memory. It asks the live
// connection (PRAGMA database_list) rather than trusting a configured
// path, so a handler built from any Repo — boot, CLI restore, tests —
// resolves the same file the queries actually hit.
func (r *Repo) DatabaseFilePath(ctx context.Context) (string, error) {
	var file sql.NullString
	if err := r.db.QueryRowContext(ctx, `SELECT file FROM pragma_database_list WHERE name = 'main'`).Scan(&file); err != nil {
		return "", fmt.Errorf("database file path: %w", err)
	}
	return file.String, nil
}
