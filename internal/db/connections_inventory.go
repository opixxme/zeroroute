package db

import (
	"context"
	"fmt"
	"strings"

	"zrouterx/proxy/internal/models"
)

// ConnectionPagination is shared by the inventory and usage list endpoints.
type ConnectionPagination struct {
	Page       int `json:"page"`
	PageSize   int `json:"pageSize"`
	Total      int `json:"total"`
	TotalPages int `json:"totalPages"`
}

func connectionPagination(page, size, total int) ConnectionPagination {
	if size < 1 {
		size = 50
	}
	if size > 500 {
		size = 500
	}
	pages := 1
	if total > 0 {
		pages = 1 + (total-1)/size
	}
	if page < 1 {
		page = 1
	}
	if page > pages {
		page = pages
	}
	return ConnectionPagination{page, size, total, pages}
}

// readConnectionRows drains before decrypting, never checking out a nested
// database connection. Sealed pairs travel with the bounded result itself.
func (r *Repo) readConnectionRows(ctx context.Context, query string, args ...any) ([]*models.ProviderConnection, error) {
	rows, err := r.db.QueryContext(ctx, query, args...)
	if err != nil {
		return nil, err
	}
	defer func() { _ = rows.Close() }()
	connections := make([]*models.ProviderConnection, 0)
	for rows.Next() {
		if err := ctx.Err(); err != nil {
			return nil, err
		}
		var conn models.ProviderConnection
		var sealed [6]string
		if err := scanConnection(func(dest ...any) error {
			return rows.Scan(append(dest, &sealed[0], &sealed[1], &sealed[2], &sealed[3], &sealed[4], &sealed[5])...)
		}, &conn); err != nil {
			return nil, err
		}
		if r.sealingEnabled() {
			conn.Data = r.openConnectionData(conn.ID, conn.Data, sealed)
		}
		connections = append(connections, &conn)
	}
	return connections, rows.Err()
}

// GetProviderConnectionsContext preserves the legacy inventory shape while
// filtering in SQLite and propagating request cancellation, including unsealing.
func (r *Repo) GetProviderConnectionsContext(ctx context.Context, provider string) ([]*models.ProviderConnection, error) {
	query := "SELECT " + providerConnectionColumns + ", " + sealedColumns + " FROM providerConnections"
	var args []any
	if provider != "" {
		query += " WHERE provider = ?"
		args = append(args, provider)
	}
	return r.readConnectionRows(ctx, query+" "+connectionSortOrder+", id ASC", args...)
}

// JSON scalars are normalized the same way the list sanitizer normalizes
// lastError. In particular an object without a message remains a nonempty JSON
// string, and false/0 become the nonempty strings "false"/"0".
const connectionJSON = `CASE WHEN json_valid(data) THEN data ELSE '{}' END`
const connectionErrorSQL = `CASE json_type(j, '$.lastError')
 WHEN 'null' THEN '' WHEN 'text' THEN json_extract(j, '$.lastError')
 WHEN 'object' THEN CASE
  WHEN json_type(j, '$.lastError.message') = 'text' AND json_extract(j, '$.lastError.message') != '' THEN json_extract(j, '$.lastError.message')
  WHEN json_type(j, '$.lastError.error') = 'text' AND json_extract(j, '$.lastError.error') != '' THEN json_extract(j, '$.lastError.error')
  ELSE json_extract(j, '$.lastError') END
 WHEN 'false' THEN 'false' WHEN 'true' THEN 'true'
 ELSE CAST(COALESCE(json_extract(j, '$.lastError'), '') AS TEXT) END`
const connectionSignalsCTE = `WITH raw AS (
 SELECT id, provider, authType, priority, updatedAt, isActive, (COALESCE(secretCiphertext,'') != '') AS sealedSecret, (COALESCE(tokenCiphertext,'') != '') AS sealedToken, ` + connectionJSON + ` AS j FROM providerConnections
), signals AS (
 SELECT *, COALESCE(json_extract(j, '$.testStatus'), '') AS testStatus, ` + connectionErrorSQL + ` AS lastError FROM raw
), health AS (
 SELECT *, (isActive = 1 AND (testStatus IN ('active','passed') OR (testStatus NOT IN ('error','failed') AND lastError = ''))) AS alive,
 (testStatus IN ('error','failed') OR (testStatus NOT IN ('active','passed') AND lastError != '')) AS dead,
 (authType IN ('apikey','api_key') AND COALESCE(CASE WHEN json_type(j, '$.apiKey') = 'text' THEN json_extract(j, '$.apiKey') END, '') = '' AND COALESCE(CASE WHEN json_type(j, '$.accessToken') = 'text' THEN json_extract(j, '$.accessToken') END, '') = '' AND NOT sealedSecret AND NOT sealedToken) AS noKey
 FROM signals
)`

type ConnectionSummaryGroup struct {
	Provider    string  `json:"provider"`
	AuthType    string  `json:"authType"`
	Total       int     `json:"total"`
	Connected   int     `json:"connected"`
	ErrorCount  int     `json:"errorCount"`
	NoKeyCount  int     `json:"noKeyCount"`
	ActiveCount int     `json:"activeCount"`
	AllDisabled bool    `json:"allDisabled"`
	LatestError *string `json:"latestError,omitempty"`
	ErrorOrder  *int    `json:"errorOrder,omitempty"`
}

type ConnectionHealth struct {
	Total int `json:"total"`
	Alive int `json:"alive"`
	Dead  int `json:"dead"`
	NoKey int `json:"noKey"`
}

type ConnectionSummary struct {
	Groups []ConnectionSummaryGroup `json:"groups"`
	Health ConnectionHealth         `json:"health"`
}

// GetConnectionSummary only aggregates plaintext operational metadata. It never
// reads or decrypts a credential, nor materializes account inventories in Go.
func (r *Repo) GetConnectionSummary(ctx context.Context) (ConnectionSummary, error) {
	out := ConnectionSummary{Groups: make([]ConnectionSummaryGroup, 0)}
	query := connectionSignalsCTE + `, numbered AS (
 SELECT *, row_number() OVER (ORDER BY COALESCE(priority,999999), updatedAt DESC, id) AS position FROM health
), grouped AS (
 SELECT provider, authType, count(*) AS total, SUM(COALESCE(alive,0)) AS connected, SUM(dead) AS errors, SUM(noKey) AS noKeys,
 SUM(isActive != 0) AS activeCount, MIN(isActive = 0) AS allDisabled, MIN(CASE WHEN dead THEN position END) AS errorOrder
 FROM numbered GROUP BY provider, authType
)
 SELECT g.provider, g.authType, g.total, g.connected, g.errors, g.noKeys, g.activeCount, g.allDisabled,
 NULLIF(n.lastError,''), g.errorOrder FROM grouped g LEFT JOIN numbered n ON n.position = g.errorOrder
 ORDER BY g.provider, g.authType`
	rows, err := r.db.QueryContext(ctx, query)
	if err != nil {
		return out, fmt.Errorf("connection summary: %w", err)
	}
	defer func() { _ = rows.Close() }()
	for rows.Next() {
		var g ConnectionSummaryGroup
		if err := rows.Scan(&g.Provider, &g.AuthType, &g.Total, &g.Connected, &g.ErrorCount, &g.NoKeyCount, &g.ActiveCount, &g.AllDisabled, &g.LatestError, &g.ErrorOrder); err != nil {
			return out, err
		}
		out.Groups = append(out.Groups, g)
		out.Health.Total += g.Total
		out.Health.Alive += g.Connected
		out.Health.Dead += g.ErrorCount
		out.Health.NoKey += g.NoKeyCount
	}
	return out, rows.Err()
}

type ConnectionPageOptions struct {
	Provider string
	Search   string
	Sort     string
	Page     int
	PageSize int
}

type ConnectionPage struct {
	Connections       []*models.ProviderConnection
	Pagination        ConnectionPagination
	PriorityPositions map[string]int
}

func connectionPageFilter(opts ConnectionPageOptions) (string, []any) {
	where := " WHERE 1=1"
	var args []any
	if opts.Provider != "" {
		where += " AND provider = ?"
		args = append(args, opts.Provider)
	}
	if search := strings.ToLower(strings.TrimSpace(opts.Search)); search != "" {
		where += ` AND (instr(lower(COALESCE(name,'')), ?) > 0 OR instr(lower(COALESCE(email,'')), ?) > 0 OR instr(lower(id), ?) > 0 OR instr(lower(provider), ?) > 0 OR instr(lower(COALESCE(json_extract(` + connectionJSON + `, '$.displayName'),'')), ?) > 0)`
		for range 5 {
			args = append(args, search)
		}
	}
	return where, args
}

// Stored cooldowns override health, exactly as connectionSort.ts does. A stale
// quota/429 error is quota-gated even after its lock expired. Live provider
// readings are deliberately not fetched by a list request.
const connectionQuotaSQL = `EXISTS (SELECT 1 FROM json_each(json_patch(CASE WHEN json_type(j, '$.providerSpecificData') = 'object' THEN json_extract(j, '$.providerSpecificData') ELSE '{}' END, j)) lock
 WHERE (substr(lock.key,1,10) = 'modelLock_' OR lock.key = 'rateLimitedUntil') AND (CASE WHEN lock.type IN ('integer','real') THEN lock.value/86400000.0 + 2440587.5 ELSE julianday(lock.value) END) > julianday(?))
 OR json_extract(j, '$.errorCode') = 429 OR instr(lastError,'429') > 0 OR instr(lower(lastError),'quota') > 0 OR instr(lower(lastError),'exhausted') > 0`

func (r *Repo) GetConnectionPage(ctx context.Context, opts ConnectionPageOptions) (ConnectionPage, error) {
	out := ConnectionPage{PriorityPositions: make(map[string]int)}
	where, args := connectionPageFilter(opts)
	var total int
	if err := r.db.QueryRowContext(ctx, "SELECT count(*) FROM providerConnections"+where, args...).Scan(&total); err != nil {
		return out, err
	}
	out.Pagination = connectionPagination(opts.Page, opts.PageSize, total)
	order := "COALESCE(priority,999999), updatedAt DESC, id"
	prefix := ""
	join := ""
	if opts.Sort == "active-first" || opts.Sort == "inactive-first" {
		prefix = connectionSignalsCTE
		prefixArgs := []any{}
		if opts.Provider != "" {
			prefix = strings.Replace(prefix, "FROM providerConnections\n)", "FROM providerConnections WHERE provider = ?\n)", 1)
			prefixArgs = append(prefixArgs, opts.Provider)
		}
		prefix += `, ranked AS (SELECT id AS rankedID, CASE WHEN ` + connectionQuotaSQL + ` THEN 3 WHEN alive THEN 0 WHEN dead THEN 2 ELSE 1 END AS statusRank FROM health) `
		prefixArgs = append(prefixArgs, nowUTC())
		args = append(prefixArgs, args...)
		join = " JOIN ranked ON rankedID = providerConnections.id"
		order = "statusRank"
		if opts.Sort == "inactive-first" {
			order += " DESC"
		}
		order += ", COALESCE(priority,999999), updatedAt DESC, id"
	}
	query := prefix + "SELECT " + providerConnectionColumns + ", " + sealedColumns + " FROM providerConnections" + join + where + " ORDER BY " + order + " LIMIT ? OFFSET ?"
	args = append(args, out.Pagination.PageSize, (out.Pagination.Page-1)*out.Pagination.PageSize)
	var err error
	out.Connections, err = r.readConnectionRows(ctx, query, args...)
	if err != nil {
		return out, fmt.Errorf("connection page: %w", err)
	}
	// One indexed batch computes global priority positions only for page IDs.
	// Unlike a window over full payloads this never retains the inventory.
	if len(out.Connections) == 0 {
		return out, nil
	}
	ids := make([]any, 0, len(out.Connections)+1)
	marks := make([]string, 0, len(out.Connections))
	for _, c := range out.Connections {
		ids = append(ids, c.ID)
		marks = append(marks, "?")
	}
	positionQuery := `WITH positions AS (SELECT id, row_number() OVER (PARTITION BY provider ORDER BY COALESCE(priority,999999), updatedAt DESC, id)-1 AS position FROM providerConnections`
	if opts.Provider != "" {
		positionQuery += " WHERE provider = ?"
		ids = append([]any{opts.Provider}, ids...)
	}
	positionQuery += ") SELECT id, position FROM positions WHERE id IN (" + strings.Join(marks, ",") + ")"
	rows, err := r.db.QueryContext(ctx, positionQuery, ids...)
	if err != nil {
		return out, err
	}
	defer func() { _ = rows.Close() }()
	for rows.Next() {
		var id string
		var position int
		if err := rows.Scan(&id, &position); err != nil {
			return out, err
		}
		out.PriorityPositions[id] = position
	}
	return out, rows.Err()
}
