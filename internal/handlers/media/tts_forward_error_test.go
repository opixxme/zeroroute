package media

import (
	"context"
	json "encoding/json/v2"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"
)

func TestForwardNvidiaTTS_TerminalFailureWritesError(t *testing.T) {
	h, repo, modelInfo, _, req := setupNvidiaTTS(t)

	upstream := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		w.WriteHeader(http.StatusUnauthorized)
		_, _ = w.Write([]byte("nvidia unavailable: secret-upstream-detail"))
	}))
	defer upstream.Close()

	data, err := json.Marshal(map[string]any{"apiKey": "test-nv-key", "baseUrl": upstream.URL})
	if err != nil {
		t.Fatalf("marshal connection data: %v", err)
	}
	if _, err := repo.RawDB().Exec(`UPDATE providerConnections SET data = ? WHERE id = 'conn-nv'`, string(data)); err != nil {
		t.Fatalf("point connection at failing upstream: %v", err)
	}

	rec := httptest.NewRecorder()
	h.forwardNvidiaTTS(rec, req, []byte(`{}`), modelInfo, "hello", "alloy", "json")

	if rec.Code != http.StatusBadGateway {
		t.Fatalf("expected 502 for terminal upstream failure, got %d body=%q", rec.Code, rec.Body.String())
	}
	if rec.Body.Len() == 0 {
		t.Fatal("expected an error body for terminal upstream failure, got empty response")
	}
	if strings.Contains(rec.Body.String(), "secret-upstream-detail") {
		t.Fatalf("client response leaked raw upstream diagnostics: %q", rec.Body.String())
	}
}

func TestNvidiaTTSTimeoutEnv(t *testing.T) {
	cases := []struct {
		raw  string
		want time.Duration
	}{
		{"", 120 * time.Second},
		{"1", time.Second},
		{" 7 ", 7 * time.Second},
		{"0", 120 * time.Second},
		{"-5", 120 * time.Second},
		{"not-a-number", 120 * time.Second},
	}
	for _, tc := range cases {
		t.Run(tc.raw, func(t *testing.T) {
			t.Setenv("ZROUTERX_NVIDIA_TTS_TIMEOUT", tc.raw)
			if got := nvidiaTTSTimeout(); got != tc.want {
				t.Fatalf("nvidiaTTSTimeout() = %v, want %v", got, tc.want)
			}
		})
	}
}

func TestForwardNvidiaTTS_UpstreamSlowHitsDeadline(t *testing.T) {
	t.Setenv("ZROUTERX_NVIDIA_TTS_TIMEOUT", "1")
	h, repo, modelInfo, _, req := setupNvidiaTTS(t)

	release := make(chan struct{})
	upstream := httptest.NewServer(http.HandlerFunc(func(_ http.ResponseWriter, r *http.Request) {
		select {
		case <-r.Context().Done():
		case <-release:
		}
	}))
	defer upstream.Close()
	defer close(release)

	data, err := json.Marshal(map[string]any{"apiKey": "test-nv-key", "baseUrl": upstream.URL})
	if err != nil {
		t.Fatalf("marshal connection data: %v", err)
	}
	if _, err := repo.RawDB().Exec(`UPDATE providerConnections SET data = ? WHERE id = 'conn-nv'`, string(data)); err != nil {
		t.Fatalf("point connection at slow upstream: %v", err)
	}

	rec := httptest.NewRecorder()
	start := time.Now()
	h.forwardNvidiaTTS(rec, req, []byte(`{}`), modelInfo, "hello", "alloy", "json")
	elapsed := time.Since(start)

	if rec.Code != http.StatusGatewayTimeout {
		t.Fatalf("expected 504 for timed out upstream, got %d body=%q", rec.Code, rec.Body.String())
	}
	if elapsed > 3*time.Second {
		t.Fatalf("request waited %v; deadline was not enforced", elapsed)
	}
}

func TestForwardNvidiaTTS_ErrorBodyDeadlineReturns504(t *testing.T) {
	t.Setenv("ZROUTERX_NVIDIA_TTS_TIMEOUT", "1")
	h, repo, modelInfo, _, req := setupNvidiaTTS(t)

	upstream := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.WriteHeader(http.StatusInternalServerError)
		w.(http.Flusher).Flush()
		<-r.Context().Done()
	}))
	defer upstream.Close()

	data, err := json.Marshal(map[string]any{"apiKey": "test-nv-key", "baseUrl": upstream.URL})
	if err != nil {
		t.Fatalf("marshal connection data: %v", err)
	}
	if _, err := repo.RawDB().Exec(`UPDATE providerConnections SET data = ? WHERE id = 'conn-nv'`, string(data)); err != nil {
		t.Fatalf("point connection at stalled-error upstream: %v", err)
	}

	rec := httptest.NewRecorder()
	h.forwardNvidiaTTS(rec, req, []byte(`{}`), modelInfo, "hello", "alloy", "json")

	if rec.Code != http.StatusGatewayTimeout {
		t.Fatalf("expected 504 when the error body outlives the deadline, got %d body=%q", rec.Code, rec.Body.String())
	}
}

func TestForwardNvidiaTTS_ConnectionSelectionDeadlineReturns504(t *testing.T) {
	h, _, modelInfo, _, req := setupNvidiaTTS(t)

	ctx, cancel := context.WithDeadline(context.Background(), time.Now().Add(-time.Second))
	defer cancel()
	req = req.WithContext(ctx)
	rec := httptest.NewRecorder()
	h.forwardNvidiaTTS(rec, req, []byte(`{}`), modelInfo, "hello", "alloy", "json")

	if rec.Code != http.StatusGatewayTimeout {
		t.Fatalf("expected 504 when connection selection exceeds the deadline, got %d body=%q", rec.Code, rec.Body.String())
	}
}

func TestForwardNvidiaTTS_ConnectionSelectionCanceledReturns499(t *testing.T) {
	h, _, modelInfo, _, req := setupNvidiaTTS(t)

	ctx, cancel := context.WithCancel(context.Background())
	cancel()
	req = req.WithContext(ctx)
	rec := httptest.NewRecorder()
	h.forwardNvidiaTTS(rec, req, []byte(`{}`), modelInfo, "hello", "alloy", "json")

	if rec.Code != 499 {
		t.Fatalf("expected 499 when connection selection is canceled, got %d body=%q", rec.Code, rec.Body.String())
	}
}
