package db

import (
	"context"
	"sort"
	"strings"

	"zrouterx/proxy/internal/models"
)

type UsageConnectionPageOptions struct {
	Provider           string
	AccountStatus      string
	Page               int
	PageSize           int
	SupportedProviders []string
	APIKeyProviders    []string
}

type UsageConnectionPage struct {
	Connections                 []*models.ProviderConnection
	ProviderOptions             []string
	Pagination                  ConnectionPagination
	EligibleConnections         int
	ProviderFilteredConnections int
}

func sqlStringList(values []string) (string, []any) {
	marks := make([]string, len(values))
	args := make([]any, len(values))
	for i, value := range values {
		marks[i] = "?"
		args[i] = value
	}
	return strings.Join(marks, ","), args
}

// GetUsageConnectionPage keeps the usage endpoint's deliberately distinct
// eligibility, provider grouping, null-priority-as-zero, name tie ordering,
// and raw modelLock_ presence cooldown semantics. Only page rows are decrypted.
func (r *Repo) GetUsageConnectionPage(ctx context.Context, opts UsageConnectionPageOptions) (UsageConnectionPage, error) {
	out := UsageConnectionPage{ProviderOptions: make([]string, 0)}
	supported, args := sqlStringList(opts.SupportedProviders)
	apikey, keyArgs := sqlStringList(opts.APIKeyProviders)
	args = append(args, keyArgs...)
	eligible := "provider IN (" + supported + ") AND (authType = 'oauth' OR provider IN (" + apikey + "))"
	rows, err := r.db.QueryContext(ctx, "SELECT provider, count(*) FROM providerConnections WHERE "+eligible+" GROUP BY provider", args...)
	if err != nil {
		return out, err
	}
	for rows.Next() {
		var provider string
		var count int
		if err := rows.Scan(&provider, &count); err != nil {
			_ = rows.Close()
			return out, err
		}
		out.ProviderOptions = append(out.ProviderOptions, provider)
		out.EligibleConnections += count
		if opts.Provider == "" || opts.Provider == "all" || opts.Provider == provider {
			out.ProviderFilteredConnections += count
		}
	}
	err = rows.Err()
	_ = rows.Close()
	if err != nil {
		return out, err
	}
	sort.Strings(out.ProviderOptions)
	where := " WHERE " + eligible
	if opts.Provider != "" && opts.Provider != "all" {
		where += " AND provider = ?"
		args = append(args, opts.Provider)
	}
	active := `(isActive = 1 AND instr(data, '"modelLock_') = 0)`
	if opts.AccountStatus == "active" {
		where += " AND " + active
	}
	if opts.AccountStatus == "inactive" {
		where += " AND NOT " + active
	}
	var total int
	if err := r.db.QueryRowContext(ctx, "SELECT count(*) FROM providerConnections"+where, args...).Scan(&total); err != nil {
		return out, err
	}
	out.Pagination = connectionPagination(opts.Page, opts.PageSize, total)
	// CASE's values are bound parameters, not provider input interpolated in SQL.
	order := "CASE provider"
	for i, provider := range opts.SupportedProviders {
		order += " WHEN ? THEN ?"
		args = append(args, provider, i)
	}
	order += " ELSE " + "999999 END, provider, COALESCE(priority,0), COALESCE(name,''), COALESCE(priority,999999), updatedAt DESC, id"
	args = append(args, out.Pagination.PageSize, (out.Pagination.Page-1)*out.Pagination.PageSize)
	out.Connections, err = r.readConnectionRows(ctx, "SELECT "+providerConnectionColumns+", "+sealedColumns+" FROM providerConnections"+where+" ORDER BY "+order+" LIMIT ? OFFSET ?", args...)
	return out, err
}
