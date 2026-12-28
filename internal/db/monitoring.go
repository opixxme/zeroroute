// 9RouterX — source port and modifications by https://github.com/yanstd888/ — https://t.me/aiclub_id
// ZRouterX — fork of 9RouterX by yanstd888 (https://github.com/yanstd888/9routerx), maintained by zaiyin (https://github.com/zaiyin/zrouterx)
package db

import (
	"context"
	"fmt"
)

// MonitoringCounts is the four headline totals the Monitoring Dashboard
// shows: providers (connections), proxy pools, combos and API keys. Each is
// a single COUNT(*) so the read stays cheap on a large install.
type MonitoringCounts struct {
	Providers  int `json:"providers"`
	ProxyPools int `json:"proxyPools"`
	Combos     int `json:"combos"`
	APIKeys    int `json:"apiKeys"`
}

// GetMonitoringCounts returns the four headline totals in one round trip per
// table. Counts include inactive rows: the dashboard is an inventory view,
// and the active split lives on the pages that own each collection.
func (r *Repo) GetMonitoringCounts(ctx context.Context) (MonitoringCounts, error) {
	var out MonitoringCounts
	counts := []struct {
		dst   *int
		table string
	}{
		{&out.Providers, "providerConnections"},
		{&out.ProxyPools, "proxyPools"},
		{&out.Combos, "combos"},
		{&out.APIKeys, "apiKeys"},
	}
	for _, c := range counts {
		if err := r.db.QueryRowContext(ctx,
			fmt.Sprintf("SELECT COUNT(*) FROM %s", c.table),
		).Scan(c.dst); err != nil {
			return MonitoringCounts{}, fmt.Errorf("count %s: %w", c.table, err)
		}
	}
	return out, nil
}

// TopClientKey is one caller in the usage ledger's window: the masked client
// key as recorded in usageHistory.clientKey, its request count and its
// summed reported tokens. A missing or ambiguous mask has no name.
type TopClientKey struct {
	ClientKey string `json:"clientKey"`
	Name      string `json:"name"`
	Requests  int    `json:"requests"`
	Tokens    int64  `json:"tokens"`
}

// GetTopClientKeys returns the heaviest callers since the RFC3339 cutoff,
// most tokens first. Rows with an empty clientKey (traffic without a client
// key, e.g. the dashboard's own probes) are excluded: they have no key to
// rank. `limit` is clamped to 1..50.
func (r *Repo) GetTopClientKeys(ctx context.Context, since string, limit int) ([]TopClientKey, error) {
	if limit < 1 {
		limit = 1
	}
	if limit > 50 {
		limit = 50
	}
	// Aggregate before joining. Only the ranked keys leave SQLite; no key
	// secrets or full policy rows are loaded into the dashboard handler.
	rows, err := r.db.QueryContext(ctx, `WITH ranked AS MATERIALIZED (
		SELECT clientKey, COUNT(*) AS requests, COALESCE(SUM(promptTokens + completionTokens), 0) AS tokens
		FROM usageHistory WHERE timestamp >= ? AND clientKey != ''
		GROUP BY clientKey ORDER BY tokens DESC, clientKey LIMIT ?
	), names AS (
		SELECT zeroroute_key_mask(zeroroute_key_identity(key, keyDisplay)) AS mask, MAX(name) AS name
		FROM apiKeys WHERE mask IN (SELECT clientKey FROM ranked)
		GROUP BY mask HAVING COUNT(*) = 1
	)
	SELECT clientKey, requests, tokens, COALESCE(names.name, '')
	FROM ranked LEFT JOIN names ON names.mask = ranked.clientKey
	ORDER BY tokens DESC, clientKey`, since, limit)
	if err != nil {
		return nil, fmt.Errorf("top client keys: %w", err)
	}
	defer func() { _ = rows.Close() }()
	out := []TopClientKey{}
	for rows.Next() {
		var t TopClientKey
		if err := rows.Scan(&t.ClientKey, &t.Requests, &t.Tokens, &t.Name); err != nil {
			return nil, fmt.Errorf("scan top client key: %w", err)
		}
		out = append(out, t)
	}
	if err := rows.Err(); err != nil {
		return nil, fmt.Errorf("read top client keys: %w", err)
	}
	return out, nil
}
