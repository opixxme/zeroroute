// 9RouterX — source port and modifications by https://github.com/yanstd888/ — https://t.me/aiclub_id
// ZRouterX — fork of 9RouterX by yanstd888 (https://github.com/yanstd888/9routerx), maintained by zaiyin (https://github.com/zaiyin/zrouterx)
package chat

import (
	"testing"

	"zrouterx/proxy/internal/db"
)

// seedAPIKeyRow inserts the apiKeys row the joined plan read needs: that
// query joins apiKeys to plans, so a key that only exists in the model-access
// table is invisible to it.
func seedAPIKeyRow(t testing.TB, repo *db.Repo, id string) {
	t.Helper()
	if _, err := repo.RawDB().Exec(
		`INSERT INTO apiKeys (id, key, name, isActive, createdAt) VALUES (?, ?, ?, 1, ?)`,
		id, "sk-"+id, id, "2026-01-01T00:00:00Z",
	); err != nil {
		t.Fatalf("seed api key %s: %v", id, err)
	}
}
