// 9RouterX — this file is part of a port maintained by https://github.com/yanstd888/ — https://t.me/aiclub_id
// ZRouterX — fork of 9RouterX by yanstd888 (https://github.com/yanstd888/9routerx), maintained by zaiyin (https://github.com/zaiyin/zrouterx)
package dashboard

import (
"bytes"
"os"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"testing"
	"time"

	"zrouterx/proxy/internal/db"
)

func TestHandleGetBurnRate(t *testing.T) {
	database, cleanup := setupTestDB(t)
	defer cleanup()
	if err := db.EnsureCoreSchema(database.RawDB()); err != nil {
		t.Fatal(err)
	}
	repo := database
	router := setupTestRouter(repo)

	// Seed usage
	for i := 0; i < 24; i++ {
		ts := time.Now().UTC().Add(-time.Duration(i) * time.Hour).Format("2006-01-02T15:04:05Z")
		if _, err := repo.RawDB().Exec(
			`INSERT INTO usageHistory (timestamp, provider, model, promptTokens, completionTokens, cost, status)
			 VALUES (?, 'deepseek', 'deepseek-chat', 1000, 100, 0.01, 'success')`, ts); err != nil {
			t.Fatal(err)
		}
	}

	req := httptest.NewRequest(http.MethodGet, "/api/burn-rate", nil)
	rec := httptest.NewRecorder()
	router.ServeHTTP(rec, req)

	if rec.Code != http.StatusOK {
		t.Fatalf("status = %d, body = %s", rec.Code, rec.Body.String())
	}
	var resp struct {
		WindowHours   int64   `json:"windowHours"`
		Tokens        int64   `json:"tokens"`
		CostUsd       float64 `json:"costUsd"`
		TokensPerHour float64 `json:"tokensPerHour"`
		CostPerHour   float64 `json:"costPerHourUsd"`
	}
	if err := json.Unmarshal(rec.Body.Bytes(), &resp); err != nil {
		t.Fatalf("decode: %v", err)
	}
	if resp.WindowHours != 24 {
		t.Errorf("window = %d, want 24", resp.WindowHours)
	}
	if resp.Tokens <= 0 || resp.CostUsd <= 0 {
		t.Errorf("tokens = %d, cost = %v; want positive from seeded data", resp.Tokens, resp.CostUsd)
	}
	if resp.TokensPerHour <= 0 {
		t.Errorf("tokensPerHour = %v, want positive", resp.TokensPerHour)
	}
}


// TestTestHandleGetBurnRate_ChecksRowsErr pins S2 deterministically: the budget projection loop must call
// rows.Err() after iteration ends, otherwise a read that fails partway
// silently drops rows (analytics totals / budget projection / hydrated cache)
// with no error. Source guard because sqlite cannot be made to fail mid-scan
// reliably in-process.
func TestHandleGetBurnRate_ChecksRowsErr(t *testing.T) {
	src, err := os.ReadFile("burn_rate.go")
	if err != nil {
		t.Fatalf("read source: %v", err)
	}
	if !bytes.Contains(src, []byte("rows.Err()")) {
		t.Errorf("burn_rate.go does not check rows.Err(); a truncated read would drop rows silently")
	}
}
