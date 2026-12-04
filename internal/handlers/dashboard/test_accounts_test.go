// 9RouterX — this file is part of a port maintained by https://github.com/yanstd888/ — https://t.me/aiclub_id
// ZRouterX — fork of 9RouterX by yanstd888 (https://github.com/yanstd888/9routerx), maintained by zaiyin (https://github.com/zaiyin/zrouterx)
package dashboard

import (
	"bufio"
	"bytes"
	"context"
	"errors"
	"fmt"
	json "encoding/json/v2"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/go-chi/chi/v5"
)

func TestClassifyTestAccountResult(t *testing.T) {
	tests := []struct {
		name       string
		statusCode int
		body       string
		err        error
		wantStatus accountTestStatus
		wantMsg    string
	}{
		{
			name:       "200 is ok",
			statusCode: http.StatusOK,
			body:       `{"choices":[{"message":{"content":"Hi"}}]}`,
			wantStatus: accountTestOK,
		},
		{
			name:       "403 insufficient_balance envelope is empty",
			statusCode: http.StatusForbidden,
			body:       `{"error": {"code": "insufficient_balance", "message": "balance is zero, please deposit first"}}`,
			wantStatus: accountTestEmpty,
			wantMsg:    "balance is zero, please deposit first",
		},
		{
			name:       "403 balance is zero in plain text is empty",
			statusCode: http.StatusForbidden,
			body:       `balance is zero, please deposit first`,
			wantStatus: accountTestEmpty,
		},
		{
			name:       "403 without a balance signal is an error",
			statusCode: http.StatusForbidden,
			body:       `{"error": {"code": "forbidden", "message": "not allowed here"}}`,
			wantStatus: accountTestError,
		},
		{
			name:       "401 is key invalid",
			statusCode: http.StatusUnauthorized,
			body:       `{"error": {"message": "Incorrect API key provided"}}`,
			wantStatus: accountTestKeyInvalid,
		},
		{
			name:       "429 is rate limited",
			statusCode: http.StatusTooManyRequests,
			body:       `{"error": {"message": "slow down"}}`,
			wantStatus: accountTestRateLimited,
		},
		{
			name:       "500 is an error with the upstream message",
			statusCode: http.StatusInternalServerError,
			body:       `{"error": {"message": "Internal Server Error"}}`,
			wantStatus: accountTestError,
			wantMsg:    "upstream answered 500: Internal Server Error",
		},
		{
			name:       "context deadline is a timeout",
			err:        context.DeadlineExceeded,
			wantStatus: accountTestTimeout,
			wantMsg:    "request timed out",
		},
		{
			name:       "wrapped deadline is a timeout",
			err:        fmt.Errorf("dial: %w", context.DeadlineExceeded),
			wantStatus: accountTestTimeout,
		},
		{
			name:       "other dial errors are errors",
			err:        errors.New("connection refused"),
			wantStatus: accountTestError,
			wantMsg:    "connection refused",
		},
		{
			name:       "long upstream body is truncated",
			statusCode: http.StatusBadGateway,
			body:       strings.Repeat("x", 500),
			wantStatus: accountTestError,
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			gotStatus, gotMsg := classifyTestAccountResult(tt.statusCode, tt.body, tt.err)
			if gotStatus != tt.wantStatus {
				t.Errorf("status = %q, want %q", gotStatus, tt.wantStatus)
			}
			if tt.wantMsg != "" && gotMsg != tt.wantMsg {
				t.Errorf("message = %q, want %q", gotMsg, tt.wantMsg)
			}
			if tt.name == "long upstream body is truncated" && len(gotMsg) > testAccountMessageMax+30 {
				t.Errorf("message length = %d, want it truncated near %d", len(gotMsg), testAccountMessageMax)
			}
		})
	}
}

// testAccountsUpstream starts a fake OpenAI-compatible upstream. The key
// steers the verdict: sk-ok answers 200, sk-empty 403 insufficient_balance,
// sk-bad 401.
func testAccountsUpstream(t *testing.T) *httptest.Server {
	t.Helper()
	return httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path != "/v1/chat/completions" {
			t.Errorf("unexpected path %s", r.URL.Path)
		}
		body, _ := io.ReadAll(r.Body)
		var payload struct {
			Model     string `json:"model"`
			MaxTokens int    `json:"max_tokens"`
			Stream    bool   `json:"stream"`
		}
		_ = json.Unmarshal(body, &payload)
		if payload.Model != "probe-model" {
			t.Errorf("model = %q, want probe-model", payload.Model)
		}
		if payload.MaxTokens != 1 {
			t.Errorf("max_tokens = %d, want 1", payload.MaxTokens)
		}
		if payload.Stream {
			t.Errorf("stream = true, want false")
		}
		switch r.Header.Get("Authorization") {
		case "Bearer sk-ok":
			_, _ = w.Write([]byte(`{"choices":[{"message":{"content":"Hi"}}],"usage":{"total_tokens":2}}`))
		case "Bearer sk-empty":
			w.WriteHeader(http.StatusForbidden)
			_, _ = w.Write([]byte(`{"error": {"code": "insufficient_balance", "message": "balance is zero, please deposit first"}}`))
		case "Bearer sk-bad":
			w.WriteHeader(http.StatusUnauthorized)
			_, _ = w.Write([]byte(`{"error": {"message": "Incorrect API key provided"}}`))
		default:
			t.Errorf("unexpected authorization %q", r.Header.Get("Authorization"))
			w.WriteHeader(http.StatusUnauthorized)
		}
	}))
}

// testAccountsHandler boots a handler + router against an empty test DB.
// The caller seeds the connections it needs.
func testAccountsHandler(t *testing.T) (*DashboardHandler, chi.Router, func()) {
	t.Helper()
	repo, cleanup := setupTestDB(t)
	if _, err := repo.RawDB().Exec(`CREATE TABLE IF NOT EXISTS providerConnections (
		id TEXT PRIMARY KEY,
		provider TEXT,
		authType TEXT,
		name TEXT,
		email TEXT,
		priority INTEGER,
		isActive INTEGER DEFAULT 1,
		data TEXT NOT NULL,
		createdAt TEXT NOT NULL,
		updatedAt TEXT NOT NULL
	);`); err != nil {
		t.Fatalf("create providerConnections: %v", err)
	}
	h := NewDashboardHandler(repo)
	router := chi.NewRouter()
	RegisterRoutes(router, h)
	return h, router, cleanup
}

// testAccountsFixture boots a handler with three active API-key connections
// on one node, each key steering the fake upstream to a different verdict.
func testAccountsFixture(t *testing.T) (*DashboardHandler, chi.Router, func()) {
	upstream := testAccountsUpstream(t)
	h, router, cleanup := testAccountsHandler(t)
	seed := func(id, name, key string) {
		data, _ := json.Marshal(map[string]any{
			"apiKey":               key,
			"providerSpecificData": map[string]any{"baseUrl": upstream.URL},
		})
		if err := h.Repo.CreateProviderConnectionFull(id, "openai-compatible-test", "apikey", name, nil, string(data)); err != nil {
			t.Fatalf("create connection %s: %v", id, err)
		}
	}
	seed("conn-ok", "Key OK", "sk-ok")
	seed("conn-empty", "Key Empty", "sk-empty")
	seed("conn-bad", "Key Bad", "sk-bad")
	return h, router, func() {
		upstream.Close()
		cleanup()
	}
}

// testAccountsCall runs the endpoint and parses the NDJSON stream into the
// per-result lines plus the final done line.
func testAccountsCall(t *testing.T, router chi.Router, providerID string, body map[string]any) ([]map[string]any, map[string]any) {
	payload, _ := json.Marshal(body)
	req := httptest.NewRequest(http.MethodPost, "/api/providers/"+providerID+"/test-accounts", bytes.NewReader(payload))
	rec := httptest.NewRecorder()
	router.ServeHTTP(rec, req)
	if rec.Code != http.StatusOK {
		t.Fatalf("test-accounts: %d %s", rec.Code, rec.Body.String())
	}
	if ct := rec.Header().Get("Content-Type"); ct != "application/x-ndjson" {
		t.Fatalf("content-type = %q, want application/x-ndjson", ct)
	}
	var results []map[string]any
	var done map[string]any
	for _, line := range strings.Split(strings.TrimSpace(rec.Body.String()), "\n") {
		if strings.TrimSpace(line) == "" {
			continue
		}
		var parsed map[string]any
		if err := json.Unmarshal([]byte(line), &parsed); err != nil {
			t.Fatalf("unparsable NDJSON line %q: %v", line, err)
		}
		if parsed["done"] != nil {
			done = parsed
			continue
		}
		results = append(results, parsed["result"].(map[string]any))
	}
	return results, done
}

// The sweep dials every active connection with a 1-token completion and
// classifies OK, EMPTY (403 insufficient_balance) and 401 distinctly.
func TestHandleTestAccountsClassifies(t *testing.T) {
	h, router, cleanup := testAccountsFixture(t)
	defer cleanup()

	results, done := testAccountsCall(t, router, "openai-compatible-test", map[string]any{"model": "probe-model"})
	if done == nil {
		t.Fatal("stream ended without a done line")
	}
	if len(results) != 3 {
		t.Fatalf("results = %d, want 3", len(results))
	}
	byID := map[string]map[string]any{}
	for _, r := range results {
		byID[r["id"].(string)] = r
	}
	if byID["conn-ok"]["status"] != "ok" {
		t.Errorf("conn-ok status = %v, want ok", byID["conn-ok"]["status"])
	}
	if byID["conn-empty"]["status"] != "empty" {
		t.Errorf("conn-empty status = %v, want empty", byID["conn-empty"]["status"])
	}
	if msg, _ := byID["conn-empty"]["message"].(string); !strings.Contains(msg, "balance is zero") {
		t.Errorf("conn-empty message = %q, want it to name the zero balance", msg)
	}
	if byID["conn-bad"]["status"] != "key_invalid" {
		t.Errorf("conn-bad status = %v, want key_invalid", byID["conn-bad"]["status"])
	}
	for _, r := range results {
		if r["latencyMs"] == nil {
			t.Errorf("result %v carries no latencyMs", r["id"])
		}
	}
	summary := done["summary"].(map[string]any)
	if summary["ok"] != float64(1) || summary["empty"] != float64(1) || summary["invalid"] != float64(1) {
		t.Errorf("summary = %v, want ok/empty/invalid = 1/1/1", summary)
	}

	// The failed account's error is recorded on its row (the "account info
	// shows nothing" gap); the healthy account's row is untouched.
	emptyConn, err := h.Repo.GetProviderConnectionByID("conn-empty")
	if err != nil {
		t.Fatalf("read conn-empty: %v", err)
	}
	raw, _ := decodeConnectionData(emptyConn.Data)
	lastErr, _ := raw["lastError"].(map[string]any)
	if lastErr == nil {
		t.Fatal("conn-empty has no lastError recorded")
	}
	if msg, _ := lastErr["message"].(string); !strings.Contains(msg, "balance is zero") {
		t.Errorf("conn-empty lastError = %q, want the zero-balance message", msg)
	}
	if status, _ := lastErr["status"].(float64); status != 403 {
		t.Errorf("conn-empty lastError status = %v, want 403", status)
	}
	okConn, err := h.Repo.GetProviderConnectionByID("conn-ok")
	if err != nil {
		t.Fatalf("read conn-ok: %v", err)
	}
	rawOK, _ := decodeConnectionData(okConn.Data)
	if _, hasErr := rawOK["lastError"]; hasErr {
		t.Errorf("conn-ok row gained a lastError it should not have: %v", rawOK["lastError"])
	}
}

// Input guards: an empty model is refused, and a node with no active
// connections answers with an empty result set instead of an error.
func TestHandleTestAccountsInputGuards(t *testing.T) {
	_, router, cleanup := testAccountsFixture(t)
	defer cleanup()

	payload, _ := json.Marshal(map[string]any{"model": "  "})
	req := httptest.NewRequest(http.MethodPost, "/api/providers/openai-compatible-test/test-accounts", bytes.NewReader(payload))
	rec := httptest.NewRecorder()
	router.ServeHTTP(rec, req)
	if rec.Code != http.StatusBadRequest {
		t.Errorf("empty model = %d, want 400", rec.Code)
	}

	results, done := testAccountsCall(t, router, "openai-compatible-nothing", map[string]any{"model": "probe-model"})
	if done == nil {
		t.Fatal("stream ended without a done line")
	}
	if len(results) != 0 {
		t.Errorf("results = %d, want 0 for a node with no connections", len(results))
	}
	summary := done["summary"].(map[string]any)
	if summary["ok"] != float64(0) || summary["empty"] != float64(0) {
		t.Errorf("summary = %v, want all zeros", summary)
	}
}

// The stream must deliver every result row plus the done line, even when
// the five workers write concurrently. Regression test for the live bug:
// with 70 accounts on dahl (950 on Gonka) the stream ended after 1-5
// rows with no done line, because concurrent w.Write calls raced on the
// server's bufio and the write errors were swallowed.
//
// This deliberately runs against httptest.NewServer, not a
// ResponseRecorder: a recorder buffers the whole body behind a mutex and
// never reproduces the race, while a real server hands the handler a
// bufio-backed ResponseWriter exactly like production.
func TestHandleTestAccountsStreamsEveryRow(t *testing.T) {
	const n = 60
	upstream := testAccountsUpstream(t)
	h, router, cleanup := testAccountsHandler(t)
	defer func() {
		upstream.Close()
		cleanup()
	}()

	keys := []string{"sk-ok", "sk-empty", "sk-bad"}
	for i := 0; i < n; i++ {
		data, _ := json.Marshal(map[string]any{
			"apiKey":               keys[i%len(keys)],
			"providerSpecificData": map[string]any{"baseUrl": upstream.URL},
		})
		id := fmt.Sprintf("conn-%03d", i)
		if err := h.Repo.CreateProviderConnectionFull(id, "openai-compatible-test", "apikey", fmt.Sprintf("Key %03d", i), nil, string(data)); err != nil {
			t.Fatalf("create connection %s: %v", id, err)
		}
	}

	srv := httptest.NewServer(router)
	defer srv.Close()

	payload, _ := json.Marshal(map[string]any{"model": "probe-model"})
	resp, err := http.Post(srv.URL+"/api/providers/openai-compatible-test/test-accounts", "application/json", bytes.NewReader(payload))
	if err != nil {
		t.Fatalf("POST test-accounts: %v", err)
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		body, _ := io.ReadAll(resp.Body)
		t.Fatalf("test-accounts: %d %s", resp.StatusCode, body)
	}
	if ct := resp.Header.Get("Content-Type"); ct != "application/x-ndjson" {
		t.Fatalf("content-type = %q, want application/x-ndjson", ct)
	}

	seen := map[string]bool{}
	var done map[string]any
	reader := bufio.NewReader(resp.Body)
	for {
		line, err := reader.ReadString('\n')
		if strings.TrimSpace(line) != "" {
			var parsed map[string]any
			if jerr := json.Unmarshal([]byte(line), &parsed); jerr != nil {
				t.Fatalf("unparsable NDJSON line %q: %v", line, jerr)
			}
			if parsed["done"] != nil {
				done = parsed
				continue
			}
			result, ok := parsed["result"].(map[string]any)
			if !ok {
				t.Fatalf("NDJSON line is neither a result nor done: %q", line)
			}
			seen[result["id"].(string)] = true
		}
		if err != nil {
			if err == io.EOF {
				break
			}
			t.Fatalf("reading stream: %v", err)
		}
	}
	if len(seen) != n {
		t.Errorf("streamed %d distinct result rows, want %d", len(seen), n)
	}
	if done == nil {
		t.Fatal("stream ended without a done line")
	}
	results, ok := done["results"].([]any)
	if !ok || len(results) != n {
		t.Errorf("done line carries %d results, want %d", len(results), n)
	}
	summary, ok := done["summary"].(map[string]any)
	if !ok {
		t.Fatal("done line carries no summary")
	}
	if summary["ok"] != float64(n/3) || summary["empty"] != float64(n/3) || summary["invalid"] != float64(n/3) {
		t.Errorf("summary = %v, want ok/empty/invalid = %d/%d/%d", summary, n/3, n/3, n/3)
	}
}
