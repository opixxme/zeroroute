// 9RouterX — source port and modifications by https://github.com/yanstd888/ — https://t.me/aiclub_id
// ZRouterX — fork of 9RouterX by yanstd888 (https://github.com/yanstd888/9routerx), maintained by zaiyin (https://github.com/zaiyin/zrouterx)
package db

import (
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
func (r *Repo) GetMonitoringCounts() (MonitoringCounts, error) {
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
		if err := r.db.QueryRow( //nolint:noctx
			fmt.Sprintf("SELECT COUNT(*) FROM %s", c.table),
		).Scan(c.dst); err != nil {
			return MonitoringCounts{}, fmt.Errorf("count %s: %w", c.table, err)
		}
	}
	return out, nil
}

// TopClientKey is one caller in the usage ledger's window: the masked client
// key as recorded in usageHistory.clientKey, its request count and its
// summed reported tokens. The name is resolved by the caller (the ledger
// stores only the masked value, never the key itself).
type TopClientKey struct {
	ClientKey string `json:"clientKey"`
	Requests  int    `json:"requests"`
	Tokens    int64  `json:"tokens"`
}

// GetTopClientKeys returns the heaviest callers since the RFC3339 cutoff,
// most tokens first. Rows with an empty clientKey (traffic without a client
// key, e.g. the dashboard's own probes) are excluded: they have no key to
// rank. `limit` is clamped to 1..50.
func (r *Repo) GetTopClientKeys(since string, limit int) ([]TopClientKey, error) {
	if limit < 1 {
		limit = 1
	}
	if limit > 50 {
		limit = 50
	}
	rows, err := r.db.Query( //nolint:noctx,rowserrcheck
		`SELECT clientKey, COUNT(*), COALESCE(SUM(promptTokens + completionTokens), 0)
		   FROM usageHistory
		  WHERE timestamp >= ? AND clientKey != ''
		  GROUP BY clientKey ORDER BY 3 DESC LIMIT ?`, since, limit)
	if err != nil {
		return nil, fmt.Errorf("top client keys: %w", err)
	}
	defer func() { _ = rows.Close() }()
	out := []TopClientKey{}
	for rows.Next() {
		var t TopClientKey
		if err := rows.Scan(&t.ClientKey, &t.Requests, &t.Tokens); err != nil {
			return nil, fmt.Errorf("scan top client key: %w", err)
		}
		out = append(out, t)
	}
	if err := rows.Err(); err != nil {
		return nil, fmt.Errorf("read top client keys: %w", err)
	}
	return out, nil
}
