// ZRouterX — ported from upstream 9routerX (https://github.com/yanstd888/9routerx)
package chat

import (
	"bytes"
	"context"
	"net/http"
	"net/http/httptest"
	"sync/atomic"
	"testing"
	"time"

	"zrouterx/proxy/internal/handlerutil"
	"zrouterx/proxy/internal/promptcache"
	"zrouterx/proxy/internal/semanticcache"
)

// p1ProbeHarness builds a handler wired to a real upstream through the repo
// (so model resolution succeeds) and arms both cache layers. It returns the
// handler, the upstream hit counter and a cleanup func.
func p1ProbeHarness(t *testing.T) (*ChatHandler, *atomic.Int32, func()) {
	t.Helper()
	var hits atomic.Int32
	upstream := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		hits.Add(1)
		w.Header().Set("Content-Type", "application/json")
		_, _ = w.Write([]byte(`{"id":"resp","choices":[{"message":{"content":"ok"}}],"usage":{"prompt_tokens":1,"completion_tokens":1}}`))
	}))
	t.Cleanup(upstream.Close)

	h, cleanup := setupHandlerForForward(t)
	database := h.Repo.RawDB()
	dropSeededConn(t, database)
	_, _ = database.Exec(`DELETE FROM providerConnections`)
	data := `{"apiKey":"sk-x","baseUrl":"` + upstream.URL + `"}`
	if _, err := database.Exec(`INSERT INTO providerConnections (id, provider, authType, name, priority, isActive, data, createdAt, updatedAt) VALUES ('conn-p1','openai','apikey','p1',1,1,?,'x','y')`, data); err != nil {
		t.Fatalf("seed connection: %v", err)
	}
	h.PromptCache = promptcache.New(100, time.Hour)
	h.SemanticCache = semanticcache.New(semanticcache.Config{Enabled: true, TTL: time.Hour, MaxEntries: 100}, nil)
	return h, &hits, cleanup
}

// TestProbe_SkipsExactPromptCache pins P-1: a model-test probe sends a
// byte-identical body on every run, so without the probe gate the SECOND probe
// of the same model was served from the exact-prompt cache in ~0-1ms and
// reported ok from the cached body. "Test all" then looked superhuman because
// every repeat model was a hit. Two probes must reach the upstream twice.
func TestProbe_SkipsExactPromptCache(t *testing.T) {
	h, hits, cleanup := p1ProbeHarness(t)
	t.Cleanup(cleanup)

	body := []byte(`{"model":"openai/gpt-test","messages":[{"role":"user","content":"hi"}],"stream":false}`)
	probeCtx := handlerutil.WithProbeContext(context.Background())

	rec1 := httptest.NewRecorder()
	req1 := httptest.NewRequest(http.MethodPost, "/v1/chat/completions", bytes.NewReader(body))
	h.HandleChatCompletions(rec1, req1.WithContext(probeCtx))
	if rec1.Header().Get("X-Cache") == "HIT" {
		t.Fatal("first probe was served from cache")
	}
	if hits.Load() != 1 {
		t.Fatalf("first probe reached upstream %d times, want 1", hits.Load())
	}

	// Second identical probe: a cache hit here would report a cached body as a
	// fresh upstream answer and the latency would collapse to ~0.
	rec2 := httptest.NewRecorder()
	req2 := httptest.NewRequest(http.MethodPost, "/v1/chat/completions", bytes.NewReader(body))
	h.HandleChatCompletions(rec2, req2.WithContext(probeCtx))
	if rec2.Header().Get("X-Cache") == "HIT" {
		t.Error("second identical probe was served from the exact-prompt cache (P-1)")
	}
	if hits.Load() != 2 {
		t.Errorf("two probes reached upstream %d times, want 2", hits.Load())
	}
}

// TestNonProbe_StillUsesExactPromptCache pins that the probe gate did not
// regress the real feature: an ordinary (non-probe) request still hits the
// exact-prompt cache on its second run.
func TestNonProbe_StillUsesExactPromptCache(t *testing.T) {
	h, _, cleanup := p1ProbeHarness(t)
	t.Cleanup(cleanup)

	body := []byte(`{"model":"openai/gpt-test","messages":[{"role":"user","content":"hi"}],"stream":false}`)
	req1 := httptest.NewRequest(http.MethodPost, "/v1/chat/completions", bytes.NewReader(body))
	h.HandleChatCompletions(httptest.NewRecorder(), req1)
	req2 := httptest.NewRequest(http.MethodPost, "/v1/chat/completions", bytes.NewReader(body))
	rec2 := httptest.NewRecorder()
	h.HandleChatCompletions(rec2, req2)
	// Either cache layer may serve it — the point is that a NON-probe request
	// still gets a cache HIT, which is the feature the probe gate must not
	// regress. The semantic layer answers first (similarity 1.0 on an identical
	// body); the exact-prompt layer answers when semantic is off.
	if rec2.Header().Get("X-Cache") != "HIT" {
		t.Errorf("non-probe second request missing a cache HIT: %v", rec2.Header())
	}
}
