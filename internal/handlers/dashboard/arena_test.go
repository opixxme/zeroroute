// 9RouterX — this file is part of a port maintained by https://github.com/yanstd888/ — https://t.me/aiclub_id
// ZRouterX — fork of 9RouterX by yanstd888 (https://github.com/yanstd888/9routerx), maintained by zaiyin (https://github.com/zaiyin/zrouterx)
package dashboard

import (
	"bytes"
	json "encoding/json/v2"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync"
	"testing"

	"github.com/go-chi/chi/v5"

	"zrouterx/proxy/internal/db"
)

// arenaFixture boots a handler with one active API-key connection pointing at
// the local upstream, so the arena's dial stays inside the process.
func arenaFixture(t *testing.T, upstream http.HandlerFunc) (*DashboardHandler, chi.Router, func()) {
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
	upstreamSrv := httptest.NewServer(upstream)
	h := NewDashboardHandler(repo)
	router := chi.NewRouter()
	RegisterRoutes(router, h)

	if err := repo.CreateProviderConnectionFull("conn-arena", "openai-compatible-arena", "compatible", "arena", nil,
		`{"apiKey":"sk-arena","providerSpecificData":{"baseUrl":"`+upstreamSrv.URL+`"}}`); err != nil {
		t.Fatalf("create connection: %v", err)
	}
	return h, router, func() {
		upstreamSrv.Close()
		cleanup()
	}
}

func arenaCall(t *testing.T, router chi.Router, body map[string]any) map[string]any {
	payload, _ := json.Marshal(body)
	req := httptest.NewRequest(http.MethodPost, "/api/arena/run", bytes.NewReader(payload))
	rec := httptest.NewRecorder()
	router.ServeHTTP(rec, req)
	if rec.Code != http.StatusOK {
		t.Fatalf("arena: %d %s", rec.Code, rec.Body.String())
	}
	var res map[string]any
	_ = json.Unmarshal(rec.Body.Bytes(), &res)
	return res
}

// The happy path: the member dials the connection's base URL, the completion
// text lands in the result, and the latency is recorded.
func TestArenaRunDialsMember(t *testing.T) {
	h, router, cleanup := arenaFixture(t, func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path != "/v1/chat/completions" && r.URL.Path != "/chat/completions" {
			t.Errorf("unexpected path %s", r.URL.Path)
		}
		if r.Header.Get("Authorization") != "Bearer sk-arena" {
			t.Errorf("authorization %q", r.Header.Get("Authorization"))
		}
		_, _ = w.Write([]byte(`{"choices":[{"message":{"content":"arena says hi"}}],"usage":{"total_tokens":42}}`))
	})
	defer cleanup()

	res := arenaCall(t, router, map[string]any{
		"prompt":  "say hi",
		"members": []string{"openai-compatible-arena/arena-model"},
	})
	results := res["results"].([]any)
	if len(results) != 1 {
		t.Fatalf("results = %d", len(results))
	}
	first := results[0].(map[string]any)
	if first["content"] != "arena says hi" {
		t.Errorf("content = %v", first["content"])
	}
	if first["tokens"].(float64) != 42 {
		t.Errorf("tokens = %v", first["tokens"])
	}
	if first["error"] != nil || first["skipped"] != nil {
		t.Errorf("unexpected failure: %v / %v", first["error"], first["skipped"])
	}
	_ = h
}

// OAuth and web-cookie members are skipped with the reason, not dialed with
// a credential shape they do not take.
func TestArenaRunSkipsNonAPIKeyMembers(t *testing.T) {
	dialed := 0
	h, router, cleanup := arenaFixture(t, func(w http.ResponseWriter, r *http.Request) {
		dialed++
		_, _ = w.Write([]byte(`{"choices":[{"message":{"content":"x"}}]}`))
	})
	defer cleanup()
	_ = h

	// A cookie-auth provider the arena knows: grok-web is CategoryWebCookie,
	// so the member resolves to a connection the arena must skip. The
	// connection does not exist, so the answer is the no-connection skip.
	res := arenaCall(t, router, map[string]any{
		"prompt":  "hi",
		"members": []string{"grok-web/grok-4", "openai-compatible-arena/missing-conn"},
	})
	results := res["results"].([]any)
	if len(results) != 2 {
		t.Fatalf("results = %d", len(results))
	}
	skipped := results[0].(map[string]any)["skipped"]
	if skipped == nil || skipped == "" {
		t.Errorf("web-cookie member was not skipped: %v", results[0])
	}
	// The compatible member resolves to the fixture connection and dials; the
	// cookie member must not.
	if dialed != 1 {
		t.Errorf("the arena dialed %d members, want exactly the API-key one", dialed)
	}
}

// Multi-segment model IDs split on the FIRST slash, like the chat path,
// and provider aliases resolve before the connection lookup. Before the
// fix, "openrouter/liquid/lfm-3-1.7b:free" looked up provider
// "openrouter/liquid" — which never exists — and was skipped even though an
// active openrouter connection was there; "ag/..." never matched the
// "antigravity" rows at all.
func TestArenaRunResolvesMultiSegmentMembers(t *testing.T) {
	type dial struct {
		model string
		auth  string
	}
	var (
		mu    sync.Mutex
		dials []dial
	)
	h, router, cleanup := arenaFixture(t, func(w http.ResponseWriter, r *http.Request) {
		body, _ := io.ReadAll(r.Body)
		var payload struct {
			Model string `json:"model"`
		}
		_ = json.Unmarshal(body, &payload)
		mu.Lock()
		dials = append(dials, dial{model: payload.Model, auth: r.Header.Get("Authorization")})
		mu.Unlock()
		_, _ = w.Write([]byte(`{"choices":[{"message":{"content":"ok"}}],"usage":{"total_tokens":7}}`))
	})
	defer cleanup()

	// Point the extra connections at the same fake upstream the fixture
	// seeded for conn-arena.
	seeded, err := h.Repo.GetProviderConnectionByID("conn-arena")
	if err != nil {
		t.Fatalf("seeded connection: %v", err)
	}
	raw, _ := decodeConnectionData(seeded.Data)
	upstreamURL := psdStr(parseConnectionProbeData(raw).ProviderSpecificData, "baseUrl")
	if upstreamURL == "" {
		t.Fatal("seeded connection carries no baseUrl")
	}
	connData := func(credField, cred string) string {
		payload, _ := json.Marshal(map[string]any{
			credField:              cred,
			"providerSpecificData": map[string]any{"baseUrl": upstreamURL},
		})
		return string(payload)
	}
	if err := h.Repo.CreateProviderConnectionFull("conn-openrouter", "openrouter", "apikey", "or", nil, connData("apiKey", "sk-openrouter")); err != nil {
		t.Fatalf("create openrouter connection: %v", err)
	}
	if err := h.Repo.CreateProviderConnectionFull("conn-ag", "antigravity", "oauth", "ag", nil, connData("accessToken", "ya29-test")); err != nil {
		t.Fatalf("create antigravity connection: %v", err)
	}

	res := arenaCall(t, router, map[string]any{
		"prompt": "hi",
		"members": []string{
			"openrouter/liquid/lfm-3-1.7b:free",
			"openrouter/openrouter/free",
			"ag/gemini-2.5-flash-thinking",
			"crowllm/caw/glm-5.3-flash-thinking:free",
			"xingchiapi/gpt-6.1-sol",
			"river/moonshotai/Kimi-K3.1-Pro",
		},
	})
	results := res["results"].([]any)
	if len(results) != 6 {
		t.Fatalf("results = %d", len(results))
	}
	skipped := func(i int) string {
		if s, ok := results[i].(map[string]any)["skipped"]; ok && s != nil {
			return s.(string)
		}
		return ""
	}
	if got := skipped(0); got != "" {
		t.Errorf("openrouter/liquid member skipped: %q", got)
	}
	if got := results[0].(map[string]any)["model"]; got != "liquid/lfm-3-1.7b:free" {
		t.Errorf("openrouter/liquid model = %v, want liquid/lfm-3-1.7b:free", got)
	}
	if got := skipped(1); got != "" {
		t.Errorf("openrouter/openrouter member skipped: %q", got)
	}
	if got := results[1].(map[string]any)["model"]; got != "openrouter/free" {
		t.Errorf("openrouter/openrouter model = %v, want openrouter/free", got)
	}
	// "ag" resolves to "antigravity", whose only connection is OAuth — the
	// arena v1 skips it honestly instead of reporting no connection.
	if got := skipped(2); !strings.Contains(got, "oauth") || !strings.Contains(got, "antigravity") {
		t.Errorf("ag member skipped = %q, want an oauth skip naming antigravity", got)
	}
	// Providers with no connection at all keep the no-connection skip, now
	// naming the real provider instead of a wrongly split prefix.
	if got := skipped(3); got != "no active connection for crowllm" {
		t.Errorf("crowllm member skipped = %q, want no active connection for crowllm", got)
	}
	if got := skipped(4); got != "no active connection for xingchiapi" {
		t.Errorf("xingchiapi member skipped = %q, want no active connection for xingchiapi", got)
	}
	if got := skipped(5); got != "no active connection for river" {
		t.Errorf("river member skipped = %q, want no active connection for river", got)
	}

	// Exactly the two openrouter members were dialed, with the model the
	// provider itself expects (its own vendor/model spelling preserved).
	mu.Lock()
	defer mu.Unlock()
	if len(dials) != 2 {
		t.Fatalf("dialed %d members, want 2: %v", len(dials), dials)
	}
	byModel := map[string]string{}
	for _, d := range dials {
		byModel[d.model] = d.auth
	}
	for _, want := range []string{"liquid/lfm-3-1.7b:free", "openrouter/free"} {
		if got, ok := byModel[want]; !ok || got != "Bearer sk-openrouter" {
			t.Errorf("no dial for model %q with the openrouter key: %v", want, byModel)
		}
	}
}

// arenaChatEndpoint: a base that is already a complete chat endpoint is
// used as-is; only a bare host or a /v1 base gets the path appended.
// Before the fix, dahl's registry base
// (https://inference.dahl.global/v1/chat/completions) was dialed as
// .../v1/chat/completions/v1/chat/completions and answered 404.
func TestArenaChatEndpoint(t *testing.T) {
	cases := []struct {
		base string
		want string
	}{
		{"https://api.example.com", "https://api.example.com/v1/chat/completions"},
		{"https://api.example.com/", "https://api.example.com/v1/chat/completions"},
		{"https://api.example.com/v1", "https://api.example.com/v1/chat/completions"},
		{"https://api.example.com/v1/", "https://api.example.com/v1/chat/completions"},
		{"https://inference.dahl.global/v1/chat/completions", "https://inference.dahl.global/v1/chat/completions"},
		{"https://inference.dahl.global/v1/chat/completions/", "https://inference.dahl.global/v1/chat/completions"},
		{"https://api.atria-asi.ai/v1/chat/completions", "https://api.atria-asi.ai/v1/chat/completions"},
		{"https://api.b.ai/v1/chat/completions", "https://api.b.ai/v1/chat/completions"},
		{"https://api.deepseek.com/chat/completions", "https://api.deepseek.com/chat/completions"},
		{"https://api.deepseek.com/chat/completions/", "https://api.deepseek.com/chat/completions"},
	}
	for _, c := range cases {
		if got := arenaChatEndpoint(c.base); got != c.want {
			t.Errorf("arenaChatEndpoint(%q) = %q, want %q", c.base, got, c.want)
		}
	}
}

// A member whose prefix is a node prefix, not a registry alias, resolves
// through the provider node row — the chat path's resolvePrefixProvider
// fallback. Before the fix, "gonka/..." was skipped with "no active
// connection for gonka" even though the Gonka connections sit under the
// node id; the same applied to river and xingchiapi, whose nodes also
// carry active connections. A prefix with no node and no connection still
// gets the no-connection skip.
func TestArenaRunResolvesNodePrefixes(t *testing.T) {
	var (
		mu    sync.Mutex
		dials []string
	)
	h, router, cleanup := arenaFixture(t, func(w http.ResponseWriter, r *http.Request) {
		body, _ := io.ReadAll(r.Body)
		var payload struct {
			Model string `json:"model"`
		}
		_ = json.Unmarshal(body, &payload)
		mu.Lock()
		dials = append(dials, payload.Model)
		mu.Unlock()
		_, _ = w.Write([]byte(`{"choices":[{"message":{"content":"ok"}}],"usage":{"total_tokens":7}}`))
	})
	defer cleanup()

	// The fixture's upstream URL lives on the seeded connection.
	seeded, err := h.Repo.GetProviderConnectionByID("conn-arena")
	if err != nil {
		t.Fatalf("seeded connection: %v", err)
	}
	raw, _ := decodeConnectionData(seeded.Data)
	upstreamURL := psdStr(parseConnectionProbeData(raw).ProviderSpecificData, "baseUrl")
	if upstreamURL == "" {
		t.Fatal("seeded connection carries no baseUrl")
	}
	connData := func() string {
		payload, _ := json.Marshal(map[string]any{
			"apiKey":               "sk-node",
			"providerSpecificData": map[string]any{"baseUrl": upstreamURL},
		})
		return string(payload)
	}
	seedNode := func(id, name, prefix string) {
		nodeData, _ := json.Marshal(map[string]any{"prefix": prefix, "apiType": "openai-compatible"})
		if _, err := h.Repo.RawDB().Exec(
			`INSERT INTO providerNodes (id, type, name, data, createdAt, updatedAt) VALUES (?, 'openai-compatible', ?, ?, '2026-07-18T00:00:00Z', '2026-07-18T00:00:00Z')`,
			id, name, string(nodeData)); err != nil {
			t.Fatalf("seed node %s: %v", id, err)
		}
	}
	seedNode("openai-compatible-chat-gonka", "Gonka", "gonka")
	seedNode("openai-compatible-chat-river", "River", "river")
	if err := h.Repo.CreateProviderConnectionFull("conn-gonka", "openai-compatible-chat-gonka", "apikey", "gonka", nil, connData()); err != nil {
		t.Fatalf("create gonka connection: %v", err)
	}
	if err := h.Repo.CreateProviderConnectionFull("conn-river", "openai-compatible-chat-river", "apikey", "river", nil, connData()); err != nil {
		t.Fatalf("create river connection: %v", err)
	}

	res := arenaCall(t, router, map[string]any{
		"prompt": "hi",
		"members": []string{
			"gonka/zai-org/GLM-5.3-Flash",
			"river/moonshotai/Kimi-K3.1-Pro",
			"nosuchprovider/some-model",
		},
	})
	results := res["results"].([]any)
	if len(results) != 3 {
		t.Fatalf("results = %d", len(results))
	}
	skipped := func(i int) string {
		if s, ok := results[i].(map[string]any)["skipped"]; ok && s != nil {
			return s.(string)
		}
		return ""
	}
	if got := skipped(0); got != "" {
		t.Errorf("gonka member skipped: %q", got)
	}
	if got := results[0].(map[string]any)["model"]; got != "zai-org/GLM-5.3-Flash" {
		t.Errorf("gonka member model = %v, want zai-org/GLM-5.3-Flash", got)
	}
	if got := skipped(1); got != "" {
		t.Errorf("river member skipped: %q", got)
	}
	if got := skipped(2); got != "no active connection for nosuchprovider" {
		t.Errorf("unknown member skipped = %q, want no active connection for nosuchprovider", got)
	}

	mu.Lock()
	defer mu.Unlock()
	if len(dials) != 2 {
		t.Fatalf("dialed %d members, want 2: %v", len(dials), dials)
	}
	byModel := map[string]bool{}
	for _, m := range dials {
		byModel[m] = true
	}
	for _, want := range []string{"zai-org/GLM-5.3-Flash", "moonshotai/Kimi-K3.1-Pro"} {
		if !byModel[want] {
			t.Errorf("no dial for model %q: %v", want, dials)
		}
	}
}

// Input guards: an empty prompt and an oversized member list are refused
// before any dial.
func TestArenaRunInputGuards(t *testing.T) {
	_, router, cleanup := arenaFixture(t, func(w http.ResponseWriter, r *http.Request) {
		t.Error("the arena dialed despite a refused request")
	})
	defer cleanup()

	payload, _ := json.Marshal(map[string]any{"prompt": "  ", "members": []string{"openai/x"}})
	req := httptest.NewRequest(http.MethodPost, "/api/arena/run", bytes.NewReader(payload))
	rec := httptest.NewRecorder()
	router.ServeHTTP(rec, req)
	if rec.Code != http.StatusBadRequest {
		t.Errorf("empty prompt = %d, want 400", rec.Code)
	}

	payload, _ = json.Marshal(map[string]any{"prompt": "hi", "members": []string{"a/x", "b/x", "c/x", "d/x", "e/x", "f/x", "g/x"}})
	req = httptest.NewRequest(http.MethodPost, "/api/arena/run", bytes.NewReader(payload))
	rec = httptest.NewRecorder()
	router.ServeHTTP(rec, req)
	if rec.Code != http.StatusBadRequest {
		t.Errorf("oversized batch = %d, want 400", rec.Code)
	}
}

// The cache hit-rate block: percentages fold from the counters, and a window
// with no requests reads as zero rather than NaN.
func TestCacheHitRateFolds(t *testing.T) {
	if got := promptCacheHitRate(nil); got != 0 {
		t.Errorf("nil metrics rate = %v", got)
	}
	if got := promptCacheHitRate(&db.PromptCacheMetrics{}); got != 0 {
		t.Errorf("empty window rate = %v", got)
	}
	m := db.PromptCacheMetrics{TotalRequests: 8, RequestsWithCacheControl: 3}
	if got := promptCacheHitRate(&m); got != 37.5 {
		t.Errorf("rate = %v, want 37.5", got)
	}
	if got := semanticHitRate(0, 0); got != 0 {
		t.Errorf("empty semantic rate = %v", got)
	}
	if got := semanticHitRate(2, 6); got != 25 {
		t.Errorf("semantic rate = %v, want 25", got)
	}
}
