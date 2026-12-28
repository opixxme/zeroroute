// 9RouterX — source port and modifications by https://github.com/yanstd888/ — https://t.me/aiclub_id
// ZRouterX — fork of 9RouterX by yanstd888 (https://github.com/yanstd888/9routerx), maintained by zaiyin (https://github.com/zaiyin/zrouterx)
package media

import (
	json "encoding/json/v2"
	"io"
	"net"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync"
	"testing"

	"zrouterx/proxy/internal/db"
	"zrouterx/proxy/internal/handlers/chat"
	"zrouterx/proxy/internal/providers"
)

// freepiEnvelopeText renders an MCP answer envelope carrying one text block.
func freepiEnvelopeText(text string) string {
	raw, _ := json.Marshal(map[string]any{
		"jsonrpc": "2.0",
		"id":      1,
		"result": map[string]any{
			"content": []map[string]any{{"type": "text", "text": text}},
		},
	})
	return string(raw)
}

const freepiSampleList = "1. ZRouterX release\nhttps://example.com/release\nZRouterX 1.5.83 ships search lanes.\n2. Second hit\nhttps://example.com/second\nAnother snippet here."

// freepiStub is a fake FreePI MCP endpoint: it answers POST with the
// configured envelope and records every request (with its raw body) it saw.
type freepiStub struct {
	server *httptest.Server
	mu     sync.Mutex
	seen   []*http.Request
	bodies []string
	status int
	body   string
}

func newFreepiStub(t *testing.T, status int, body string) *freepiStub {
	t.Helper()
	stub := &freepiStub{status: status, body: body}
	stub.server = httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		raw, _ := io.ReadAll(r.Body)
		stub.mu.Lock()
		stub.seen = append(stub.seen, r)
		stub.bodies = append(stub.bodies, string(raw))
		stub.mu.Unlock()
		w.Header().Set("Content-Type", "application/json")
		w.WriteHeader(stub.status)
		_, _ = w.Write([]byte(stub.body))
	}))
	t.Cleanup(stub.server.Close)
	return stub
}

func (s *freepiStub) requests() []*http.Request {
	s.mu.Lock()
	defer s.mu.Unlock()
	return append([]*http.Request(nil), s.seen...)
}

func (s *freepiStub) requestBodies() []string {
	s.mu.Lock()
	defer s.mu.Unlock()
	return append([]string(nil), s.bodies...)
}

// newFreepiHandler builds a media handler whose FreePI calls land on stub.
// With withConn a connection carrying the stub host is stored; without one
// the keyless path is used (via ZROUTERX_FREEPI_SEARCH_URL in the tests
// that need it).
func newFreepiHandler(t *testing.T, stub *freepiStub, withConn bool) *MediaHandler {
	t.Helper()
	database, cleanup := setupMultimodalTestDB(t)
	t.Cleanup(cleanup)
	repo := db.NewRepo(database)
	if withConn {
		data, _ := json.Marshal(map[string]any{"baseUrl": stub.server.URL})
		if _, err := database.Exec(`INSERT INTO providerConnections (id, provider, authType, name, priority, isActive, data, createdAt, updatedAt) VALUES
			('conn-fpsearch-1', 'fpsearch', 'apikey', 'FreePI Search', 1, 1, ?, '2026-11-27T00:00:00Z', '2026-11-27T00:00:00Z')`, string(data)); err != nil {
			t.Fatalf("seed connection: %v", err)
		}
	}
	chatH := chat.NewChatHandler(repo, nil)
	return NewMediaHandler(repo, nil, chatH)
}

func runFreepiSearch(t *testing.T, h *MediaHandler, body string) (*httptest.ResponseRecorder, error) {
	t.Helper()
	req := httptest.NewRequest(http.MethodPost, "/v1/search", strings.NewReader(body))
	req.Header.Set("Content-Type", "application/json")
	rec := httptest.NewRecorder()
	err := h.handleFreepiSearch(rec, req, []byte(body), "/v1/search", &chat.ModelInfo{Provider: "fpsearch", Model: "search"})
	return rec, err
}

func TestFreepiNormalizeBase(t *testing.T) {
	tests := []struct {
		in   string
		want string
	}{
		{"https://api.freepi.ai/mcp/web", "https://api.freepi.ai/mcp/web"},
		{"https://api.freepi.ai/mcp/web/", "https://api.freepi.ai/mcp/web"},
		{"https://api.freepi.ai", "https://api.freepi.ai/mcp/web"},
		{"https://api.freepi.ai/", "https://api.freepi.ai/mcp/web"},
		{"https://api.freepi.ai/mcp", "https://api.freepi.ai/mcp/web"},
		{"https://api.freepi.ai/v1/chat/completions", "https://api.freepi.ai/mcp/web"},
		{"http://127.0.0.1:8080/mcp/web", "http://127.0.0.1:8080/mcp/web"},
		{"", ""},
		{"not-a-url", ""},
		{"ftp://example.com/mcp/web", ""},
	}
	for _, tt := range tests {
		if got := freepiNormalizeBase(tt.in); got != tt.want {
			t.Errorf("freepiNormalizeBase(%q) = %q, want %q", tt.in, got, tt.want)
		}
	}
}

func TestFreepiSearchBase_Precedence(t *testing.T) {
	cfg := providers.KnownProviders["fpsearch"]
	if cfg.SearchURL != freepiDefaultSearchURL {
		t.Fatalf("registry SearchURL = %q, want %q", cfg.SearchURL, freepiDefaultSearchURL)
	}
	connData := &chat.ConnectionData{BaseURL: "https://search.example.com"}
	if got := freepiSearchBase(connData, &cfg); got != "https://search.example.com/mcp/web" {
		t.Errorf("connection host = %q, want the connection host with /mcp/web", got)
	}
	t.Setenv("ZROUTERX_FREEPI_SEARCH_URL", "https://env.example.com/mcp/web")
	if got := freepiSearchBase(nil, &cfg); got != "https://env.example.com/mcp/web" {
		t.Errorf("env host = %q, want the env host", got)
	}
	t.Setenv("ZROUTERX_FREEPI_SEARCH_URL", "")
	t.Setenv("FREEPI_SEARCH_URL", "https://legacy.example.com/mcp/web")
	if got := freepiSearchBase(nil, &cfg); got != "https://legacy.example.com/mcp/web" {
		t.Errorf("legacy env host = %q, want the env host", got)
	}
	t.Setenv("FREEPI_SEARCH_URL", "")
	if got := freepiSearchBase(nil, &cfg); got != freepiDefaultSearchURL {
		t.Errorf("default = %q, want %q", got, freepiDefaultSearchURL)
	}
	if got := freepiSearchBase(nil, nil); got != freepiDefaultSearchURL {
		t.Errorf("nil config = %q, want %q", got, freepiDefaultSearchURL)
	}
}

func TestBuildFreepiSearchBody(t *testing.T) {
	raw, err := buildFreepiSearchBody("hello world", 50)
	if err != nil {
		t.Fatalf("build: %v", err)
	}
	var got map[string]any
	if err := json.Unmarshal(raw, &got); err != nil {
		t.Fatalf("decode: %v", err)
	}
	if got["jsonrpc"] != "2.0" || got["id"] != float64(1) || got["method"] != "tools/call" {
		t.Errorf("envelope = %v, want JSON-RPC 2.0 id 1 tools/call", got)
	}
	params, _ := got["params"].(map[string]any)
	if params["name"] != "web_search" {
		t.Errorf("params.name = %v, want web_search", params["name"])
	}
	args, _ := params["arguments"].(map[string]any)
	if args["query"] != "hello world" || args["max_results"] != float64(20) {
		t.Errorf("arguments = %v, want query + max_results clamped to 20", args)
	}
	raw, _ = buildFreepiSearchBody("q", 0)
	_ = json.Unmarshal(raw, &got)
	args, _ = got["params"].(map[string]any)["arguments"].(map[string]any)
	if args["max_results"] != float64(defaultSearchMaxResults) {
		t.Errorf("default max_results = %v, want %d", args["max_results"], defaultSearchMaxResults)
	}
}

func TestNormalizeFreepiSearchText(t *testing.T) {
	tests := []struct {
		name string
		text string
		want []freepiSearchResult
	}{
		{
			name: "numbered list with URL on second line",
			text: freepiSampleList,
			want: []freepiSearchResult{
				{Title: "ZRouterX release", URL: "https://example.com/release", Snippet: "ZRouterX 1.5.83 ships search lanes."},
				{Title: "Second hit", URL: "https://example.com/second", Snippet: "Another snippet here."},
			},
		},
		{
			name: "Note preamble is stripped",
			text: "Note: Results may be stale.\nCheck the sources below.\n\n" + freepiSampleList,
			want: []freepiSearchResult{
				{Title: "ZRouterX release", URL: "https://example.com/release", Snippet: "ZRouterX 1.5.83 ships search lanes."},
				{Title: "Second hit", URL: "https://example.com/second", Snippet: "Another snippet here."},
			},
		},
		{
			name: "URL inline in the snippet line",
			text: "1. Inline URL hit\nSee https://example.com/inline for details and more text.",
			want: []freepiSearchResult{
				{Title: "Inline URL hit", URL: "https://example.com/inline", Snippet: "See for details and more text."},
			},
		},
		{
			name: "block without URL is kept when it has a title",
			text: "1. Title only hit\nJust a snippet, no link here.",
			want: []freepiSearchResult{
				{Title: "Title only hit", URL: "", Snippet: "Just a snippet, no link here."},
			},
		},
		{
			name: "multi-digit numbers split blocks",
			text: "9. Ninth\nhttps://example.com/9\nNine.\n10. Tenth\nhttps://example.com/10\nTen.",
			want: []freepiSearchResult{
				{Title: "Ninth", URL: "https://example.com/9", Snippet: "Nine."},
				{Title: "Tenth", URL: "https://example.com/10", Snippet: "Ten."},
			},
		},
		{
			name: "empty text gives no results",
			text: "",
			want: []freepiSearchResult{},
		},
		{
			name: "block with neither title nor URL is dropped",
			text: "1. \n",
			want: []freepiSearchResult{},
		},
		{
			name: "whitespace collapses in snippet",
			text: "1. Spaced\nhttps://example.com/s\nline one\n   line   two  ",
			want: []freepiSearchResult{
				{Title: "Spaced", URL: "https://example.com/s", Snippet: "line one line two"},
			},
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			got := normalizeFreepiSearchText(tt.text)
			if len(got) != len(tt.want) {
				t.Fatalf("results = %+v, want %+v", got, tt.want)
			}
			for i := range tt.want {
				if got[i] != tt.want[i] {
					t.Errorf("result %d = %+v, want %+v", i, got[i], tt.want[i])
				}
			}
		})
	}
}

func TestFreepiDecodeEnvelope(t *testing.T) {
	t.Run("plain JSON envelope", func(t *testing.T) {
		env, err := freepiDecodeEnvelope([]byte(freepiEnvelopeText(freepiSampleList)))
		if err != nil {
			t.Fatalf("decode: %v", err)
		}
		if got := normalizeFreepiSearchText(env.Result.Content[0].Text); len(got) != 2 {
			t.Fatalf("results = %d, want 2", len(got))
		}
	})
	t.Run("first text block wins", func(t *testing.T) {
		raw, _ := json.Marshal(map[string]any{
			"result": map[string]any{"content": []map[string]any{
				{"type": "resource", "text": "not this"},
				{"type": "text", "text": freepiSampleList},
			}},
		})
		env, err := freepiDecodeEnvelope(raw)
		if err != nil {
			t.Fatalf("decode: %v", err)
		}
		text := ""
		for _, c := range env.Result.Content {
			if c.Type == "text" {
				text = c.Text
				break
			}
		}
		if text != freepiSampleList {
			t.Errorf("text block = %q", text)
		}
	})
	t.Run("MCP error envelope survives decoding", func(t *testing.T) {
		env, err := freepiDecodeEnvelope([]byte(`{"jsonrpc":"2.0","id":1,"error":{"code":-32603,"message":"internal boom"}}`))
		if err != nil {
			t.Fatalf("decode: %v", err)
		}
		if env.Error == nil || env.Error.Code != -32603 || env.Error.Message != "internal boom" {
			t.Errorf("error envelope = %+v", env.Error)
		}
	})
	t.Run("SSE-wrapped envelope", func(t *testing.T) {
		sse := "event: message\ndata: " + freepiEnvelopeText(freepiSampleList) + "\n\n"
		env, err := freepiDecodeEnvelope([]byte(sse))
		if err != nil {
			t.Fatalf("decode: %v", err)
		}
		if env.Result == nil || len(env.Result.Content) != 1 {
			t.Fatalf("envelope = %+v", env)
		}
	})
	t.Run("garbage is a retryable decode error", func(t *testing.T) {
		if _, err := freepiDecodeEnvelope([]byte("this is not json")); err == nil || !err.Retryable {
			t.Fatalf("err = %v, want a retryable decode error", err)
		}
	})
	t.Run("empty envelope gives no results, not an error", func(t *testing.T) {
		env, err := freepiDecodeEnvelope([]byte(`{"jsonrpc":"2.0","id":1,"result":{"content":[]}}`))
		if err != nil {
			t.Fatalf("decode: %v", err)
		}
		if got := normalizeFreepiSearchText(""); len(got) != 0 {
			t.Fatalf("results = %d, want 0", len(got))
		}
		_ = env
	})
}

// A stored connection's host is dialled with the exact JSON-RPC body and
// headers the reference caller sends, and the answer is mapped onto the
// gateway's search shape.
func TestFreepiSearch_MapsRequestAndResponse(t *testing.T) {
	stub := newFreepiStub(t, http.StatusOK, freepiEnvelopeText(freepiSampleList))
	h := newFreepiHandler(t, stub, true)
	rec, err := runFreepiSearch(t, h, `{"query":"  zrouterx   release ","max_results":2}`)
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
	if got.Method != http.MethodPost {
		t.Errorf("method = %s, want POST", got.Method)
	}
	if got.URL.Path != "/mcp/web" {
		t.Errorf("path = %s, want /mcp/web", got.URL.Path)
	}
	if ct := got.Header.Get("Content-Type"); ct != "application/json" {
		t.Errorf("Content-Type = %q, want application/json", ct)
	}
	if accept := got.Header.Get("Accept"); accept != "application/json, text/event-stream" {
		t.Errorf("Accept = %q, want application/json, text/event-stream", accept)
	}
	if auth := got.Header.Get("Authorization"); auth != "" {
		t.Errorf("Authorization = %q, want no auth header at all", auth)
	}
	bodies := stub.requestBodies()
	var rpc map[string]any
	if err := json.Unmarshal([]byte(bodies[0]), &rpc); err != nil {
		t.Fatalf("decode request body: %v", err)
	}
	if rpc["jsonrpc"] != "2.0" || rpc["method"] != "tools/call" {
		t.Errorf("rpc = %v, want JSON-RPC tools/call", rpc)
	}
	params, _ := rpc["params"].(map[string]any)
	args, _ := params["arguments"].(map[string]any)
	if params["name"] != "web_search" || args["query"] != "zrouterx release" || args["max_results"] != float64(2) {
		t.Errorf("params = %v, want web_search with the normalised query and max_results 2", params)
	}

	var res map[string]any
	if err := json.Unmarshal(rec.Body.Bytes(), &res); err != nil {
		t.Fatalf("decode: %v", err)
	}
	if res["provider"] != "fpsearch" || res["query"] != "zrouterx release" {
		t.Errorf("response = %v", res)
	}
	results, _ := res["results"].([]any)
	if len(results) != 2 {
		t.Fatalf("results = %v", res["results"])
	}
	first := results[0].(map[string]any)
	if first["title"] != "ZRouterX release" || first["url"] != "https://example.com/release" || first["display_url"] != "example.com/release" {
		t.Errorf("first = %v", first)
	}
	if first["snippet"] != "ZRouterX 1.5.83 ships search lanes." || first["position"] != float64(1) {
		t.Errorf("first = %v", first)
	}
	if content := first["content"].(map[string]any); content["text"] != "ZRouterX 1.5.83 ships search lanes." {
		t.Errorf("content = %v", content)
	}
	if citation := first["citation"].(map[string]any); citation["provider"] != "fpsearch" || citation["rank"] != float64(1) {
		t.Errorf("citation = %v", citation)
	}
}

// max_results above the registry cap is clamped to 20 on the wire.
func TestFreepiSearch_MaxResultsClamped(t *testing.T) {
	stub := newFreepiStub(t, http.StatusOK, freepiEnvelopeText(freepiSampleList))
	h := newFreepiHandler(t, stub, true)
	if _, err := runFreepiSearch(t, h, `{"query":"x","max_results":50}`); err != nil {
		t.Fatalf("search error: %v", err)
	}
	var rpc map[string]any
	_ = json.Unmarshal([]byte(stub.requestBodies()[0]), &rpc)
	args, _ := rpc["params"].(map[string]any)["arguments"].(map[string]any)
	if args["max_results"] != float64(freepiMaxSearchResults) {
		t.Errorf("max_results = %v, want %d", args["max_results"], freepiMaxSearchResults)
	}
}

// An upstream error keeps its status and message.
func TestFreepiSearch_UpstreamErrorKeepsStatus(t *testing.T) {
	stub := newFreepiStub(t, http.StatusTooManyRequests, "slow down")
	h := newFreepiHandler(t, stub, true)
	_, err := runFreepiSearch(t, h, `{"query":"x"}`)
	if err == nil || !strings.Contains(err.Error(), "slow down") {
		t.Fatalf("err = %v, want the upstream message", err)
	}
	if _, status := searchErrorParts(err); status != http.StatusTooManyRequests {
		t.Errorf("status = %d, want 429", status)
	}
}

// An MCP error envelope surfaces as a 502 naming the MCP error.
func TestFreepiSearch_MCPErrorEnvelope(t *testing.T) {
	stub := newFreepiStub(t, http.StatusOK, `{"jsonrpc":"2.0","id":1,"error":{"code":-32603,"message":"tool blew up"}}`)
	h := newFreepiHandler(t, stub, true)
	_, err := runFreepiSearch(t, h, `{"query":"x"}`)
	if err == nil || !strings.Contains(err.Error(), "tool blew up") {
		t.Fatalf("err = %v, want the MCP message", err)
	}
	if _, status := searchErrorParts(err); status != http.StatusBadGateway {
		t.Errorf("status = %d, want 502", status)
	}
}

// An empty MCP text list answers 200 with zero results, not an error.
func TestFreepiSearch_EmptyResults(t *testing.T) {
	stub := newFreepiStub(t, http.StatusOK, freepiEnvelopeText(""))
	h := newFreepiHandler(t, stub, true)
	rec, err := runFreepiSearch(t, h, `{"query":"x"}`)
	if err != nil {
		t.Fatalf("search error: %v", err)
	}
	var res map[string]any
	_ = json.Unmarshal(rec.Body.Bytes(), &res)
	results, _ := res["results"].([]any)
	if len(results) != 0 {
		t.Errorf("results = %d, want 0", len(results))
	}
}

// Without a reachable endpoint the lane fails with a 502 that names the
// base it tried and what to do, not a bare dial error.
func TestFreepiSearch_EndpointDown(t *testing.T) {
	ln, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatalf("listen: %v", err)
	}
	dead := "http://" + ln.Addr().String() + "/mcp/web"
	_ = ln.Close()
	t.Setenv("ZROUTERX_FREEPI_SEARCH_URL", dead)
	stub := newFreepiStub(t, http.StatusOK, "")
	h := newFreepiHandler(t, stub, false)
	_, err = runFreepiSearch(t, h, `{"query":"x"}`)
	if err == nil {
		t.Fatal("expected an error for a dead endpoint")
	}
	if !strings.Contains(err.Error(), "FreePI search endpoint unreachable") || !strings.Contains(err.Error(), dead) || !strings.Contains(err.Error(), "ZEROROUTE_FREEPI_SEARCH_URL") {
		t.Errorf("err = %v, want the endpoint base and the env hint", err)
	}
	if _, status := searchErrorParts(err); status != http.StatusBadGateway {
		t.Errorf("status = %d, want 502", status)
	}
	if len(stub.requests()) != 0 {
		t.Error("the stub must not have been called")
	}
}

// A retryable failure with no stored connection is tried exactly once: the
// virtual "noauth" connection must not spin the rotation loop.
func TestFreepiSearch_KeylessFailureTriedOnce(t *testing.T) {
	stub := newFreepiStub(t, http.StatusInternalServerError, "boom")
	h := newFreepiHandler(t, stub, false)
	t.Setenv("ZROUTERX_FREEPI_SEARCH_URL", stub.server.URL+"/mcp/web")
	_, err := runFreepiSearch(t, h, `{"query":"x"}`)
	if err == nil || !strings.Contains(err.Error(), "boom") {
		t.Fatalf("err = %v, want the upstream message", err)
	}
	if got := len(stub.requests()); got != 1 {
		t.Errorf("upstream calls = %d, want 1 (no retry loop)", got)
	}
}

func TestFreepiSearch_MissingQueryIsRefused(t *testing.T) {
	stub := newFreepiStub(t, http.StatusOK, freepiEnvelopeText(freepiSampleList))
	h := newFreepiHandler(t, stub, true)
	if _, err := runFreepiSearch(t, h, `{"query":"   "}`); err == nil {
		t.Fatal("expected an error for an empty query")
	}
	if len(stub.requests()) != 0 {
		t.Errorf("upstream calls = %d, want 0", len(stub.requests()))
	}
}

func TestFreepiSearch_EndpointAndProviderMatchers(t *testing.T) {
	if !freepiSearchEndpoint("/v1/search") || freepiSearchEndpoint("/v1/web/fetch") || freepiSearchEndpoint("/v1/images/generations") {
		t.Error("freepiSearchEndpoint lanes wrong")
	}
	if !isFreepiSearchProvider("fpsearch") || !isFreepiSearchProvider("freepi-search") || !isFreepiSearchProvider("fp-search") || isFreepiSearchProvider("searxng") {
		t.Error("isFreepiSearchProvider wrong")
	}
}

// HandleSearch with model "fpsearch/search" and no connection must reach the
// keyless path (via ZROUTERX_FREEPI_SEARCH_URL) instead of answering "no
// connection".
func TestHandleSearch_FreepiWorksWithoutConnection(t *testing.T) {
	stub := newFreepiStub(t, http.StatusOK, freepiEnvelopeText(freepiSampleList))
	t.Setenv("ZROUTERX_FREEPI_SEARCH_URL", stub.server.URL+"/mcp/web")
	h := newFreepiHandler(t, stub, false)
	body := `{"model":"fpsearch/search","query":"hello","max_results":1}`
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
	if res["provider"] != "fpsearch" {
		t.Errorf("response = %v", res)
	}
}
