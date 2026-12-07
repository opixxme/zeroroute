// 9RouterX — source port and modifications by https://github.com/yanstd888/ — https://t.me/aiclub_id
// ZRouterX — fork of 9RouterX by yanstd888 (https://github.com/yanstd888/9routerx), maintained by zaiyin (https://github.com/zaiyin/zrouterx)
package db

import (
	"database/sql"
	"errors"
	"fmt"
	"time"
)

// ErrNoIPBlocklistTable reports that this database has no ipBlacklist table.
// A database created before the Admin spam/abuse panel answers this, and
// such a database simply has no blocked IPs. It is a distinct error on
// purpose, mirroring ErrNoPlansTable: a failed blocklist read is a storage
// failure, while a database without the table is not an outage.
var ErrNoIPBlocklistTable = errors.New("ipblocklist: table does not exist")

// blocklistTableMissing reports whether the ipBlacklist table is absent. A
// failure to answer is an error, not an absence: a broken database must not
// read as a database without a blocklist.
func (r *Repo) blocklistTableMissing() (bool, error) {
	if r == nil || r.db == nil {
		return true, nil
	}
	var name string
	err := r.db.QueryRow( //nolint:noctx
		`SELECT name FROM sqlite_master WHERE type = 'table' AND name = ? LIMIT 1`,
		"ipBlacklist",
	).Scan(&name)
	if errors.Is(err, sql.ErrNoRows) {
		return true, nil
	}
	if err != nil {
		return false, err
	}
	return name != "ipBlacklist", nil
}

// classifyBlocklistReadError turns a failed blocklist read into either
// ErrNoIPBlocklistTable (the table is absent) or the original error. The
// table check runs only after a query has already failed, so the happy path
// pays nothing for it.
func (r *Repo) classifyBlocklistReadError(err error) error {
	if err == nil || errors.Is(err, sql.ErrNoRows) {
		return err
	}
	missing, checkErr := r.blocklistTableMissing()
	if checkErr == nil && missing {
		return ErrNoIPBlocklistTable
	}
	return err
}

// BlockedIP is one row of the ipBlacklist table: an operator-blocked client
// IP for the Admin spam/abuse panel (9Router Pro Priority 5 port). Blocked
// IPs are refused with 403 on every public LLM endpoint before any provider
// call; the dashboard login is never gated by it.
type BlockedIP struct {
	IP        string `json:"ip"`
	Reason    string `json:"reason"`
	CreatedAt string `json:"createdAt"`
	CreatedBy string `json:"createdBy"`
}

// ListBlockedIPs returns every blocked IP, newest first. A missing table
// (a database bootstrapped before the table existed) reads as an empty list
// rather than an error: the blocklist is advisory state, and a fresh boot
// creates the table before any request is served.
func (r *Repo) ListBlockedIPs() ([]BlockedIP, error) {
	rows, err := r.db.Query( //nolint:noctx,rowserrcheck
		`SELECT ip, COALESCE(reason, ''), createdAt, COALESCE(createdBy, '') FROM ipBlacklist ORDER BY createdAt DESC`)
	if err != nil {
		if errors.Is(r.classifyBlocklistReadError(err), ErrNoIPBlocklistTable) {
			return []BlockedIP{}, nil
		}
		return nil, fmt.Errorf("list blocked IPs: %w", err)
	}
	defer func() { _ = rows.Close() }()
	out := []BlockedIP{}
	for rows.Next() {
		var b BlockedIP
		if err := rows.Scan(&b.IP, &b.Reason, &b.CreatedAt, &b.CreatedBy); err != nil {
			return nil, fmt.Errorf("scan blocked IP: %w", err)
		}
		out = append(out, b)
	}
	if err := rows.Err(); err != nil {
		return nil, fmt.Errorf("read blocked IPs: %w", err)
	}
	return out, nil
}

// UpsertBlockedIP inserts or refreshes one blocklist row.
func (r *Repo) UpsertBlockedIP(ip, reason, by string) error {
	if _, err := r.db.Exec( //nolint:noctx,rowserrcheck
		`INSERT INTO ipBlacklist (ip, reason, createdAt, createdBy) VALUES (?, ?, ?, ?)
		 ON CONFLICT(ip) DO UPDATE SET reason = excluded.reason, createdAt = excluded.createdAt, createdBy = excluded.createdBy`,
		ip, reason, time.Now().UTC().Format(time.RFC3339), by); err != nil {
		return fmt.Errorf("upsert blocked IP: %w", err)
	}
	return nil
}

// DeleteBlockedIP removes one blocklist row. Removing a row that is not
// there is a no-op, not an error.
func (r *Repo) DeleteBlockedIP(ip string) error {
	if _, err := r.db.Exec( //nolint:noctx,rowserrcheck
		`DELETE FROM ipBlacklist WHERE ip = ?`, ip); err != nil {
		return fmt.Errorf("delete blocked IP: %w", err)
	}
	return nil
}
