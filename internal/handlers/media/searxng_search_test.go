// 9RouterX — source port and modifications by https://github.com/yanstd888/ — https://t.me/aiclub_id
// ZRouterX — fork of 9RouterX by yanstd888 (https://github.com/yanstd888/9routerx), maintained by zaiyin (https://github.com/zaiyin/zrouterx)
package media

import (
	json "encoding/json/v2"
	"fmt"
	"net"
	"net/http"
	"net/http/httptest"
	"net/url"
	"strings"
	"sync"
	"testing"

	"zrouterx/proxy/internal/db"
	"zrouterx/proxy/internal/handlers/chat"
	"zrouterx/proxy/internal/providers"
)

// searxngStub is a fake SearXNG instance: it answers GET /search with
// pageSize results per page and records every request it saw.
type searxngStub struct {
	server   *httptest.Server
	mu       sync.Mutex
	seen     []*http.Request
	pageSize int
	status   int
	body     string
}

func newSearxngStub(t *testing.T, pageSize, status int, body string) *searxngStub {
	t.Helper()
	stub := &searxngStub{pageSize: pageSize, status: status, body: body}
	stub.server = httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		stub.mu.Lock()
		stub.seen = append(stub.seen, r)
		stub.mu.Unlock()
		if stub.status != http.StatusOK {
			w.WriteHeader(stub.status)
			_, _ = w.Write([]byte(stub.body))
			return
		}
		page := 1
		if _, err := fmt.Sscanf(r.URL.Query().Get("pageno"), "%d", &page); err != nil {
			page = 1
		}
		results := make([]map[string]any, 0, stub.pageSize)
		for i := 1; i <= stub.pageSize; i++ {
			results = append(results, map[string]any{
				"title":         fmt.Sprintf("Result %d-%d", page, i),
				"url":           fmt.Sprintf("https://example.com/%d/%d", page, i),
				"content":       fmt.Sprintf("page %d result %d text", page, i),
				"publishedDate": "2026-12-01T00:00:00Z",
			})
		}
		w.Header().Set("Content-Type", "application/json")
		raw, _ := json.Marshal(map[string]any{"results": results})
		_, _ = w.Write(raw)
	}))
	t.Cleanup(stub.server.Close)
	return stub
}

func (s *searxngStub) requests() []*http.Request {
	s.mu.Lock()
	defer s.mu.Unlock()
	return append([]*http.Request(nil), s.seen...)
}

// newSearxngHandler builds a media handler whose SearXNG calls land on stub.
// With withConn a connection carrying the stub host is stored; without one
// the keyless path is used (via SEARXNG_URL in the tests that need it).
func newSearxngHandler(t *testing.T, stub *searxngStub, withConn bool) *MediaHandler {
	t.Helper()
	database, cleanup := setupMultimodalTestDB(t)
	t.Cleanup(cleanup)
	repo := db.NewRepo(database)
	if withConn {
		data, _ := json.Marshal(map[string]any{"baseUrl": stub.server.URL})
		if _, err := database.Exec(`INSERT INTO providerConnections (id, provider, authType, name, priority, isActive, data, createdAt, updatedAt) VALUES
			('conn-searxng-1', 'searxng', 'apikey', 'SearXNG', 1, 1, ?, '2026-11-27T00:00:00Z', '2026-11-27T00:00:00Z')`, string(data)); err != nil {
			t.Fatalf("seed connection: %v", err)
		}
	}
	chatH := chat.NewChatHandler(repo, nil)
	return NewMediaHandler(repo, nil, chatH)
}

func runSearxng(t *testing.T, h *MediaHandler, body string) (*httptest.ResponseRecorder, error) {
	t.Helper()
	req := httptest.NewRequest(http.MethodPost, "/v1/search", strings.NewReader(body))
	req.Header.Set("Content-Type", "application/json")
	rec := httptest.NewRecorder()
	err := h.handleSearxng(rec, req, []byte(body), "/v1/search", &chat.ModelInfo{Provider: "searxng", Model: "gpt-4o"})
	return rec, err
}

func TestSearxngNormalizeBase(t *testing.T) {
	tests := []struct {
		in   string
		want string
	}{
		{"http://127.0.0.1:8888", "http://127.0.0.1:8888/search"},
		{"http://127.0.0.1:8888/search", "http://127.0.0.1:8888/search"},
		{"http://127.0.0.1:8888/search/", "http://127.0.0.1:8888/search"},
		{"http://192.168.1.5:8888/v1/chat/completions", "http://192.168.1.5:8888/search"},
		{"https://search.example.com/", "https://search.example.com/search"},
		{"", ""},
		{"not-a-url", ""},
		{"ftp://example.com/search", ""},
	}
	for _, tt := range tests {
		if got := searxngNormalizeBase(tt.in); got != tt.want {
			t.Errorf("searxngNormalizeBase(%q) = %q, want %q", tt.in, got, tt.want)
		}
	}
}

func TestSearxngSearchBase_Precedence(t *testing.T) {
	cfg := providers.KnownProviders["searxng"]
	if cfg.SearchURL != searxngDefaultSearchURL {
		t.Fatalf("registry SearchURL = %q, want %q", cfg.SearchURL, searxngDefaultSearchURL)
	}
	connData := &chat.ConnectionData{BaseURL: "http://10.0.0.2:8888"}
	if got := searxngSearchBase(connData, &cfg); got != "http://10.0.0.2:8888/search" {
		t.Errorf("connection host = %q, want the connection host", got)
	}
	t.Setenv("ZROUTERX_SEARXNG_URL", "http://10.0.0.3:8888/search")
	if got := searxngSearchBase(nil, &cfg); got != "http://10.0.0.3:8888/search" {
		t.Errorf("env host = %q, want the env host", got)
	}
	t.Setenv("ZROUTERX_SEARXNG_URL", "")
	t.Setenv("SEARXNG_URL", "http://10.0.0.4:8888")
	if got := searxngSearchBase(nil, &cfg); got != "http://10.0.0.4:8888/search" {
		t.Errorf("legacy env host = %q, want the env host", got)
	}
	t.Setenv("SEARXNG_URL", "")
	if got := searxngSearchBase(nil, &cfg); got != searxngDefaultSearchURL {
		t.Errorf("default = %q, want %q", got, searxngDefaultSearchURL)
	}
	if got := searxngSearchBase(nil, nil); got != searxngDefaultSearchURL {
		t.Errorf("nil config = %q, want %q", got, searxngDefaultSearchURL)
	}
}

// A stored connection's host is dialled, the query is normalised, and the
// answer is mapped onto the gateway's search shape.
func TestSearxngSearch_MapsRequestAndResponse(t *testing.T) {
	stub := newSearxngStub(t, 2, http.StatusOK, "")
	h := newSearxngHandler(t, stub, true)
	rec, err := runSearxng(t, h, `{"query":"  zrouterx   release ","max_results":2}`)
	if err != nil {
		t.Fatalf("search error: %v", err)
	}
	if rec.Code != http.StatusOK {
		t.Fatalf("status %d: %s", rec.Code, rec.Body.String())
	}
	seen := stub.requests()
	if len(seen) != 1 {
		t.Fatalf("upstream calls = %d, want 1", len(seen))
	}
	got := seen[0]
	if got.Method != http.MethodGet {
		t.Errorf("method = %s, want GET", got.Method)
	}
	q := got.URL.Query()
	if q.Get("q") != "zrouterx release" || q.Get("format") != "json" || q.Get("categories") != "general" || q.Get("pageno") != "1" {
		t.Errorf("query = %v, want the normalised query with format=json, categories=general, pageno=1", got.URL.RawQuery)
	}
	if !strings.HasPrefix(got.URL.Path, "/search") {
		t.Errorf("path = %s, want /search", got.URL.Path)
	}

	var res map[string]any
	if err := json.Unmarshal(rec.Body.Bytes(), &res); err != nil {
		t.Fatalf("decode: %v", err)
	}
	if res["provider"] != "searxng" || res["query"] != "zrouterx release" {
		t.Errorf("response = %v", res)
	}
	results, _ := res["results"].([]any)
	if len(results) != 2 {
		t.Fatalf("results = %v", res["results"])
	}
	first := results[0].(map[string]any)
	if first["title"] != "Result 1-1" || first["url"] != "https://example.com/1/1" || first["display_url"] != "example.com/1/1" {
		t.Errorf("first = %v", first)
	}
	if first["published_at"] != "2026-12-01T00:00:00Z" || first["position"] != float64(1) {
		t.Errorf("first = %v", first)
	}
	if content := first["content"].(map[string]any); content["text"] != "page 1 result 1 text" {
		t.Errorf("content = %v", content)
	}
	if citation := first["citation"].(map[string]any); citation["provider"] != "searxng" || citation["rank"] != float64(1) {
		t.Errorf("citation = %v", citation)
	}
}

// SearXNG answers ~10 results per page, so a limit above one page must page.
func TestSearxngSearch_PaginatesToLimit(t *testing.T) {
	stub := newSearxngStub(t, 10, http.StatusOK, "")
	h := newSearxngHandler(t, stub, true)
	rec, err := runSearxng(t, h, `{"query":"x","max_results":25}`)
	if err != nil {
		t.Fatalf("search error: %v", err)
	}
	seen := stub.requests()
	if len(seen) != 3 {
		t.Fatalf("upstream calls = %d, want 3 pages", len(seen))
	}
	for i, r := range seen {
		if r.URL.Query().Get("pageno") != fmt.Sprint(i+1) {
			t.Errorf("page %d requested pageno=%s", i+1, r.URL.Query().Get("pageno"))
		}
	}
	var res map[string]any
	_ = json.Unmarshal(rec.Body.Bytes(), &res)
	results, _ := res["results"].([]any)
	if len(results) != 25 {
		t.Errorf("results = %d, want 25", len(results))
	}
}

func TestSearxngSearch_NewsCategory(t *testing.T) {
	stub := newSearxngStub(t, 1, http.StatusOK, "")
	h := newSearxngHandler(t, stub, true)
	if _, err := runSearxng(t, h, `{"query":"x","category":"news"}`); err != nil {
		t.Fatalf("search error: %v", err)
	}
	if got := stub.requests()[0].URL.Query().Get("categories"); got != "news" {
		t.Errorf("categories = %q, want news", got)
	}
}

// Without a running instance the lane fails with a 502 that names the base
// it tried and what to do, not a bare dial error.
func TestSearxngSearch_InstanceDown(t *testing.T) {
	ln, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatalf("listen: %v", err)
	}
	dead := "http://" + ln.Addr().String() + "/search"
	_ = ln.Close()
	t.Setenv("ZROUTERX_SEARXNG_URL", dead)
	stub := newSearxngStub(t, 1, http.StatusOK, "")
	h := newSearxngHandler(t, stub, false)
	_, err = runSearxng(t, h, `{"query":"x"}`)
	if err == nil {
		t.Fatal("expected an error for a dead instance")
	}
	if !strings.Contains(err.Error(), "SearXNG instance unreachable") || !strings.Contains(err.Error(), dead) || !strings.Contains(err.Error(), "SEARXNG_URL") {
		t.Errorf("err = %v, want the instance base and the SEARXNG_URL hint", err)
	}
	if _, status := searchErrorParts(err); status != http.StatusBadGateway {
		t.Errorf("status = %d, want 502", status)
	}
	if len(stub.requests()) != 0 {
		t.Error("the stub must not have been called")
	}
}

// A retryable failure on a real connection rotates exactly once: the
// account is excluded, the next lookup finds nothing, and the error is
// returned instead of looping.
func TestSearxngSearch_RetryableFailureRotatesOnce(t *testing.T) {
	stub := newSearxngStub(t, 1, http.StatusInternalServerError, "boom")
	h := newSearxngHandler(t, stub, true)
	_, err := runSearxng(t, h, `{"query":"x"}`)
	if err == nil || !strings.Contains(err.Error(), "boom") {
		t.Fatalf("err = %v, want the upstream message", err)
	}
	if got := len(stub.requests()); got != 1 {
		t.Errorf("upstream calls = %d, want 1 (no retry loop)", got)
	}
}

// An upstream error keeps its status and message.
func TestSearxngSearch_UpstreamErrorKeepsStatus(t *testing.T) {
	stub := newSearxngStub(t, 1, http.StatusTooManyRequests, "slow down")
	h := newSearxngHandler(t, stub, true)
	_, err := runSearxng(t, h, `{"query":"x"}`)
	if err == nil || !strings.Contains(err.Error(), "slow down") {
		t.Fatalf("err = %v, want the upstream message", err)
	}
	if _, status := searchErrorParts(err); status != http.StatusTooManyRequests {
		t.Errorf("status = %d, want 429", status)
	}
}

func TestSearxng_MissingQueryIsRefused(t *testing.T) {
	stub := newSearxngStub(t, 1, http.StatusOK, "")
	h := newSearxngHandler(t, stub, true)
	if _, err := runSearxng(t, h, `{"query":"   "}`); err == nil {
		t.Fatal("expected an error for an empty query")
	}
	if len(stub.requests()) != 0 {
		t.Errorf("upstream calls = %d, want 0", len(stub.requests()))
	}
}

func TestSearxng_EndpointAndProviderMatchers(t *testing.T) {
	if !searxngEndpoint("/v1/search") || searxngEndpoint("/v1/web/fetch") || searxngEndpoint("/v1/images/generations") {
		t.Error("searxngEndpoint lanes wrong")
	}
	if !isSearxngProvider("searxng") || isSearxngProvider("keenable") {
		t.Error("isSearxngProvider wrong")
	}
	u, err := url.Parse(searxngDefaultSearchURL)
	if err != nil || u.Host != "127.0.0.1:8888" {
		t.Errorf("default search URL = %q", searxngDefaultSearchURL)
	}
}

// HandleSearch with model "searxng/search" and no connection must reach the
// keyless path (via SEARXNG_URL) instead of answering "no connection".
func TestHandleSearch_SearxngWorksWithoutConnection(t *testing.T) {
	stub := newSearxngStub(t, 1, http.StatusOK, "")
	t.Setenv("ZROUTERX_SEARXNG_URL", stub.server.URL+"/search")
	h := newSearxngHandler(t, stub, false)
	body := `{"model":"searxng/search","query":"hello","max_results":1}`
	req := httptest.NewRequest(http.MethodPost, "/v1/search", strings.NewReader(body))
	req.Header.Set("Content-Type", "application/json")
	rec := httptest.NewRecorder()
	h.HandleSearch(rec, req)
	if rec.Code != http.StatusOK {
		t.Fatalf("status %d: %s", rec.Code, rec.Body.String())
	}
	if len(stub.requests()) != 1 {
		t.Fatalf("upstream calls = %d, want 1", len(stub.requests()))
	}
	var res map[string]any
	_ = json.Unmarshal(rec.Body.Bytes(), &res)
	if res["provider"] != "searxng" {
		t.Errorf("response = %v", res)
	}
}
