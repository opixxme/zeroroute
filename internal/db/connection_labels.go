package db

import (
	"context"
	"fmt"
	"strings"
)

// ConnectionLabel contains display identity only, never connection credentials.
type ConnectionLabel struct {
	Name  string
	Email string
}

// GetConnectionLabels resolves only the request page's account IDs in one
// primary-key lookup. Deleted accounts are absent; callers retain recorded labels.
func (r *Repo) GetConnectionLabels(ctx context.Context, ids []string) (map[string]ConnectionLabel, error) {
	labels := make(map[string]ConnectionLabel, len(ids))
	if len(ids) == 0 {
		return labels, nil
	}
	args := make([]any, len(ids))
	for i, id := range ids {
		args[i] = id
	}
	query := `SELECT id, COALESCE(name, ''), COALESCE(email, '') FROM providerConnections WHERE id IN (` + strings.TrimSuffix(strings.Repeat("?,", len(ids)), ",") + `)`
	rows, err := r.db.QueryContext(ctx, query, args...)
	if err != nil {
		return nil, fmt.Errorf("read connection labels: %w", err)
	}
	defer rows.Close()
	for rows.Next() {
		var id string
		var label ConnectionLabel
		if err := rows.Scan(&id, &label.Name, &label.Email); err != nil {
			return nil, fmt.Errorf("scan connection label: %w", err)
		}
		labels[id] = label
	}
	if err := rows.Err(); err != nil {
		return nil, fmt.Errorf("iterate connection labels: %w", err)
	}
	return labels, nil
}
