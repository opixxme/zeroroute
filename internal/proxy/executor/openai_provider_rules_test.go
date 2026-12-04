package executor

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"zrouterx/proxy/internal/providers"
)

func TestAIHordeRequestContract(t *testing.T) {
	body := []byte(`{"model":"volunteer","max_tokens":5,"tools":[{"type":"function"}],"tool_choice":"auto","parallel_tool_calls":true,"messages":[{"role":"user","content":[{"type":"text","text":"hello"}]}]}`)
	var sent map[string]any
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if got := r.Header.Get("Authorization"); got != "Bearer 0000000000" {
			t.Errorf("Authorization = %q", got)
		}
		if err := json.NewDecoder(r.Body).Decode(&sent); err != nil {
			t.Fatal(err)
		}
		w.Header().Set("Content-Type", "application/json")
		_, _ = w.Write([]byte(`{"choices":[{"message":{"role":"assistant","content":"ok"}}]}`))
	}))
	defer server.Close()
	cfg := providers.ProviderConfig{BaseURL: server.URL, AuthHeader: "Authorization", AuthScheme: "bearer", DefaultAPIKey: "0000000000", AuthOptional: true, StallTimeoutMs: 120000}
	req := &Request{Ctx: context.Background(), Client: server.Client(), Config: &cfg, Provider: "aihorde", APIKey: "0000000000", Body: body, ModelName: "volunteer"}
	if err := ForwardOpenAI(httptest.NewRecorder(), req); err != nil {
		t.Fatal(err)
	}
	if sent["tools"] != nil || sent["tool_choice"] != nil || sent["parallel_tool_calls"] != nil {
		t.Fatalf("unsupported tool fields survived: %v", sent)
	}
	if sent["max_tokens"] != float64(16) {
		t.Fatalf("max_tokens = %v", sent["max_tokens"])
	}
	message := sent["messages"].([]any)[0].(map[string]any)
	if message["content"] != "hello" {
		t.Fatalf("content = %#v", message["content"])
	}
}

func TestOVHModelPacingAndOptionalAuth(t *testing.T) {
	resetOVHPacingForTest()
	// Fake clock + no-op sleep: assert the pacing arithmetic without paying the
	// two real 30s intervals the old version slept through.
	origNow, origWait := ovhNow, ovhWait
	t.Cleanup(func() { ovhNow, ovhWait = origNow, origWait })
	clock := time.Now()
	var waits []time.Duration
	ovhNow = func() time.Time { return clock }
	ovhWait = func(_ context.Context, d time.Duration) error {
		waits = append(waits, d)
		clock = clock.Add(d) // advancing past the wait satisfies the next call
		return nil
	}

	// First send to a model is immediate.
	if err := waitOVHModel(context.Background(), "same-model"); err != nil {
		t.Fatal(err)
	}
	if len(waits) != 0 {
		t.Fatalf("first send waited %v, want immediate", waits)
	}
	// Second send to the same model is paced by one interval.
	if err := waitOVHModel(context.Background(), "same-model"); err != nil {
		t.Fatal(err)
	}
	if len(waits) != 1 || waits[0] != ovhModelInterval {
		t.Fatalf("same-model pacing waits = %v, want one %v", waits, ovhModelInterval)
	}
	// A different model has its own lane and is immediate.
	if err := waitOVHModel(context.Background(), "other-model"); err != nil {
		t.Fatal(err)
	}
	if len(waits) != 1 {
		t.Fatalf("other-model waited: waits = %v, want still 1", waits)
	}

	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if got := r.Header.Get("Authorization"); got != "Bearer operator-key" {
			t.Errorf("Authorization = %q", got)
		}
		w.Header().Set("Content-Type", "application/json")
		_, _ = w.Write([]byte(`{"choices":[{"message":{"role":"assistant","content":"ok"}}]}`))
	}))
	defer server.Close()
	cfg := providers.ProviderConfig{BaseURL: server.URL, AuthHeader: "Authorization", AuthScheme: "bearer", AuthOptional: true}
	req := &Request{Ctx: context.Background(), Client: server.Client(), Config: &cfg, Provider: "ovh", APIKey: "operator-key", Body: []byte(`{"model":"other-model","messages":[{"role":"user","content":"hello"}]}`), ModelName: "other-model"}
	if err := ForwardOpenAI(httptest.NewRecorder(), req); err != nil {
		t.Fatal(err)
	}
}

func TestApplyAIHordeMalformedBodyUnchanged(t *testing.T) {
	body := []byte("not-json")
	if got := applyAIHordeRules(body); !strings.EqualFold(string(got), string(body)) {
		t.Fatalf("malformed body changed: %q", got)
	}
}
