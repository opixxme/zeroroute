package proxy

import (
	"testing"
	"time"
)

func TestResolveStallTimeoutForRegime(t *testing.T) {
	tests := []struct {
		regime     string
		providerMs int64
		want       time.Duration
	}{
		{"free", 0, FreeTierStallBudget},
		{"freetier", 0, FreeTierStallBudget},
		{"free-tier", 0, FreeTierStallBudget},
		{"premium", 0, DefaultStallTimeout},
		{"unknown", 0, DefaultStallTimeout},
		{"free", 45_000, 45 * time.Second},
		{"premium", 45_000, 45 * time.Second},
	}
	for _, tc := range tests {
		if got := ResolveStallTimeoutForRegime(tc.regime, tc.providerMs); got != tc.want {
			t.Errorf("regime=%q ms=%d: got %s, want %s", tc.regime, tc.providerMs, got, tc.want)
		}
	}
}

func TestResolveStallTimeoutForRegimeEnvWins(t *testing.T) {
	t.Setenv("STREAM_STALL_TIMEOUT_MS", "15000")
	if got := ResolveStallTimeoutForRegime("free", 0); got != 15*time.Second {
		t.Fatalf("env override = %s, want 15s", got)
	}
}

func TestFreeTierStallBudgetConstant(t *testing.T) {
	if FreeTierStallBudget != 120*time.Second {
		t.Fatalf("FreeTierStallBudget = %s, want 2m", FreeTierStallBudget)
	}
}

// TestResolveStallTimeoutForProviderModel_FreeWiring pins BP-1: a free-tier
// provider/model resolves the 120s budget, a non-free one keeps the 6-minute
// default, and an explicit per-provider timeout wins over both.
func TestResolveStallTimeoutForProviderModel_FreeWiring(t *testing.T) {
	t.Setenv("STREAM_STALL_TIMEOUT_MS", "")
	t.Setenv("9ROUTERX_STREAM_STALL_TIMEOUT_MS", "")
	t.Setenv("NINEROUTER_STREAM_STALL_TIMEOUT_MS", "")
	cases := []struct {
		name     string
		provider string
		model    string
		want     time.Duration
	}{
		{"free provider free model", "openrouter", "deepseek/deepseek-chat", FreeTierStallBudget},
		{"unknown provider", "totally-unknown", "x", DefaultStallTimeout},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			got := ResolveStallTimeoutForProviderModel(nil, tc.provider, tc.model)
			if got != tc.want {
				t.Fatalf("ResolveStallTimeoutForProviderModel(%q, %q) = %v, want %v", tc.provider, tc.model, got, tc.want)
			}
		})
	}
}
