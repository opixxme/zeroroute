// 9RouterX — this file is part of a port maintained by https://github.com/yanstd888/ — https://t.me/aiclub_id
// ZRouterX — fork of 9RouterX by yanstd888 (https://github.com/yanstd888/9routerx), maintained by zaiyin (https://github.com/zaiyin/zrouterx)
package dashboard

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"io"
	"net"
	"net/http"
	"strings"
	"sync"
	"time"

	json "encoding/json/v2"

	"zrouterx/proxy/internal/handlerutil"
	"zrouterx/proxy/internal/log"
	"zrouterx/proxy/internal/models"
	"zrouterx/proxy/internal/providers"
	"zrouterx/proxy/internal/proxy"
)

// Test Accounts (POST /api/providers/{id}/test-accounts): dial every active
// connection of a provider node with one tiny Chat Completions request and
// report which accounts are actually usable.
//
// The connection probe (GET {base}/models) can never see a dead balance — a
// Gonka account whose credits are gone still answers the model list, so it
// reads "Passed" until a real chat request hits the 403 "balance is zero".
// The arena does dial a real completion, but only against connections[0]
// and without writing the error back, so the account page keeps looking
// healthy. This endpoint closes both gaps: it dials every active account
// with max_tokens=1 and records each failure on the connection row through
// RecordConnectionScopedError, the same path the chat pipeline uses, so the
// account info shows the error afterwards.
//
// The response streams NDJSON so the modal can render rows as they land
// instead of staring at a spinner for the whole sweep (950 accounts at
// ~1s each is minutes, even with 5 workers): one {"result": {...}} line per
// account, then a final {"done": true, "results": [...], "summary": {...}}
// line. Aborting the fetch cancels the request context, which stops the
// workers; the stream then simply ends without the done line and the rows
// already received stay valid.

const (
	// testAccountsWorkers bounds the sweep: five parallel dials keep a
	// 950-account node under ~4 minutes while staying far below the
	// per-host connection pressure the usage drain already measured.
	testAccountsWorkers = 5
	// testAccountTimeout bounds one account's dial. The probe's 15s cap
	// would cut slow relayed upstreams short; 30s is the sweep's budget.
	testAccountTimeout = 30 * time.Second
	// testAccountDefaultTokens is the completion size: one token proves the
	// account can answer without spending any meaningful quota.
	testAccountDefaultTokens = 1
	testAccountMaxTokens     = 16
	// testAccountMessageMax truncates an upstream error body in the result
	// message; the full body is never needed to tell accounts apart.
	testAccountMessageMax = 200
)

type accountTestStatus string

const (
	accountTestOK           accountTestStatus = "ok"
	accountTestEmpty        accountTestStatus = "empty"
	accountTestKeyInvalid   accountTestStatus = "key_invalid"
	accountTestRateLimited  accountTestStatus = "rate_limited"
	accountTestTimeout      accountTestStatus = "timeout"
	accountTestError        accountTestStatus = "error"
	accountTestNoCredential accountTestStatus = "no_credential"
	accountTestSkipped      accountTestStatus = "skipped"
)

type accountTestResult struct {
	ID        string            `json:"id"`
	Name      string            `json:"name"`
	Status    accountTestStatus `json:"status"`
	Message   string            `json:"message,omitempty"`
	LatencyMs int64             `json:"latencyMs,omitempty"`
}

type accountTestSummary struct {
	OK           int `json:"ok"`
	Empty        int `json:"empty"`
	Invalid      int `json:"invalid"`
	RateLimited  int `json:"rateLimited"`
	Timeout      int `json:"timeout"`
	Error        int `json:"error"`
	NoCredential int `json:"noCredential"`
	Skipped      int `json:"skipped"`
}

func summarizeAccountTests(results []accountTestResult) accountTestSummary {
	var s accountTestSummary
	for _, r := range results {
		switch r.Status {
		case accountTestOK:
			s.OK++
		case accountTestEmpty:
			s.Empty++
		case accountTestKeyInvalid:
			s.Invalid++
		case accountTestRateLimited:
			s.RateLimited++
		case accountTestTimeout:
			s.Timeout++
		case accountTestError:
			s.Error++
		case accountTestNoCredential:
			s.NoCredential++
		case accountTestSkipped:
			s.Skipped++
		}
	}
	return s
}

// classifyTestAccountResult maps one dial outcome to a status and a short
// message. err is the dial error (nil when the upstream answered);
// statusCode and body are only meaningful when err is nil. The empty
// verdict keys on the upstream's own words — Gonka answers 403 with
// {"error": {"code": "insufficient_balance", "message": "balance is zero,
// please deposit first"}} — so a 403 without those words is an error, not
// an empty account.
func classifyTestAccountResult(statusCode int, body string, err error) (accountTestStatus, string) {
	if err != nil {
		if errors.Is(err, context.DeadlineExceeded) {
			return accountTestTimeout, "request timed out"
		}
		var ne net.Error
		if errors.As(err, &ne) && ne.Timeout() {
			return accountTestTimeout, "request timed out"
		}
		return accountTestError, truncateTestAccountMessage(err.Error())
	}
	switch statusCode {
	case http.StatusOK:
		return accountTestOK, ""
	case http.StatusUnauthorized:
		return accountTestKeyInvalid, "upstream answered 401: invalid API key"
	case http.StatusTooManyRequests:
		return accountTestRateLimited, "upstream answered 429: rate limited"
	case http.StatusForbidden:
		lower := strings.ToLower(body)
		if strings.Contains(lower, "balance is zero") || strings.Contains(lower, "insufficient_balance") {
			return accountTestEmpty, extractTestAccountMessage(body)
		}
		return accountTestError, "upstream answered 403: " + truncateTestAccountMessage(extractTestAccountMessage(body))
	default:
		msg := extractTestAccountMessage(body)
		if msg == "" {
			msg = fmt.Sprintf("upstream answered %d", statusCode)
		} else {
			msg = fmt.Sprintf("upstream answered %d: %s", statusCode, msg)
		}
		return accountTestError, truncateTestAccountMessage(msg)
	}
}

// extractTestAccountMessage pulls the human-readable message out of an
// upstream error body — an OpenAI-style {"error": {"message": ...}} envelope
// first, a plain {"error": "..."} second — and falls back to the raw body.
func extractTestAccountMessage(body string) string {
	body = strings.TrimSpace(body)
	if body == "" {
		return ""
	}
	var envelope struct {
		Error any `json:"error"`
	}
	if err := json.Unmarshal([]byte(body), &envelope); err == nil && envelope.Error != nil {
		switch e := envelope.Error.(type) {
		case string:
			return strings.TrimSpace(e)
		case map[string]any:
			if m, ok := e["message"].(string); ok {
				return strings.TrimSpace(m)
			}
		}
	}
	return body
}

func truncateTestAccountMessage(msg string) string {
	msg = strings.TrimSpace(msg)
	if len(msg) > testAccountMessageMax {
		return msg[:testAccountMessageMax]
	}
	return msg
}

// testAccountDo performs one test-accounts dial. Package-level so tests can
// stub the upstream call instead of hitting the network. It mirrors
// connectionProbeDo (nil client keeps http.DefaultClient; a proxy failure
// retries direct through directProbeClient) with the sweep's 30s budget
// instead of the probe's 15s.
var testAccountDo = func(ctx context.Context, client *http.Client, rawURL string, headers map[string]string, body []byte) (int, []byte, error) {
	ctx, cancel := context.WithTimeout(ctx, testAccountTimeout)
	defer cancel()

	var reader io.Reader
	if len(body) > 0 {
		reader = bytes.NewReader(body)
	}
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, rawURL, reader)
	if err != nil {
		return 0, nil, err
	}
	for k, v := range headers {
		req.Header.Set(k, v)
	}
	if client == nil {
		client = http.DefaultClient
	}
	resp, err := client.Do(req)
	if isProxyFailure(err, resp) {
		if resp != nil {
			resp.Body.Close()
		}
		var directReader io.Reader
		if len(body) > 0 {
			directReader = bytes.NewReader(body)
		}
		if directReq, dErr := http.NewRequestWithContext(ctx, http.MethodPost, rawURL, directReader); dErr == nil {
			for k, v := range headers {
				directReq.Header.Set(k, v)
			}
			if directResp, dErr2 := directProbeClient.Do(directReq); dErr2 == nil {
				resp = directResp
				err = nil
			}
		}
	}
	if err != nil {
		return 0, nil, err
	}
	defer resp.Body.Close()
	out, err := io.ReadAll(io.LimitReader(resp.Body, 1<<20))
	return resp.StatusCode, out, err
}

// HandleTestAccounts handles POST /api/providers/{id}/test-accounts
// {model, maxTokens?}. The id is the storage key the detail page already
// uses: a provider id for registered providers, a node id for custom nodes.
func (h *DashboardHandler) HandleTestAccounts(w http.ResponseWriter, r *http.Request) {
	id := getURLParam(r, "id")
	if id == "" {
		handlerutil.WriteJSONError(w, http.StatusBadRequest, "missing provider id")
		return
	}
	body, err := io.ReadAll(io.LimitReader(r.Body, 1<<20))
	if err != nil {
		handlerutil.WriteJSONError(w, http.StatusBadRequest, "failed to read body")
		return
	}
	defer r.Body.Close()
	var req struct {
		Model     string `json:"model"`
		MaxTokens int    `json:"maxTokens"`
	}
	if err := json.Unmarshal(body, &req); err != nil {
		handlerutil.WriteJSONError(w, http.StatusBadRequest, "invalid JSON")
		return
	}
	model := strings.TrimSpace(req.Model)
	if model == "" {
		handlerutil.WriteJSONError(w, http.StatusBadRequest, "model is empty")
		return
	}
	maxTokens := req.MaxTokens
	if maxTokens <= 0 {
		maxTokens = testAccountDefaultTokens
	}
	if maxTokens > testAccountMaxTokens {
		maxTokens = testAccountMaxTokens
	}

	connections, err := h.Repo.GetProviderConnections(id, true)
	if err != nil {
		handlerutil.WriteJSONError(w, http.StatusInternalServerError, "failed to load connections")
		return
	}

	w.Header().Set("Content-Type", "application/x-ndjson")
	w.Header().Set("Cache-Control", "no-cache")
	flusher, _ := w.(http.Flusher)
	flush := func() {
		if flusher != nil {
			flusher.Flush()
		}
	}

	ctx := r.Context()
	results := make([]accountTestResult, 0, len(connections))
	var mu sync.Mutex
	var wg sync.WaitGroup
	jobs := make(chan int)
	for worker := 0; worker < testAccountsWorkers; worker++ {
		wg.Add(1)
		go func() {
			defer wg.Done()
			for idx := range jobs {
				if ctx.Err() != nil {
					return
				}
				res := h.testOneAccount(ctx, connections[idx], id, model, maxTokens)
				if ctx.Err() != nil {
					return
				}
				// The response writer is not safe for concurrent use:
				// five workers writing NDJSON lines at once raced on
				// the server's bufio and silently dropped most of the
				// stream — the sweep ended HTTP 200 with no done line.
				// Marshal, write and flush happen atomically under the
				// mutex that also guards results, so only one worker
				// ever touches the writer at a time.
				mu.Lock()
				results = append(results, res)
				line, _ := json.Marshal(map[string]any{"result": res})
				_, _ = w.Write(append(line, '\n'))
				flush()
				mu.Unlock()
			}
		}()
	}
feed:
	for i := range connections {
		select {
		case jobs <- i:
		case <-ctx.Done():
			break feed
		}
	}
	close(jobs)
	wg.Wait()
	if ctx.Err() != nil {
		// The operator stopped the sweep: the rows already streamed stay
		// valid, and no done line is written.
		return
	}
	summary := summarizeAccountTests(results)
	line, _ := json.Marshal(map[string]any{
		"done":    true,
		"results": results,
		"summary": summary,
	})
	// Same lock as the workers: the done line is the last write to the
	// stream, so it goes through the same serialized path.
	mu.Lock()
	_, _ = w.Write(append(line, '\n'))
	flush()
	mu.Unlock()
}

// testOneAccount dials one connection with a minimal Chat Completions
// request and classifies the outcome. Credentials come from the hydrated
// row (GetProviderConnections unseals the vault slots), exactly like the
// arena; nothing credential-shaped is ever logged or returned.
func (h *DashboardHandler) testOneAccount(ctx context.Context, conn *models.ProviderConnection, providerID, model string, maxTokens int) accountTestResult {
	name := conn.ID
	if conn.Name != nil && *conn.Name != "" {
		name = *conn.Name
	}
	res := accountTestResult{ID: conn.ID, Name: name}

	raw, _ := decodeConnectionData(conn.Data)
	if raw == nil {
		raw = map[string]any{}
	}
	data := parseConnectionProbeData(raw)
	credential, kind := h.arenaCredential(conn, data)
	switch kind {
	case arenaAuthOAuth, arenaAuthCookie:
		res.Status = accountTestSkipped
		res.Message = fmt.Sprintf("uses %s auth; this test dials API-key connections only", kind)
		return res
	case arenaAuthUnusable:
		res.Status = accountTestNoCredential
		res.Message = "no credential stored"
		return res
	}
	base := h.arenaBaseURL(providerID, conn, data, raw)
	if base == "" {
		res.Status = accountTestError
		res.Message = "connection carries no base URL"
		return res
	}

	// A loopback base (ollama on the same box, a test upstream) needs the
	// marker the SSRF guard checks, the same way the probe grants it.
	callCtx := ctx
	if probeBaseIsLoopback(base) {
		callCtx = proxy.WithAllowLoopback(ctx)
	}
	client, _ := h.probeHTTPClient(data, raw)
	// The probe client caps at the probe's 15s timeout; this sweep allows
	// 30s per account, so the transport is kept and only the cap is raised.
	if client != nil {
		client = &http.Client{Transport: client.Transport, Timeout: testAccountTimeout}
	}

	payload, _ := json.Marshal(map[string]any{
		"model":      model,
		"max_tokens": maxTokens,
		"stream":     false,
		"messages":   []map[string]string{{"role": "user", "content": "Hi"}},
	})
	start := time.Now()
	statusCode, respBody, err := testAccountDo(callCtx, client, arenaChatEndpoint(base),
		map[string]string{
			"Authorization": "Bearer " + credential,
			"Content-Type":  "application/json",
		}, payload)
	res.LatencyMs = time.Since(start).Milliseconds()
	if callCtx.Err() != nil {
		res.Status = accountTestError
		res.Message = "cancelled"
		return res
	}
	status, message := classifyTestAccountResult(statusCode, string(respBody), err)
	res.Status = status
	res.Message = message
	if status != accountTestOK {
		h.recordTestAccountFailure(conn.ID, providerID, model, statusCode, message, err)
	}
	return res
}

// recordTestAccountFailure writes a failed test onto the connection row
// through the same path the chat pipeline uses (fallback.go), so the
// account info shows the error afterwards instead of staying green. The
// backoff level comes from the same classification the chat path applies.
func (h *DashboardHandler) recordTestAccountFailure(connID, providerID, model string, statusCode int, message string, err error) {
	if h.Repo == nil {
		return
	}
	status := statusCode
	if err != nil {
		status = 0
	}
	text := message
	if text == "" {
		text = fmt.Sprintf("%d upstream error", status)
	}
	current := h.Repo.GetConnectionBackoffLevel(connID)
	classification := providers.ClassifyErrorForProvider(status, text, current, providerID)
	if recErr := h.Repo.RecordConnectionScopedError(connID, model, "test-accounts", status, text, classification.NewBackoffLevel); recErr != nil {
		log.Warn("test-accounts", "record connection error failed", "conn", connID, "error", recErr)
	}
}
