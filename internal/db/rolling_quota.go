// 9RouterX — derived from the work of https://github.com/yanstd888/ — port and modifications by the maintainers — https://t.me/aiclub_id
// ZRouterX — fork of 9RouterX by yanstd888 (https://github.com/yanstd888/9routerx), maintained by zaiyin (https://github.com/zaiyin/zrouterx)
package db

import (
	"context"
	"database/sql"
	"fmt"
	"strings"
	"time"

	"zrouterx/proxy/internal/handlerutil"
	"zrouterx/proxy/internal/models"
	"zrouterx/proxy/internal/quota"
)

// Rolling token quota (9Router Pro Priority 2).
//
// The window slides from now (24h / 7d / 30d / All-time), unlike the
// calendar BudgetPeriod, and unlike the lifetime tokenQuota it is bounded
// by a timestamp floor instead of by the key's whole life. The spend is
// summed from usageHistory — the same ledger the lifetime quota reads —
// with two extra terms:
//
//   - a timestamp floor (the window), and
//   - a row-id reset mark (rollingQuotaResetId), the same mark shape
//     quotaResetId is for the lifetime quota, so a reset in the same
//     second as the spend that exhausted the key still takes effect.
//
// The prune carryover (usageLedgerCarryover) holds spend whose rows the
// ledger prune already deleted. Those rows have no timestamp left, so
// their age inside a 24h/7d/30d window is unknowable: the carryover counts
// only for the All-time window, and is excluded from the sliding ones.
// A key whose history was pruned therefore reads its sliding windows
// slightly low rather than being charged for tokens of unknown age.

const rollingQuotaResetColumn = "rollingQuotaResetId"

// ResetApiKeyRollingQuota marks a key's rolling window as fresh from the
// current end of its history and returns the mark. The lifetime quota's
// mark is untouched: resetting the rolling window must not forgive the
// lifetime budget, and resetting the lifetime budget (ResetApiKeyQuota)
// must not forgive the rolling one — the two marks are independent by
// design. The carryover is cleared in the same transaction for the same
// reason ResetApiKeyQuota clears it: a reset says "measure from here",
// and "here" is after everything already recorded.
func (r *Repo) ResetApiKeyRollingQuota(ctx context.Context, keyID string) (int, error) {
	if r == nil || r.db == nil {
		return 0, fmt.Errorf("reset api key rolling quota: nil repo")
	}
	if keyID == "" {
		return 0, fmt.Errorf("reset api key rolling quota: empty apiKey id")
	}

	tx, err := r.db.BeginTx(ctx, nil)
	if err != nil {
		return 0, fmt.Errorf("reset api key rolling quota %s: begin: %w", keyID, err)
	}
	defer tx.Rollback() //nolint:errcheck // no-op after a successful Commit

	var watermark int64
	if err := tx.QueryRowContext(ctx, `SELECT COALESCE(MAX(id), 0) FROM usageHistory`).Scan(&watermark); err != nil {
		return 0, fmt.Errorf("reset api key rolling quota %s: read history mark: %w", keyID, err)
	}

	res, err := tx.ExecContext(ctx, `UPDATE apiKeys SET `+rollingQuotaResetColumn+` = ? WHERE id = ?`, watermark, keyID)
	if err != nil {
		return 0, fmt.Errorf("reset api key rolling quota %s: %w", keyID, err)
	}
	if n, err := res.RowsAffected(); err == nil && n == 0 {
		return 0, errNoSuchApiKey
	}

	if _, err := tx.ExecContext(ctx, `DELETE FROM usageLedgerCarryover WHERE keyId = ?`, keyID); err != nil {
		return 0, fmt.Errorf("reset api key rolling quota %s: clear carried usage: %w", keyID, err)
	}
	if err := tx.Commit(); err != nil {
		return 0, fmt.Errorf("reset api key rolling quota %s: commit: %w", keyID, err)
	}
	return int(watermark), nil
}

// RollingQuotaResetID returns the usageHistory row id a key's rolling quota
// is measured from, or 0 when it has never been reset. An unknown key, and
// a database created before this column existed, both answer 0 — the
// All-time window reads the key's whole life, not an error.
func (r *Repo) RollingQuotaResetID(ctx context.Context, keyID string) (int, error) {
	if r == nil || r.db == nil || keyID == "" {
		return 0, nil
	}
	var mark sql.NullInt64
	err := r.db.QueryRowContext(ctx,
		`SELECT `+rollingQuotaResetColumn+` FROM apiKeys WHERE id = ? LIMIT 1`, keyID,
	).Scan(&mark)
	if err == sql.ErrNoRows {
		return 0, nil
	}
	if err != nil {
		return 0, nil
	}
	if mark.Valid && mark.Int64 > 0 {
		return int(mark.Int64), nil
	}
	return 0, nil
}

// RollingTokensForKey sums one key's prompt+completion tokens inside a
// rolling window, for the quota engine (quota.Reader). since is the RFC3339
// floor from quota.ResolveWindow; "" reads the whole ledger (All-time).
// includeCarryover adds the prune carryover, which only the All-time
// window passes as true — pruned rows have no timestamp, so their age
// inside a sliding window is unknowable.
//
// The reset mark is resolved by key ID, not by secret: a hashed row holds
// no plaintext to match on, so a lookup by secret would find no mark and
// silently measure from the key's whole life — the reset the operator just
// pressed, ignored. (The lifetime quota's quotaResetIDForKey has the same
// shape, but the limiter never calls it: quotaCheck reads by ID.)
func (r *Repo) RollingTokensForKey(ctx context.Context, keyID, rawKey, since string, includeCarryover bool) (int64, error) {
	if r == nil || r.db == nil || rawKey == "" {
		return 0, nil
	}
	mark, err := r.RollingQuotaResetID(ctx, keyID)
	if err != nil {
		return 0, err
	}
	return r.rollingTokensSince(ctx, keyID, rawKey, since, mark, includeCarryover)
}

// rollingTokensSince is the shared sum behind the engine reader and the
// dashboard readers: history rows after the reset mark and inside the
// timestamp floor, plus the carryover when the caller asks for it.
func (r *Repo) rollingTokensSince(ctx context.Context, keyID, secret, since string, mark int, includeCarryover bool) (int64, error) {
	if secret == "" {
		return 0, nil
	}
	masked := handlerutil.MaskAPIKey(secret)
	history := `COALESCE(SUM(COALESCE(promptTokens,0) + COALESCE(completionTokens,0)), 0)
	   FROM usageHistory WHERE (clientKey = ? OR apiKey = ?)`
	args := []any{masked, secret}
	if masked != secret {
		history = `COALESCE(SUM(COALESCE(promptTokens,0) + COALESCE(completionTokens,0)), 0)
	   FROM usageHistory WHERE (clientKey = ? OR apiKey = ? OR apiKey = ?)`
		args = append(args, masked)
	}
	if mark > 0 {
		history += ` AND id > ?`
		args = append(args, mark)
	}
	if since != "" {
		history += ` AND timestamp >= ?`
		args = append(args, since)
	}
	carryover := `0`
	carryoverArg := []any{}
	if includeCarryover {
		if keyID != "" {
			carryover = `COALESCE((SELECT tokens FROM usageLedgerCarryover WHERE keyId = ?), 0)`
			carryoverArg = []any{keyID}
		} else {
			carryover = `COALESCE((SELECT tokens FROM usageLedgerCarryover WHERE keyId = (SELECT id FROM apiKeys WHERE key = ? LIMIT 1)), 0)`
			carryoverArg = []any{secret}
		}
	}
	query := `SELECT (SELECT ` + history + `) + ` + carryover
	args = append(args, carryoverArg...)

	var used int64
	if err := r.db.QueryRowContext(ctx, query, args...).Scan(&used); err != nil {
		return 0, fmt.Errorf("get api key rolling token usage: %w", err)
	}
	return used, nil
}

// GetRollingTokenUsageByID is the dashboard's per-key reader: it resolves
// the key's window, history spellings and reset mark from the row the id
// names, so the operator's progress bar and the limiter's own refusal are
// computed from the same numbers. A key with no rolling quota configured
// answers 0 — the dashboard renders no bar for it.
func (r *Repo) GetRollingTokenUsageByID(ctx context.Context, keyID string) (int, error) {
	if r == nil || r.db == nil || keyID == "" {
		return 0, nil
	}
	row, err := r.GetApiKeyByID(keyID)
	if err != nil {
		return 0, err
	}
	if row == nil {
		return 0, nil
	}
	ceiling := 0
	if row.RollingTokenQuota != nil {
		ceiling = *row.RollingTokenQuota
	}
	if ceiling <= 0 || !quota.IsValidWindow(row.RollingTokenQuotaWindow) {
		return 0, nil
	}
	mark, err := r.RollingQuotaResetID(ctx, keyID)
	if err != nil {
		return 0, err
	}
	resolved := quota.ResolveWindow(row.RollingTokenQuotaWindow, time.Now())
	used, err := r.rollingTokensSince(ctx, keyID, LedgerIdentity(row), resolved.Since, mark, row.RollingTokenQuotaWindow == quota.WindowAll)
	if err != nil {
		return 0, err
	}
	return int(used), nil
}

// rollingTokenUsageBatchQuery renders the one-statement page read for n
// keys. Each key carries its own window floor and reset mark through the
// CTE — windows differ per key, so the floor cannot be a single bound
// parameter. The OR across clientKey/apiKey is the same one the lifetime
// batch read uses, answered through idx_uh_clientkey_tok /
// idx_uh_apikey_tok; the timestamp floor is served by idx_uh_ts.
func rollingTokenUsageBatchQuery(n int) string {
	rows := make([]string, n)
	for i := range rows {
		rows[i] = "(?,?,?,?,?,?)"
	}
	return `WITH k(keyId, rawKey, maskedKey, mark, since, carry) AS (VALUES ` + strings.Join(rows, ",") + `)
SELECT k.keyId,
  (SELECT COALESCE(SUM(COALESCE(u.promptTokens,0) + COALESCE(u.completionTokens,0)), 0)
     FROM usageHistory u
     WHERE (u.clientKey = k.maskedKey OR u.apiKey = k.rawKey OR u.apiKey = k.maskedKey)
       AND u.id > k.mark
       AND (k.since = '' OR u.timestamp >= k.since))
  + CASE WHEN k.carry = 1 THEN COALESCE((SELECT tokens FROM usageLedgerCarryover WHERE keyId = k.keyId), 0) ELSE 0 END
  AS used
FROM k`
}

// GetRollingTokenUsageForKeys returns every key's rolling-window spend in
// one statement, keyed by apiKey id — the batched page read behind GET
// /api/keys' rollingQuotaUsage field, following GetApiKeyTokenUsageForKeys.
// Keys without a rolling quota configured are present with 0; a schema
// without the rolling columns answers the same way, through the per-key
// reader's own degradation.
func (r *Repo) GetRollingTokenUsageForKeys(ctx context.Context, keys []*models.APIKey) (map[string]int, error) {
	out := make(map[string]int, len(keys))
	if r == nil || r.db == nil || len(keys) == 0 {
		return out, nil
	}

	placeholders := make([]string, 0, len(keys))
	ids := make([]any, 0, len(keys))
	seen := make(map[string]bool, len(keys))
	pending := make([]*models.APIKey, 0, len(keys))
	for _, k := range keys {
		secret := LedgerIdentity(k)
		if k == nil || k.ID == "" || secret == "" || seen[k.ID] {
			continue
		}
		seen[k.ID] = true
		out[k.ID] = 0
		// A key with no rolling quota configured is present with 0 and
		// never enters the statement: its spend is not a quota spend, and
		// summing its whole history here would report a number the
		// dashboard would render as usage against a ceiling of zero.
		ceiling := 0
		if k.RollingTokenQuota != nil {
			ceiling = *k.RollingTokenQuota
		}
		if ceiling <= 0 || !quota.IsValidWindow(k.RollingTokenQuotaWindow) {
			continue
		}
		pending = append(pending, k)
		placeholders = append(placeholders, "?")
		ids = append(ids, k.ID)
	}
	if len(placeholders) == 0 {
		return out, nil
	}

	marks := make(map[string]int64, len(ids))
	markRows, err := r.db.QueryContext(ctx,
		`SELECT id, `+rollingQuotaResetColumn+` FROM apiKeys WHERE id IN (`+strings.Join(placeholders, ",")+`)`,
		ids...)
	if err != nil {
		return r.rollingTokenUsageByRow(ctx, pending, out)
	}
	defer func() { _ = markRows.Close() }()

	for markRows.Next() {
		var keyID string
		var mark sql.NullInt64
		if err := markRows.Scan(&keyID, &mark); err != nil {
			return nil, fmt.Errorf("get rolling token usage for keys: read mark: %w", err)
		}
		if mark.Valid {
			marks[keyID] = mark.Int64
		}
	}
	if err := markRows.Err(); err != nil {
		return nil, fmt.Errorf("get rolling token usage for keys: read mark: %w", err)
	}

	now := time.Now()
	args := make([]any, 0, 6*len(pending))
	cteRows := make([]string, 0, len(pending))
	for _, k := range pending {
		secret := LedgerIdentity(k)
		ceiling := 0
		if k.RollingTokenQuota != nil {
			ceiling = *k.RollingTokenQuota
		}
		since := ""
		carry := 0
		if ceiling > 0 && quota.IsValidWindow(k.RollingTokenQuotaWindow) {
			resolved := quota.ResolveWindow(k.RollingTokenQuotaWindow, now)
			since = resolved.Since
			if k.RollingTokenQuotaWindow == quota.WindowAll {
				carry = 1
			}
		}
		cteRows = append(cteRows, "(?,?,?,?,?,?)")
		args = append(args, k.ID, secret, handlerutil.MaskAPIKey(secret), marks[k.ID], since, carry)
	}

	rows, err := r.db.QueryContext(ctx, rollingTokenUsageBatchQuery(len(cteRows)), args...)
	if err != nil {
		return r.rollingTokenUsageByRow(ctx, pending, out)
	}
	defer func() { _ = rows.Close() }()

	for rows.Next() {
		var keyID string
		var used sql.NullInt64
		if err := rows.Scan(&keyID, &used); err != nil {
			return nil, fmt.Errorf("get rolling token usage for keys: scan: %w", err)
		}
		out[keyID] = int(used.Int64)
	}
	if err := rows.Err(); err != nil {
		return nil, fmt.Errorf("get rolling token usage for keys: %w", err)
	}
	return out, nil
}

// rollingTokenUsageByRow resolves a page's spend through the per-key
// reader, preserving that reader's own degradation rules for callers on a
// schema the batched statement cannot compile against.
func (r *Repo) rollingTokenUsageByRow(ctx context.Context, keys []*models.APIKey, out map[string]int) (map[string]int, error) {
	for _, k := range keys {
		used, err := r.GetRollingTokenUsageByID(ctx, k.ID)
		if err != nil {
			return nil, err
		}
		out[k.ID] = used
	}
	return out, nil
}
