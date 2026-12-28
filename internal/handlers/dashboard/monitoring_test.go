// 9RouterX — source port and modifications by https://github.com/yanstd888/ — https://t.me/aiclub_id
// ZRouterX — fork of 9RouterX by yanstd888 (https://github.com/yanstd888/9routerx), maintained by zaiyin (https://github.com/zaiyin/zrouterx)
package dashboard

import (
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"testing"
	"time"

	"zrouterx/proxy/internal/db"
	"zrouterx/proxy/internal/handlerutil"
)

func seedMonitoringDB(t *testing.T, repo *db.Repo) {
	t.Helper()
	now := time.Now().UTC()
	recent := now.Add(-2 * time.Hour).Format(time.RFC3339)
	old := now.AddDate(0, 0, -40).Format(time.RFC3339)

	raw := repo.RawDB()
	exec := func(q string, args ...any) {
		t.Helper()
		if _, err := raw.Exec(q, args...); err != nil {
			t.Fatalf("seed exec %q: %v", q, err)
		}
	}
	// proxyPools is not part of setupTestDB's manual schema; the counts read
	// needs it to exist.
	exec(`CREATE TABLE IF NOT EXISTS proxyPools (
		id TEXT PRIMARY KEY, isActive INTEGER DEFAULT 1, testStatus TEXT,
		data TEXT NOT NULL, createdAt TEXT NOT NULL, updatedAt TEXT NOT NULL
	)`)
	exec(`INSERT INTO proxyPools (id, data, createdAt, updatedAt) VALUES (?, ?, ?, ?)`,
		"pool-1", `{"name":"relay-1"}`, recent, recent)
	exec(`INSERT INTO apiKeys (id, key, name, createdAt) VALUES (?, ?, ?, ?)`,
		"k1", "sk-testkey11111111", "Key Satu", recent)
	exec(`INSERT INTO apiKeys (id, key, name, createdAt) VALUES (?, ?, ?, ?)`,
		"k2", "sk-testkey22222222", "Key Dua", recent)
	for _, c := range []struct{ id, provider, name string }{
		{"c1", "gonka", "Gonka 1"},
		{"c2", "openai", "OpenAI 1"},
		{"c3", "deepseek", "DeepSeek 1"},
	} {
		exec(`INSERT INTO providerConnections (id, provider, authType, name, data, createdAt, updatedAt)
			VALUES (?, ?, 'apikey', ?, '{}', ?, ?)`, c.id, c.provider, c.name, recent, recent)
	}
	exec(`INSERT INTO combos (id, name, models, createdAt, updatedAt) VALUES (?, ?, ?, ?, ?)`,
		"combo-1", "Gretonger", `["gonka/gpt-4"]`, recent, recent)

	key1 := handlerutil.MaskAPIKey("sk-testkey11111111")
	key2 := handlerutil.MaskAPIKey("sk-testkey22222222")
	usage := func(ts, provider, model, clientKey string, prompt, completion int, cost float64) {
		exec(`INSERT INTO usageHistory (timestamp, provider, model, clientKey, promptTokens, completionTokens, cost, status)
			VALUES (?, ?, ?, ?, ?, ?, ?, 'success')`, ts, provider, model, clientKey, prompt, completion, cost)
	}
	usage(recent, "gonka", "gpt-4", key1, 100, 50, 0.01)
	usage(recent, "gonka", "gpt-4", key1, 200, 100, 0.02)
	usage(recent, "gonka", "gpt-4", key1, 50, 25, 0.005)
	usage(recent, "openai", "gpt-5", key2, 500, 500, 0.10)
	// Outside the 30d window: must not count.
	usage(old, "gonka", "gpt-4", key1, 9999, 9999, 9.99)
	// No client key: counts for provider/model, never for top keys.
	usage(recent, "deepseek", "deepseek-chat", "", 10, 10, 0.001)

	perf := func(provider string, ttft, total int64) {
		data := fmt.Sprintf(`{"latency":{"ttft":%d,"total":%d}}`, ttft, total)
		exec(`INSERT INTO requestDetails (id, timestamp, provider, model, status, data)
			VALUES (?, ?, ?, 'm', 'success', ?)`, fmt.Sprintf("rd-%s-%d", provider, total), recent, provider, data)
	}
	perf("gonka", 40, 100)
	perf("gonka", 45, 120)
	perf("gonka", 42, 110)
	perf("gonka", 48, 130)
	// Only 2 samples: excluded from the fastest ranking.
	perf("openai", 10, 50)
	perf("openai", 12, 60)
	perf("deepseek", 500, 1000)
	perf("deepseek", 520, 1100)
	perf("deepseek", 510, 1200)
}

func callMonitoring(t *testing.T, h *DashboardHandler, period string) MonitoringResponse {
	t.Helper()
	req := httptest.NewRequest(http.MethodGet, "/api/monitoring?period="+period, nil)
	rec := httptest.NewRecorder()
	h.HandleMonitoring(rec, req)
	if rec.Code != http.StatusOK {
		t.Fatalf("HandleMonitoring status = %d, body = %s", rec.Code, rec.Body.String())
	}
	var resp MonitoringResponse
	if err := json.Unmarshal(rec.Body.Bytes(), &resp); err != nil {
		t.Fatalf("decode monitoring response: %v", err)
	}
	return resp
}

func TestHandleMonitoring(t *testing.T) {
	repo, cleanup := setupTestDB(t)
	defer cleanup()
	seedMonitoringDB(t, repo)
	h := NewDashboardHandler(repo)

	resp := callMonitoring(t, h, "30d")
	if resp.Period != "30d" {
		t.Errorf("Period = %q, want 30d", resp.Period)
	}
	if resp.Counts.Providers != 3 || resp.Counts.ProxyPools != 1 || resp.Counts.Combos != 1 || resp.Counts.APIKeys != 2 {
		t.Errorf("Counts = %+v, want providers 3, pools 1, combos 1, keys 2", resp.Counts)
	}
	if len(resp.TopProviders) == 0 || resp.TopProviders[0].Provider != "gonka" || resp.TopProviders[0].Requests != 3 {
		t.Fatalf("TopProviders = %+v, want gonka first with 3 requests", resp.TopProviders)
	}
	if resp.TopProviders[0].Tokens != 525 {
		t.Errorf("gonka tokens = %d, want 525 (350 prompt + 175 completion)", resp.TopProviders[0].Tokens)
	}
	if len(resp.TopModels) == 0 || resp.TopModels[0].Model != "gpt-5" || resp.TopModels[0].Tokens != 1000 {
		t.Fatalf("TopModels = %+v, want gpt-5 first with 1000 tokens (models rank by tokens)", resp.TopModels)
	}
	if len(resp.TopModels) < 2 || resp.TopModels[1].Model != "gpt-4" || resp.TopModels[1].Tokens != 525 {
		t.Fatalf("TopModels = %+v, want gpt-4 second with 525 tokens", resp.TopModels)
	}
	if len(resp.Fastest) != 2 {
		t.Fatalf("Fastest = %+v, want 2 rows (gonka + deepseek; openai has only 2 samples)", resp.Fastest)
	}
	if resp.Fastest[0].Provider != "gonka" || resp.Fastest[0].AvgMs != 115 || resp.Fastest[0].Samples != 4 {
		t.Errorf("Fastest[0] = %+v, want gonka avg 115ms over 4 samples", resp.Fastest[0])
	}
	if resp.Fastest[1].Provider != "deepseek" || resp.Fastest[1].AvgMs != 1100 {
		t.Errorf("Fastest[1] = %+v, want deepseek avg 1100ms", resp.Fastest[1])
	}
	if len(resp.TopKeys) != 2 {
		t.Fatalf("TopKeys = %+v, want 2 rows", resp.TopKeys)
	}
	// Top keys rank by tokens, not by requests: Key Dua (1000 tokens) first.
	if resp.TopKeys[0].Name != "Key Dua" || resp.TopKeys[0].Requests != 1 || resp.TopKeys[0].Tokens != 1000 {
		t.Errorf("TopKeys[0] = %+v, want Key Dua with 1 request and 1000 tokens", resp.TopKeys[0])
	}
	if resp.TopKeys[1].Name != "Key Satu" || resp.TopKeys[1].Requests != 3 || resp.TopKeys[1].Tokens != 525 {
		t.Errorf("TopKeys[1] = %+v, want Key Satu with 3 requests and 525 tokens", resp.TopKeys[1])
	}
	// The server card is live host data, not ledger data.
	if resp.Server.CPUCores <= 0 || resp.Server.GoVersion == "" {
		t.Errorf("Server = %+v, want a live host reading (cores > 0, Go version set)", resp.Server)
	}
	if resp.Server.UptimeSeconds < 0 {
		t.Errorf("Server.UptimeSeconds = %d, want >= 0", resp.Server.UptimeSeconds)
	}
	// An unknown period falls back to 30d.
	if got := callMonitoring(t, h, "bogus"); got.Period != "30d" {
		t.Errorf("bogus period = %q, want 30d fallback", got.Period)
	}
}

func TestMonitoringDoesNotAttributeAmbiguousMasks(t *testing.T) {
	repo, cleanup := setupTestDB(t)
	defer cleanup()
	seedMonitoringDB(t, repo)
	// Two different secrets with the same first eight and last four characters.
	if _, err := repo.RawDB().Exec(`INSERT INTO apiKeys (id, key, name, createdAt)
		VALUES ('k3', 'sk-testk-other-2222', 'Another caller', CURRENT_TIMESTAMP)`); err != nil {
		t.Fatal(err)
	}
	resp := callMonitoring(t, NewDashboardHandler(repo), "30d")
	if len(resp.TopKeys) != 2 || resp.TopKeys[0].Name != "" || resp.TopKeys[0].Tokens != 1000 {
		t.Fatalf("ambiguous usage should be counted once and unnamed: %+v", resp.TopKeys)
	}
}

func TestHandleMonitoringEmptyDB(t *testing.T) {
	repo, cleanup := setupTestDB(t)
	defer cleanup()
	// Counts need proxyPools to exist; an empty database still answers 200
	// with zeros, never with fabricated numbers.
	if _, err := repo.RawDB().Exec(`CREATE TABLE IF NOT EXISTS proxyPools (
		id TEXT PRIMARY KEY, isActive INTEGER DEFAULT 1, testStatus TEXT,
		data TEXT NOT NULL, createdAt TEXT NOT NULL, updatedAt TEXT NOT NULL
	)`); err != nil {
		t.Fatalf("create proxyPools: %v", err)
	}
	h := NewDashboardHandler(repo)
	resp := callMonitoring(t, h, "7d")
	if resp.Period != "7d" {
		t.Errorf("Period = %q, want 7d", resp.Period)
	}
	if resp.Counts != (db.MonitoringCounts{}) {
		t.Errorf("Counts = %+v, want all zeros on an empty database", resp.Counts)
	}
	if len(resp.TopProviders) != 0 || len(resp.TopModels) != 0 || len(resp.Fastest) != 0 || len(resp.TopKeys) != 0 {
		t.Errorf("empty database must yield empty lists, got %+v", resp)
	}
}
