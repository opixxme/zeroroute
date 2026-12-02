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
