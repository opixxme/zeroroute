// 9RouterX — this file is part of a port maintained by https://github.com/yanstd888/ — https://t.me/aiclub_id
package chat

import (
	"context"
	"encoding/json"
	"net/http"
	"testing"

	"9routerx/proxy/internal/db"
)

// comboLockSeedConnection inserts one connection for comboLockRetryable
// assertions and returns the repo, the raw-data reader and a close func.
func comboLockSeedConnection(t *testing.T, connID, provider string) (*db.Repo, func() string, func()) {
	t.Helper()
	database, cleanup := setupChatTestDB(t)
	// setupChatTestDB seeds a conn-1 row; drop it so the row this test inserts
	// is the only one the selector can reach.
	dropSeededConn(t, database)
	connData, _ := json.Marshal(map[string]any{"apiKey": "sk-x", "baseUrl": "http://127.0.0.1:1"})
	if _, err := database.Exec(`INSERT INTO providerConnections (id, provider, authType, name, priority, isActive, data, createdAt, updatedAt) VALUES (?, ?, 'apikey', 'combo', 1, 1, ?, '2026-07-18T00:00:00Z', '2026-07-18T00:00:00Z')`, connID, provider, string(connData)); err != nil {
		t.Fatalf("seed connection: %v", err)
	}
	repo := db.NewRepo(database)
	read := func() string {
		var raw string
		q := "SELECT data FROM providerConnections WHERE id = '" + connID + "'"
		if err := database.QueryRow(q).Scan(&raw); err != nil {
			t.Errorf("read connection data: %v", err)
		}
		return raw
	}
	return repo, read, cleanup
}

// TestComboLockRetryable_NoAccountWideLock pins R-2: a combo member that
// returns a non-model-scoped 429 used to write an ACCOUNT-wide rate-limit
// cooldown via LockConnectionRateLimit. With several combo members sharing one
// provider, that parked the connection across subsequent requests —
// IsProviderAvailable then reported it unhealthy and the combo skipped it until
// the TTL expired, so a recovered account stayed dead (the reported "combo
// mati"). Upstream's combo loop writes NO locks at all. The combo now records
// pass-scoped exclusion only; the per-model lock stays (an owner-approved
// middle ground that is less harmful than account-wide) but no rateLimitedUntil.
func TestComboLockRetryable_NoAccountWideLock(t *testing.T) {
	repo, read, cleanup := comboLockSeedConnection(t, "conn-rr", "openai")
	t.Cleanup(cleanup)
	h := NewChatHandler(repo)
	ue := &upstreamError{
		StatusCode: http.StatusTooManyRequests,
		Body:       []byte(`{"error":{"message":"Rate limit exceeded"}}`),
	}
	var excludeIDs []string
	h.comboLockRetryable(context.Background(), &excludeIDs, "conn-rr", "openai", "gpt-5", ue)
	// Pass-scoped exclusion still happens so the rest of this request moves on.
	if len(excludeIDs) != 1 || excludeIDs[0] != "conn-rr" {
		t.Fatalf("excludeIDs = %v, want the connection excluded for this pass", excludeIDs)
	}
	// The account-wide cooldown must NOT be written: that is what parked the
	// recovered account.
	if _, ok := db.ConnectionCooldownUntil(read()); ok {
		t.Error("combo wrote an account-wide rateLimitedUntil; a recovered account stays parked until TTL")
	}
}

// TestComboLockRetryable_KeepsPerModelLock pins that the owner-approved middle
// ground survives the R-2 change: a 429 still records the per-model lock so the
// exponential backoff persists for that model, without parking the account.
func TestComboLockRetryable_KeepsPerModelLock(t *testing.T) {
	repo, read, cleanup := comboLockSeedConnection(t, "conn-rr2", "openai")
	t.Cleanup(cleanup)
	h := NewChatHandler(repo)
	ue := &upstreamError{
		StatusCode: http.StatusTooManyRequests,
		Body:       []byte(`{"error":{"message":"Rate limit exceeded"}}`),
	}
	var excludeIDs []string
	h.comboLockRetryable(context.Background(), &excludeIDs, "conn-rr2", "openai", "gpt-5", ue)
	locked, err := repo.IsConnectionModelLocked("conn-rr2", "gpt-5")
	if err != nil || !locked {
		t.Errorf("per-model lock for gpt-5 missing (err=%v, locked=%v); combo loses its backoff", err, locked)
	}
	if _, ok := db.ConnectionCooldownUntil(read()); ok {
		t.Error("account-wide cooldown written alongside the per-model lock")
	}
}

// TestComboLockRetryable_ModelScopedStillRecords pins that a model-scoped 429
// (quota tied to one model) records a connection-scoped error and never an
// account-wide cooldown — the existing behaviour, kept so the R-2 change does
// not regress it.
func TestComboLockRetryable_ModelScopedStillRecords(t *testing.T) {
	repo, read, cleanup := comboLockSeedConnection(t, "conn-rr3", "antigravity")
	t.Cleanup(cleanup)
	h := NewChatHandler(repo)
	ue := &upstreamError{
		StatusCode: http.StatusTooManyRequests,
		Body:       []byte(`{"error":{"message":"Resource exhausted","details":[{"reason":"QUOTA_EXHAUSTED"}]}}`),
	}
	var excludeIDs []string
	h.comboLockRetryable(context.Background(), &excludeIDs, "conn-rr3", "antigravity", "claude-sonnet-4-6", ue)
	if _, ok := db.ConnectionCooldownUntil(read()); ok {
		t.Error("model-scoped 429 wrote an account-wide cooldown")
	}
	locked, _ := repo.IsConnectionModelLocked("conn-rr3", "claude-sonnet-4-6")
	if !locked {
		t.Error("model-scoped 429 did not lock the model")
	}
}
