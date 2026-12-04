// 9RouterX — this file is part of a port maintained by https://github.com/yanstd888/ — https://t.me/aiclub_id
package chat

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"testing"
	"time"

	"zrouterx/proxy/internal/db"
	"zrouterx/proxy/internal/handlerutil"
)

// lockSeedHandler seeds a locked deepseek connection pointing at an upstream
// that answers 200, and returns the handler plus a raw-data reader.
func lockSeedHandler(t *testing.T, connID, model string, until time.Time) (*ChatHandler, *db.Repo, func() string) {
	t.Helper()
	upstream := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		_, _ = w.Write([]byte(`{"id":"resp-1","choices":[{"message":{"content":"ok"}}],"usage":{"prompt_tokens":1,"completion_tokens":1}}`))
	}))
	t.Cleanup(upstream.Close)
	database, cleanup := setupChatTestDB(t)
	t.Cleanup(cleanup)
	_, _ = database.Exec(`DELETE FROM providerConnections`)
	data, _ := json.Marshal(map[string]any{"apiKey": "sk-x", "baseUrl": upstream.URL})
	if _, err := database.Exec(`INSERT INTO providerConnections (id, provider, authType, name, priority, isActive, data, createdAt, updatedAt) VALUES (?, 'deepseek', 'apikey', 'locked', 1, 1, ?, '2026-07-18T00:00:00Z', '2026-07-18T00:00:00Z')`, connID, string(data)); err != nil {
		t.Fatalf("seed connection: %v", err)
	}
	repo := db.NewRepo(database)
	// Park the account and lock the model — the state a real 429 leaves behind.
	if err := repo.LockConnectionRateLimit(connID, until, 3, http.StatusTooManyRequests, "rate limited"); err != nil {
		t.Fatalf("seed rate-limit lock: %v", err)
	}
	lockKey := canonicalLockModel("deepseek", model)
	if err := repo.LockConnectionModel(connID, lockKey, 3600, 3); err != nil {
		t.Fatalf("seed model lock: %v", err)
	}
	read := func() string {
		var raw string
		q := "SELECT data FROM providerConnections WHERE id = '" + connID + "'"
		if err := database.QueryRow(q).Scan(&raw); err != nil {
			t.Errorf("read connection data: %v", err)
		}
		return raw
	}
	return NewChatHandler(repo), repo, read
}

// TestPingConnection_ClearsLocksOnSuccess pins L-1a: a passing probe reaches
// the provider for real, so it must clear the model lock and the account
// cooldown it just proved stale. The probe's success path used to return early
// for probes BEFORE the unlock block, so a green "Test model" badge cleared
// nothing and user traffic stayed parked — the dashboard showed a healthy
// model that every real request was still rejected on.
//
// Probe writes stay gated: no usage row is recorded for a probe.
func TestPingConnection_ClearsLocksOnSuccess(t *testing.T) {
	model := "deepseek-chat"
	h, repo, read := lockSeedHandler(t, "conn-locked", model, time.Now().Add(time.Hour))
	// Confirm the seeded state is what the bug describes.
	if locked, _ := repo.IsConnectionModelLocked("conn-locked", model); !locked {
		t.Fatal("seed: model was not locked, test would not exercise the fix")
	}
	if _, cooling := db.ConnectionCooldownUntil(read()); !cooling {
		t.Fatal("seed: account was not cooling, test would not exercise the fix")
	}
	body := []byte(`{"model":"` + model + `","messages":[{"role":"user","content":"hi"}]}`)
	if err := h.PingConnection(handlerutil.WithProbeContext(context.Background()), "deepseek", model, "conn-locked", body); err != nil {
		t.Fatalf("PingConnection: %v", err)
	}
	if locked, _ := repo.IsConnectionModelLocked("conn-locked", model); locked {
		t.Error("a passing probe left the model locked; the dashboard badge is green while user traffic stays parked")
	}
	if _, cooling := db.ConnectionCooldownUntil(read()); cooling {
		t.Error("a passing probe left the account cooling; the model the probe proved alive stays unreachable")
	}
}

// TestPingConnection_NoUsageRow pins that the probe fix does not regress #280:
// the probe still records no usage. The unlock now runs for probes, the usage
// recording must stay gated on the context. The usage write is keyed on the
// daily rollup, so its fingerprint is the cheap signal that nothing was
// recorded.
func TestPingConnection_NoUsageRow(t *testing.T) {
	model := "deepseek-chat"
	h, repo, _ := lockSeedHandler(t, "conn-locked2", model, time.Now().Add(time.Hour))
	sigBefore, _, err := repo.GetUsageDailySignature()
	if err != nil {
		t.Fatalf("usage signature before: %v", err)
	}
	body := []byte(`{"model":"` + model + `","messages":[{"role":"user","content":"hi"}]}`)
	if err := h.PingConnection(handlerutil.WithProbeContext(context.Background()), "deepseek", model, "conn-locked2", body); err != nil {
		t.Fatalf("PingConnection: %v", err)
	}
	sigAfter, _, err := repo.GetUsageDailySignature()
	if err != nil {
		t.Fatalf("usage signature after: %v", err)
	}
	if sigAfter != sigBefore {
		t.Errorf("a probe changed the usage rollup (%d -> %d); probe writes must stay gated (#280)", sigBefore, sigAfter)
	}
}
