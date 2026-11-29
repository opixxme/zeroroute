// 9RouterX — ported & modified by https://github.com/yanstd888/ — https://t.me/aiclub_id
// ZRouterX — fork of 9RouterX by yanstd888 (https://github.com/yanstd888/9routerx), maintained by zaiyin (https://github.com/zaiyin/zrouterx)
package proxy

import (
	"context"
	"errors"
	"io"
	"testing"
	"time"

	"zrouterx/proxy/internal/providers"
)

func TestResolveDefaultStallTimeout(t *testing.T) {
	envVars := []string{"STREAM_STALL_TIMEOUT_MS", "ZROUTERX_STREAM_STALL_TIMEOUT_MS", "9ROUTERX_STREAM_STALL_TIMEOUT_MS", "NINEROUTER_STREAM_STALL_TIMEOUT_MS"}
	tests := []struct {
		name string
		env  [4]string
		want time.Duration
	}{
		{"unset", [4]string{}, DefaultStallTimeout},
		{"generic wins", [4]string{"1000", "2000", "3000", "4000"}, time.Second},
		{"canonical wins", [4]string{"", "2000", "3000", "4000"}, 2 * time.Second},
		{"prefork wins", [4]string{"", "", "3000", "4000"}, 3 * time.Second},
		{"older alias wins", [4]string{"", "", "", "4000"}, 4 * time.Second},
		{"invalid generic falls through", [4]string{"invalid", "2000", "3000", "4000"}, 2 * time.Second},
		{"zero canonical falls through", [4]string{"", "0", "3000", "4000"}, 3 * time.Second},
		{"negative prefork falls through", [4]string{"", "", "-1", "4000"}, 4 * time.Second},
		{"invalid older alias uses default", [4]string{"", "", "", "invalid"}, DefaultStallTimeout},
		{"all invalid uses default", [4]string{"invalid", "0", "-1", "invalid"}, DefaultStallTimeout},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			for i, envVar := range envVars {
				t.Setenv(envVar, tt.env[i])
			}
			if got := ResolveDefaultStallTimeout(); got != tt.want {
				t.Errorf("ResolveDefaultStallTimeout() = %v, want %v", got, tt.want)
			}
		})
	}
}

func TestProviderConfigResolveStallTimeout(t *testing.T) {
	// Unset / nil / zero
	var nilCfg *providers.ProviderConfig
	if d := nilCfg.ResolveStallTimeout(5 * time.Second); d != 5*time.Second {
		t.Errorf("nil config ResolveStallTimeout = %v, want 5s", d)
	}

	cfgZero := &providers.ProviderConfig{StallTimeoutMs: 0}
	if d := cfgZero.ResolveStallTimeout(5 * time.Second); d != 5*time.Second {
		t.Errorf("zero StallTimeoutMs ResolveStallTimeout = %v, want 5s", d)
	}

	cfgSet := &providers.ProviderConfig{StallTimeoutMs: 1234}
	if d := cfgSet.ResolveStallTimeout(5 * time.Second); d != 1234*time.Millisecond {
		t.Errorf("set StallTimeoutMs ResolveStallTimeout = %v, want 1234ms", d)
	}
}

func TestStallTimeoutEnvEndToEnd(t *testing.T) {
	for _, envVar := range []string{"STREAM_STALL_TIMEOUT_MS", "ZROUTERX_STREAM_STALL_TIMEOUT_MS", "9ROUTERX_STREAM_STALL_TIMEOUT_MS", "NINEROUTER_STREAM_STALL_TIMEOUT_MS"} {
		t.Setenv(envVar, "")
	}
	t.Setenv("STREAM_STALL_TIMEOUT_MS", "20") // 20ms timeout

	pr, pw := io.Pipe()
	defer pw.Close()

	r := NewStallReaderWithContext(context.Background(), pr, 0, "env-stall-e2e")
	defer r.Close()

	go func() {
		_, _ = pw.Write([]byte("data: {\"choices\":[{\"delta\":{\"content\":\"partial\"}}]}\n\n"))
	}()

	rec := &mockResponseWriter{}
	err := SSECopy(rec, r, rec, nil)
	if err == nil {
		t.Fatal("expected stalled stream to error")
	}
	if !errors.Is(err, ErrStreamStall) {
		t.Errorf("error = %v, want it to wrap ErrStreamStall", err)
	}

	frame, ok := errorFrame(t, rec.String())
	if !ok {
		t.Fatalf("client got no error frame: %q", rec.String())
	}
	if frame.Error.Code != "gateway_timeout" {
		t.Errorf("code = %q, want gateway_timeout", frame.Error.Code)
	}
}
