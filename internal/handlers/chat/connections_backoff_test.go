// 9RouterX — this file is part of a port maintained by https://github.com/yanstd888/ — https://t.me/aiclub_id
// ZRouterX — fork of 9RouterX by yanstd888 (https://github.com/yanstd888/9routerx), maintained by zaiyin (https://github.com/zaiyin/zrouterx)
package chat

import (
	"context"
	"strings"
	"testing"

	"zrouterx/proxy/internal/db"
	"zrouterx/proxy/internal/handlerutil"
)

// backoffTestSetup seeds one provider with two active accounts: a maxed-out
// one (backoffLevel 15, the ceiling) inserted FIRST so plain insertion order
// would serve it, and a healthy one. It returns the handler over that repo.
func backoffTestSetup(t *testing.T) *ChatHandler {
	t.Helper()
	sqlDB, cleanup := setupChatTestDB(t)
	repo := db.NewRepo(sqlDB)
	t.Cleanup(cleanup)
	if err := repo.CreateProviderConnectionFull("conn-maxed", "openai", "apiKey", "Maxed", nil, `{"apiKey":"sk-maxed","backoffLevel":15}`); err != nil {
		t.Fatalf("create maxed connection: %v", err)
	}
	if err := repo.CreateProviderConnectionFull("conn-healthy", "openai", "apiKey", "Healthy", nil, `{"apiKey":"sk-healthy","backoffLevel":0}`); err != nil {
		t.Fatalf("create healthy connection: %v", err)
	}
	return &ChatHandler{Repo: repo}
}

// TestGetBestConnectionSkipsBackoffCeiling pins the 9capn rule: an account at
// the backoff ceiling is out of rotation entirely — the healthy account wins
// even though the maxed one was inserted first and would otherwise be
// served first.
func TestGetBestConnectionSkipsBackoffCeiling(t *testing.T) {
	h := backoffTestSetup(t)
	conn, _, err := h.GetBestConnection("openai", "", nil, "gpt-4o")
	if err != nil {
		t.Fatalf("GetBestConnection: %v", err)
	}
	if conn.ID != "conn-healthy" {
		t.Errorf("GetBestConnection = %s, want conn-healthy (maxed account must be skipped)", conn.ID)
	}
}

// TestGetBestConnectionAllMaxedReportsExcluded: when every account is at the
// ceiling there is nothing to serve and nothing in cooldown, so the error is
// the plain "all excluded" — and the maxed accounts must NOT be rescued by
// the force-fallback pool, which is built from the cooldown list only.
func TestGetBestConnectionAllMaxedReportsExcluded(t *testing.T) {
	sqlDB, cleanup := setupChatTestDB(t)
	repo := db.NewRepo(sqlDB)
	t.Cleanup(cleanup)
	if err := repo.CreateProviderConnectionFull("conn-maxed-1", "openai", "apiKey", "Maxed 1", nil, `{"apiKey":"sk-1","backoffLevel":15}`); err != nil {
		t.Fatalf("create maxed connection: %v", err)
	}
	if err := repo.CreateProviderConnectionFull("conn-maxed-2", "openai", "apiKey", "Maxed 2", nil, `{"apiKey":"sk-2","backoffLevel":15}`); err != nil {
		t.Fatalf("create maxed connection: %v", err)
	}
	h := &ChatHandler{Repo: repo}
	_, _, err := h.GetBestConnection("openai", "", nil, "gpt-4o")
	if err == nil {
		t.Fatal("GetBestConnection(all maxed) succeeded, want an error")
	}
	if !strings.Contains(err.Error(), "all excluded") {
		t.Errorf("GetBestConnection(all maxed) error = %v, want it to say all excluded", err)
	}
}

// TestGetBestConnectionProbeExemptsBackoffCeiling: a deliberate operator
// probe is how a maxed account proves itself alive again (a success resets
// the level to 0), so probes still reach it.
func TestGetBestConnectionProbeExemptsBackoffCeiling(t *testing.T) {
	h := backoffTestSetup(t)
	ctx := handlerutil.WithProbeContext(context.Background())
	conn, _, err := h.GetBestConnectionWithContext(ctx, "openai", "", nil, "gpt-4o")
	if err != nil {
		t.Fatalf("GetBestConnectionWithContext(probe): %v", err)
	}
	if conn.ID != "conn-maxed" {
		t.Errorf("probe GetBestConnection = %s, want conn-maxed (probes are exempt from the ceiling skip)", conn.ID)
	}
}
