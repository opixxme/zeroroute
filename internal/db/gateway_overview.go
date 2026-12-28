package db

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"time"
)

// GatewayOverview is a counts-only inventory snapshot. It never reads a key
// secret or decodes connection credentials into the application process.
type GatewayOverview struct {
	TotalConnections   int64 `json:"totalConnections"`
	ActiveConnections  int64 `json:"activeConnections"`
	FailingConnections int64 `json:"failingConnections"`
	ActiveProviders    int64 `json:"activeProviders"`
	ComboCount         int64 `json:"comboCount"`
	APIKeyCount        int64 `json:"apiKeyCount"`
}

const gatewayOverviewQuery = `SELECT
	(SELECT COUNT(*) FROM providerConnections),
	(SELECT COUNT(*) FROM providerConnections WHERE isActive = 1),
	(SELECT COUNT(*) FROM providerConnections WHERE isActive = 1 AND
		NULLIF(json_extract(CASE WHEN json_valid(data) THEN data ELSE '{}' END, '$.lastError'), '') IS NOT NULL),
	(SELECT COUNT(DISTINCT provider) FROM providerConnections WHERE isActive = 1),
	(SELECT COUNT(*) FROM combos), (SELECT COUNT(*) FROM apiKeys)`

// GetGatewayOverview counts inventory from compact indexes, without reading
// connection JSON on each dashboard refresh. The partial error index is updated
// when a connection changes, not rebuilt when the dashboard polls.
func (r *Repo) GetGatewayOverview(ctx context.Context) (GatewayOverview, error) {
	var result GatewayOverview
	err := r.db.QueryRowContext(ctx, gatewayOverviewQuery).Scan(
		&result.TotalConnections, &result.ActiveConnections, &result.FailingConnections,
		&result.ActiveProviders, &result.ComboCount, &result.APIKeyCount,
	)
	if err != nil {
		return GatewayOverview{}, fmt.Errorf("get gateway overview: %w", err)
	}
	return result, nil
}

type GatewayTrafficBucket struct {
	Timestamp string `json:"timestamp"`
	Requests  int64  `json:"requests"`
}

// GatewayRecentError deliberately excludes the stored request/response body,
// connection credentials, and all key identifiers.
type GatewayRecentError struct {
	TestConnectionID string `json:"testConnectionId,omitempty"`
	RecoveredAt      string `json:"recoveredAt,omitempty"`
	RecoveryKnown    bool   `json:"recoveryKnown"`
	ProviderID       string `json:"providerId,omitempty"`
	ProviderName     string `json:"providerName,omitempty"`
	ConnectionName   string `json:"connectionName,omitempty"`
	StatusCode       int    `json:"statusCode,omitempty"`
	Count            int    `json:"count"`
	ID               string `json:"id"`
	Timestamp        string `json:"timestamp"`
	Provider         string `json:"provider"`
	Model            string `json:"model"`
}

type GatewayActivity struct {
	TodayStart          string                 `json:"todayStart"`
	UpdatedAt           string                 `json:"updatedAt"`
	TodayRequests       *int64                 `json:"todayRequests"`
	TodayTokens         int64                  `json:"todayTokens"`
	TodayFailedRequests *int64                 `json:"todayFailedRequests"`
	Traffic             []GatewayTrafficBucket `json:"traffic"`
	RecentErrors        []GatewayRecentError   `json:"recentErrors"`
}

// Fixed zero-fraction bounds include both whole-second and fractional UTC
// timestamps at the start of the window under SQLite's text ordering.
const gatewayTimestampLayout = "2006-01-02T15:04:05.000000000Z"

// gatewayActivityQuery ranges over the existing timestamp indexes. Successful
// requests are recorded in usageHistory, failed requests in requestDetails;
// canceled requests are excluded, matching Usage. Only 24 aggregates leave SQL.
// A rolling cutoff (rather than a date prefix) includes exactly the last 24h.
const gatewayActivityQuery = `SELECT
	CAST((unixepoch(timestamp) - ?) / 3600 AS INTEGER) AS bucket,
	COUNT(*), SUM(CASE WHEN timestamp >= ? THEN tokens ELSE 0 END)
	FROM (
		SELECT timestamp, COALESCE(promptTokens, 0) + COALESCE(completionTokens, 0) AS tokens
		FROM usageHistory WHERE timestamp >= ? AND timestamp < ?
		AND COALESCE(status, 'ok') IN ('', 'ok', 'success')
		UNION ALL
		SELECT timestamp, 0 AS tokens
		FROM requestDetails WHERE timestamp >= ? AND timestamp < ? AND status = 'error'
	) GROUP BY bucket`

// GetGatewayActivity reports recorded traffic, not upstream probes. Today's
// request/failure counters use the durable UTC daily rollup, which is updated
// even when request-detail logging is off. The trend and recent errors use the
// retained logs and may omit failures when logging is off or retention expires.
func (r *Repo) GetGatewayActivity(ctx context.Context, now time.Time, errorWindow time.Duration) (GatewayActivity, error) {
	now = now.UTC().Truncate(time.Second)
	start := now.Add(-24 * time.Hour)
	today := time.Date(now.Year(), now.Month(), now.Day(), 0, 0, 0, 0, time.UTC).Format(gatewayTimestampLayout)
	end := now.Format(gatewayTimestampLayout)
	floor := start.Format(gatewayTimestampLayout)
	result := GatewayActivity{
		TodayStart: today, UpdatedAt: end,
		Traffic: make([]GatewayTrafficBucket, 24), RecentErrors: make([]GatewayRecentError, 0, 5),
	}
	for i := range result.Traffic {
		result.Traffic[i].Timestamp = start.Add(time.Duration(i) * time.Hour).Format(time.RFC3339Nano)
	}
	rows, err := r.db.QueryContext(ctx, gatewayActivityQuery,
		start.Unix(), today, floor, end, floor, end)
	if err != nil {
		return GatewayActivity{}, fmt.Errorf("query gateway activity: %w", err)
	}
	defer rows.Close()
	hasTraffic := false
	for rows.Next() {
		var bucket int
		var requests, tokens int64
		if err := rows.Scan(&bucket, &requests, &tokens); err != nil {
			return GatewayActivity{}, fmt.Errorf("scan gateway activity: %w", err)
		}
		if bucket < 0 || bucket >= len(result.Traffic) {
			continue
		}
		result.Traffic[bucket].Requests = requests
		hasTraffic = hasTraffic || requests > 0
		result.TodayTokens += tokens
	}
	if err := rows.Err(); err != nil {
		return GatewayActivity{}, fmt.Errorf("read gateway activity: %w", err)
	}
	// Close before the second query: installations may use one read connection.
	if err := rows.Close(); err != nil {
		return GatewayActivity{}, fmt.Errorf("close gateway activity: %w", err)
	}
	result.TodayRequests, result.TodayFailedRequests, err = r.gatewayTodayCounts(ctx, now.Format("2006-01-02"), hasTraffic)
	if err != nil {
		return GatewayActivity{}, err
	}
	errorFloor := now.Add(-errorWindow).Format(gatewayTimestampLayout)
	errors, err := r.db.QueryContext(ctx, recentErrorQuery, errorFloor, end)
	if err != nil {
		return GatewayActivity{}, fmt.Errorf("query gateway recent errors: %w", err)
	}
	defer errors.Close()
	for errors.Next() {
		var row GatewayRecentError
		if err := errors.Scan(&row.ID, &row.Timestamp, &row.Provider, &row.Model, &row.ProviderID,
			&row.ProviderName, &row.ConnectionName, &row.StatusCode, &row.Count,
			&row.TestConnectionID, &row.RecoveryKnown, &row.RecoveredAt); err != nil {
			return GatewayActivity{}, fmt.Errorf("scan gateway recent error: %w", err)
		}
		result.RecentErrors = append(result.RecentErrors, row)
	}
	if err := errors.Err(); err != nil {
		return GatewayActivity{}, fmt.Errorf("read gateway recent errors: %w", err)
	}
	return result, nil
}

// A missing rollup alongside recorded traffic is unknown, not zero. On an
// empty gateway both sources are empty, so zero is a genuine recorded count.
func (r *Repo) gatewayTodayCounts(ctx context.Context, dateKey string, hasTraffic bool) (*int64, *int64, error) {
	var requests, failures sql.NullInt64
	err := r.db.QueryRowContext(ctx, `SELECT
		CASE WHEN json_valid(data) THEN COALESCE(json_extract(data, '$.totalRequests'), json_extract(data, '$.requests')) END,
		CASE WHEN json_valid(data) THEN COALESCE(json_extract(data, '$.errors'), 0) END
		FROM usageDaily WHERE dateKey = ?`, dateKey).Scan(&requests, &failures)
	if errors.Is(err, sql.ErrNoRows) {
		if hasTraffic {
			return nil, nil, nil
		}
		zero := int64(0)
		return &zero, &zero, nil
	}
	if err != nil {
		return nil, nil, fmt.Errorf("read gateway daily counts: %w", err)
	}
	if !requests.Valid || !failures.Valid {
		return nil, nil, nil
	}
	return &requests.Int64, &failures.Int64, nil
}
