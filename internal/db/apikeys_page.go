package db

import (
	"context"
	"fmt"
	"strings"

	"zrouterx/proxy/internal/models"
)

type APIKeyPillPhase string

const (
	APIKeyPillOff     APIKeyPillPhase = "off"
	APIKeyPillForward APIKeyPillPhase = "forward"
	APIKeyPillReverse APIKeyPillPhase = "reverse"
)

type APIKeySort string

const (
	APIKeySortNewest   APIKeySort = "newest"
	APIKeySortName     APIKeySort = "name"
	APIKeySortRequests APIKeySort = "requests"
)

type APIKeyPageOptions struct {
	Page     int
	PageSize int
	Search   string
	Active   APIKeyPillPhase
	Requests APIKeyPillPhase
	Tokens   APIKeyPillPhase
	Unused   APIKeyPillPhase
	Sort     APIKeySort
}

type APIKeyInventoryMetrics struct {
	Total    int   `json:"total"`
	Active   int   `json:"active"`
	Requests int64 `json:"requests"`
	Tokens   int64 `json:"tokens"`
	Unused   int   `json:"unused"`
}

type APIKeyPage struct {
	Keys       []*models.APIKey
	Pagination ConnectionPagination
	Metrics    APIKeyInventoryMetrics
	// TokenUsage is populated when token filtering already calculated spend.
	// Other pages leave it nil for the existing bounded batched enrichment.
	TokenUsage map[string]int
}

// apiKeyInventoryQuery materializes only narrow SQL rows, never full key
// models. The spend expression is the same indexed three-spelling OR as
// apiKeyTokenUsageBatchQuery: a ledger row matching several spellings counts
// once, the reset high-water mark excludes old rows, and pruned spend survives
// in carryover. Keeping the mark in a materialized CTE avoids a scalar mark
// lookup for every ledger candidate.
func apiKeyInventoryQuery(mark string, withTokens bool) string {
	base := `SELECT id, name, isActive, createdAt, COALESCE(usedCount, 0) AS usedCount,
  zeroroute_key_display(key, keyDisplay) AS keyDisplay`
	if !withTokens {
		return `WITH inventory AS (` + base + ` FROM apiKeys) `
	}
	return `WITH identities AS MATERIALIZED (` + base + `,
  zeroroute_key_identity(key, keyDisplay) AS rawKey, ` + mark + ` AS mark FROM apiKeys),
masked AS MATERIALIZED (SELECT *, zeroroute_key_mask(rawKey) AS maskedKey FROM identities),
inventory AS MATERIALIZED (SELECT *, CASE WHEN rawKey = '' THEN 0 ELSE
  (SELECT COALESCE(SUM(COALESCE(u.promptTokens, 0) + COALESCE(u.completionTokens, 0)), 0)
   FROM usageHistory u
   WHERE (u.clientKey = masked.maskedKey OR u.apiKey = masked.rawKey OR u.apiKey = masked.maskedKey)
     AND u.id > masked.mark)
  + COALESCE((SELECT tokens FROM usageLedgerCarryover WHERE keyId = masked.id), 0)
  END AS usedTokens FROM masked) `
}

func apiKeyPageWhere(opts APIKeyPageOptions) (string, []any) {
	clauses := []string{"1 = 1"}
	var args []any
	if search := strings.ToLower(strings.TrimSpace(opts.Search)); search != "" {
		clauses = append(clauses, `instr(zeroroute_key_lower(COALESCE(name, '') || ' ' || keyDisplay), ?) > 0`)
		args = append(args, search)
	}
	if opts.Active == APIKeyPillForward {
		clauses = append(clauses, `isActive = 1`)
	}
	if opts.Active == APIKeyPillReverse {
		clauses = append(clauses, `COALESCE(isActive, 0) != 1`)
	}
	if opts.Tokens == APIKeyPillForward {
		clauses = append(clauses, `usedTokens > 0`)
	}
	if opts.Tokens == APIKeyPillReverse {
		clauses = append(clauses, `usedTokens <= 0`)
	}
	if opts.Unused == APIKeyPillForward {
		clauses = append(clauses, `usedCount <= 0`)
	}
	if opts.Unused == APIKeyPillReverse {
		clauses = append(clauses, `usedCount != 0`)
	}
	return strings.Join(clauses, " AND "), args
}

func apiKeyPageOrder(opts APIKeyPageOptions, tokenColumn string) string {
	// The request pill has priority over the token pill and the select.
	if opts.Requests == APIKeyPillForward {
		return "COALESCE(usedCount, 0) DESC, createdAt DESC, id"
	}
	if opts.Requests == APIKeyPillReverse {
		return "COALESCE(usedCount, 0) ASC, createdAt DESC, id"
	}
	if opts.Tokens == APIKeyPillForward {
		return tokenColumn + " DESC, createdAt DESC, id"
	}
	if opts.Tokens == APIKeyPillReverse {
		return tokenColumn + " ASC, createdAt DESC, id"
	}
	if opts.Sort == APIKeySortName {
		return `zeroroute_key_lower(COALESCE(NULLIF(name, ''), NULLIF(zeroroute_key_display(key, keyDisplay), ''), id)) COLLATE NOCASE, createdAt DESC, id`
	}
	if opts.Sort == APIKeySortRequests {
		return "COALESCE(usedCount, 0) DESC, createdAt DESC, id"
	}
	return "COALESCE(julianday(createdAt), 0) DESC, id"
}

// apiKeyPageResetMark preserves the pre-reset-column legacy contract without
// treating a cancelled/failed schema read as a lifetime budget.
func (r *Repo) apiKeyPageResetMark(ctx context.Context) (string, error) {
	rows, err := r.db.QueryContext(ctx, `PRAGMA table_info(apiKeys)`)
	if err != nil {
		return "", err
	}
	defer rows.Close()
	mark := "0"
	for rows.Next() {
		var cid, notNull, primaryKey int
		var name, kind string
		var defaultValue any
		if err := rows.Scan(&cid, &name, &kind, &notNull, &defaultValue, &primaryKey); err != nil {
			return "", err
		}
		if name == quotaResetColumn {
			mark = "MAX(COALESCE(" + quotaResetColumn + ", 0), 0)"
		}
	}
	return mark, rows.Err()
}

// GetApiKeyPage filters and limits in SQLite before materializing governance
// columns or doing allowlist/plan enrichment. Inventory metrics deliberately
// ignore all filters. Only the selected page is returned to the handler.
func (r *Repo) GetApiKeyPage(ctx context.Context, opts APIKeyPageOptions) (APIKeyPage, error) {
	out := APIKeyPage{Keys: make([]*models.APIKey, 0)}
	if apiKeyPageFunctionsErr != nil {
		return out, apiKeyPageFunctionsErr
	}
	mark, err := r.apiKeyPageResetMark(ctx)
	if err != nil {
		return out, fmt.Errorf("get api key page schema: %w", err)
	}
	where, args := apiKeyPageWhere(opts)
	inventory := apiKeyInventoryQuery(mark, true)
	var total int
	query := inventory + `SELECT COUNT(*), COALESCE(SUM(isActive = 1), 0),
 COALESCE(SUM(usedCount), 0), COALESCE(SUM(usedTokens), 0),
 COALESCE(SUM(usedCount = 0), 0), COALESCE(SUM(CASE WHEN ` + where + ` THEN 1 ELSE 0 END), 0)
 FROM inventory`
	metrics := &out.Metrics
	if err := r.db.QueryRowContext(ctx, query, args...).Scan(&metrics.Total, &metrics.Active,
		&metrics.Requests, &metrics.Tokens, &metrics.Unused, &total); err != nil {
		return out, fmt.Errorf("get api key inventory metrics: %w", err)
	}
	out.Pagination = connectionPagination(opts.Page, opts.PageSize, total)
	withTokens := opts.Tokens == APIKeyPillForward || opts.Tokens == APIKeyPillReverse
	inventory = apiKeyInventoryQuery(mark, withTokens)
	order := apiKeyPageOrder(opts, "usedTokens")
	// Both queries order by the effective display, but only the full page
	// read has the key column. The narrow inventory already computed it.
	selectedOrder := strings.ReplaceAll(order, "zeroroute_key_display(key, keyDisplay)", "keyDisplay")
	tokenSelect := "0"
	if withTokens {
		tokenSelect = "usedTokens"
		out.TokenUsage = make(map[string]int, out.Pagination.PageSize)
	}
	query = inventory + `, selected AS MATERIALIZED (SELECT id AS keyID, ` + tokenSelect + ` AS pageUsedTokens
 FROM inventory WHERE ` + where + ` ORDER BY ` + selectedOrder + ` LIMIT ? OFFSET ?)
 ` + r.apiKeyColumnsFor() + `, selected.pageUsedTokens FROM apiKeys JOIN selected ON selected.keyID = apiKeys.id
 ORDER BY ` + apiKeyPageOrder(opts, "selected.pageUsedTokens")
	pageArgs := append(args, out.Pagination.PageSize, (out.Pagination.Page-1)*out.Pagination.PageSize)
	rows, err := r.db.QueryContext(ctx, query, pageArgs...)
	if err != nil {
		return out, fmt.Errorf("get api key page: %w", err)
	}
	defer rows.Close()
	level := r.apiKeySchema()
	for rows.Next() {
		var key models.APIKey
		dest, apply := apiKeyScan(&key, level)
		var usedTokens int
		dest = append(dest, &usedTokens)
		if err := rows.Scan(dest...); err != nil {
			return out, fmt.Errorf("scan api key page: %w", err)
		}
		apply()
		out.Keys = append(out.Keys, &key)
		if withTokens {
			out.TokenUsage[key.ID] = usedTokens
		}
	}
	if err := rows.Err(); err != nil {
		return out, fmt.Errorf("iterate api key page: %w", err)
	}
	return out, nil
}
