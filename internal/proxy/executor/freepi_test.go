package executor

import (
	"context"
	"encoding/json"
	"errors"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"zrouterx/proxy/internal/providers"
	"zrouterx/proxy/internal/proxy"
)

func TestClampFreepiMaxTokens(t *testing.T) {
	tests := []struct {
		name    string
		body    string
		minimum int
		ceiling int
		field   string
		want    int
	}{
		{"max_tokens", `{"max_tokens":30,"n":9007199254740993}`, 256, 4096, "max_tokens", 256},
		{"completion_tokens", `{"max_completion_tokens":60}`, 256, 4096, "max_completion_tokens", 256},
		{"cap_floor", `{"max_tokens":1}`, 5000, 4096, "max_tokens", 4096},
		{"large_unchanged", `{"max_tokens":8192}`, 256, 4096, "", 0},
		{"floor_unchanged", `{"max_tokens":256}`, 256, 4096, "", 0},
		{"absent", `{"model":"particle"}`, 256, 4096, "", 0},
		{"null", `{"max_tokens":null}`, 256, 4096, "", 0},
		{"string", `{"max_tokens":"30"}`, 256, 4096, "", 0},
		{"invalid", `{`, 256, 4096, "", 0},
		{"array", `[]`, 256, 4096, "", 0},
		{"disabled", `{"max_tokens":30}`, 0, 4096, "", 0},
	}
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			got, field, changed := clampFreepiMaxTokens([]byte(tc.body), tc.minimum, tc.ceiling)
			if field != tc.field || changed != (tc.field != "") {
				t.Fatalf("field=%q changed=%v, want %q", field, changed, tc.field)
			}
			if !changed {
				if string(got) != tc.body {
					t.Fatal("unchanged body was rewritten")
				}
				return
			}
			var fields map[string]json.RawMessage
			if err := json.Unmarshal(got, &fields); err != nil {
				t.Fatal(err)
			}
			var value int
			if err := json.Unmarshal(fields[field], &value); err != nil || value != tc.want {
				t.Fatalf("%s=%s, want %d (error=%v)", field, fields[field], tc.want, err)
			}
			if tc.name == "max_tokens" && string(fields["n"]) != "9007199254740993" {
				t.Fatal("opaque large integer lost precision")
			}
		})
	}
}

func TestParseFreepiRequiredVersion(t *testing.T) {
	for _, tc := range []struct{ body, want string }{
		{"below the required minimum (0.6.29)", "0.6.29"},
		{`{"error":"client below the required minimum (12.003.4)"}`, "12.003.4"},
		{"below the required minimum (1.2)", ""},
		{"upgrade required", ""},
	} {
		if got := ParseFreepiRequiredVersion([]byte(tc.body)); got != tc.want {
			t.Errorf("parse %q=%q, want %q", tc.body, got, tc.want)
		}
	}
}

func TestForwardFreepiUpgrade(t *testing.T) {
	for _, tc := range []struct {
		name     string
		required string
		always   bool
		attempts int
		status   int
	}{
		{"upgrade_once", "0.6.29", false, 2, http.StatusOK},
		{"second_426", "0.6.29", true, 2, http.StatusUpgradeRequired},
		{"same_version", "0.6.28", true, 1, http.StatusUpgradeRequired},
		{"older_version", "0.6.27", true, 1, http.StatusUpgradeRequired},
		{"unparseable", "invalid", true, 1, http.StatusUpgradeRequired},
	} {
		t.Run(tc.name, func(t *testing.T) {
			freepiVersionMu.Lock()
			previous := freepiVersion
			freepiVersion = freepiDefaultVersion
			freepiVersionMu.Unlock()
			t.Cleanup(func() {
				freepiVersionMu.Lock()
				defer freepiVersionMu.Unlock()
				freepiVersion = previous
			})
			t.Setenv("ZROUTERX_FREEPI_MIN_MAX_TOKENS", "256")
			attempts := 0
			server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
				attempts++
				if r.Method != http.MethodPost || r.URL.Path != "/v1/chat/completions" {
					t.Errorf("request=%s %s", r.Method, r.URL.Path)
				}
				wantVersion := freepiDefaultVersion
				if attempts > 1 {
					wantVersion = tc.required
				}
				if got := r.Header.Get("x-client-version"); got != wantVersion {
					t.Errorf("version=%q, want %q", got, wantVersion)
				}
				if r.Header.Get("Authorization") != "Bearer test-key" || r.Header.Get("X-Preserve") != "keep" {
					t.Error("credential or configured header lost")
				}
				var body struct {
					MaxTokens int `json:"max_tokens"`
				}
				if err := json.NewDecoder(r.Body).Decode(&body); err != nil || body.MaxTokens != 256 {
					t.Errorf("max_tokens=%d error=%v", body.MaxTokens, err)
				}
				w.Header().Set("Content-Type", "application/json")
				if attempts == 1 || tc.always {
					w.WriteHeader(http.StatusUpgradeRequired)
					_, _ = io.WriteString(w, `{"error":"below the required minimum (`+tc.required+`)"}`)
					return
				}
				_, _ = io.WriteString(w, `{"choices":[{"message":{"role":"assistant","content":"ok"},"finish_reason":"stop"}]}`)
			}))
			defer server.Close()
			cfg := &providers.ProviderConfig{
				BaseURL: server.URL + "/v1/chat/completions", AuthHeader: "Authorization", AuthScheme: "bearer",
				StaticHeaders: map[string]string{"X-Preserve": "keep"},
			}
			body := `{"model":"particle","max_tokens":30,"messages":[{"role":"user","content":"hi"}]}`
			req := &Request{Ctx: context.Background(), Client: server.Client(), Config: cfg, Provider: "freepi", APIKey: "test-key", Body: []byte(body)}
			rec := httptest.NewRecorder()
			err := ForwardFreepi(rec, req)
			if tc.status == http.StatusOK {
				if err != nil || !strings.Contains(rec.Body.String(), "ok") {
					t.Fatalf("response=%s error=%v", rec.Body.String(), err)
				}
			} else {
				var upstream *proxy.UpstreamError
				if !errors.As(err, &upstream) || upstream.StatusCode != tc.status {
					t.Fatalf("error=%v, want upstream status %d", err, tc.status)
				}
				if rec.Body.Len() != 0 {
					t.Fatal("failed attempt wrote a partial response")
				}
			}
			if attempts != tc.attempts {
				t.Errorf("attempts=%d, want %d", attempts, tc.attempts)
			}
			if req.Config != cfg || string(req.Body) != body || len(cfg.StaticHeaders) != 1 {
				t.Error("caller request or shared config was mutated")
			}
		})
	}
}

func TestForwardFreepiStream(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "text/event-stream")
		_, _ = io.WriteString(w, "data: {\"choices\":[{\"index\":0,\"delta\":{\"content\":\"stream-ok\"}}]}\n\ndata: [DONE]\n\n")
	}))
	defer server.Close()
	req := &Request{
		Ctx: context.Background(), Client: server.Client(), Provider: "freepi", APIKey: "stream-key", IsStream: true,
		Config: &providers.ProviderConfig{BaseURL: server.URL, AuthHeader: "Authorization", AuthScheme: "bearer"},
		Body:   []byte(`{"model":"particle","stream":true,"messages":[{"role":"user","content":"hi"}]}`),
	}
	rec := httptest.NewRecorder()
	if err := ForwardFreepi(rec, req); err != nil {
		t.Fatal(err)
	}
	if !rec.Flushed || !strings.Contains(rec.Body.String(), "stream-ok") || !strings.Contains(rec.Body.String(), "[DONE]") {
		t.Fatalf("stream not flushed: %s", rec.Body.String())
	}
}

func TestFreepiQueueLifecycle(t *testing.T) {
	queue := newFreepiTokenQueue(20 * time.Millisecond)
	release, err := queue.Acquire(context.Background(), "token-a")
	if err != nil {
		t.Fatal(err)
	}
	defer release()
	other, err := queue.Acquire(context.Background(), "token-b")
	if err != nil {
		t.Fatalf("different credential blocked: %v", err)
	}
	other()
	if _, err := queue.Acquire(context.Background(), "token-a"); !errors.Is(err, ErrFreepiQueueTimeout) {
		t.Fatalf("busy credential error=%v", err)
	}
	ctx, cancel := context.WithCancel(context.Background())
	cancel()
	if _, err := queue.Acquire(ctx, "token-a"); !errors.Is(err, context.Canceled) {
		t.Fatalf("cancel error=%v", err)
	}
	release()
	release()
	next, err := queue.Acquire(context.Background(), "token-a")
	if err != nil {
		t.Fatalf("released credential unavailable: %v", err)
	}
	next()
	queue.mu.Lock()
	defer queue.mu.Unlock()
	if len(queue.slots) != 0 || len(queue.inUse) != 0 {
		t.Fatal("idle queue state retained")
	}
}

func TestFreepiExecutorRegistration(t *testing.T) {
	RegisterAll()
	for _, tc := range []struct {
		provider string
		want     bool
	}{{"freepi", true}, {"devin-desktop", true}, {"devin-cli", false}} {
		if got := Get(tc.provider) != nil; got != tc.want {
			t.Errorf("%s registered=%v, want %v", tc.provider, got, tc.want)
		}
	}
}
