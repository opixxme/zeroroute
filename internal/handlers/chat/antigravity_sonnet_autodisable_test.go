// 9RouterX — source port and modifications by https://github.com/yanstd888/ — https://t.me/aiclub_id
// ZRouterX — fork of 9RouterX by yanstd888 (https://github.com/yanstd888/9routerx), maintained by zaiyin (https://github.com/zaiyin/zrouterx)
package chat

import (
	"testing"
	"time"
)

func seedSonnetZeroFixture(t *testing.T, connID string, roster []string, quotas map[string]AntigravityModelQuota, strikeBlockUntil *time.Time) {
	t.Helper()
	ClearAntigravityQuotaCache()
	agStrikeMu.Lock()
	agStrikeBlocks = make(map[string]time.Time)
	agStrikes = make(map[string][]time.Time)
	agStrikeMu.Unlock()

	agRosterMu.Lock()
	agRosterCache[connID] = make(map[string]struct{}, len(roster))
	for _, m := range roster {
		agRosterCache[connID][m] = struct{}{}
	}
	agRosterMu.Unlock()

	agQuotaMu.Lock()
	agQuotaCache[connID] = quotas
	agQuotaMu.Unlock()

	if strikeBlockUntil != nil {
		agStrikeMu.Lock()
		agStrikeBlocks[connID+"|"+antigravitySonnet46ModelKey] = *strikeBlockUntil
		agStrikeMu.Unlock()
	}
}

func TestIsAntigravitySonnetQuotaZero(t *testing.T) {
	now := time.Now().UTC()
	future := now.Add(2 * time.Hour)
	past := now.Add(-2 * time.Hour)
	zeroFuture := AntigravityModelQuota{RemainingPercentage: 0, ResetAt: future}
	zeroPast := AntigravityModelQuota{RemainingPercentage: 0, ResetAt: past}
	zeroNoReset := AntigravityModelQuota{RemainingPercentage: 0}
	halfFuture := AntigravityModelQuota{RemainingPercentage: 50, ResetAt: future}

	tests := []struct {
		name       string
		connID     string
		roster     []string
		quotas     map[string]AntigravityModelQuota
		strikeTill *time.Time
		want       bool
	}{
		{
			name:   "empty connection id",
			connID: "",
			want:   false,
		},
		{
			name:   "unknown connection, no roster",
			connID: "test-sonnet-unknown",
			want:   false,
		},
		{
			name:   "roster without sonnet",
			connID: "test-sonnet-nosonnet",
			roster: []string{"gemini-3.7-flash"},
			quotas: map[string]AntigravityModelQuota{"claude-sonnet-4-6": zeroFuture},
			want:   false,
		},
		{
			name:   "sonnet quota 50 percent",
			connID: "test-sonnet-half",
			roster: []string{antigravitySonnet46ModelKey},
			quotas: map[string]AntigravityModelQuota{antigravitySonnet46ModelKey: halfFuture},
			want:   false,
		},
		{
			name:   "sonnet quota zero with future reset",
			connID: "test-sonnet-zero",
			roster: []string{antigravitySonnet46ModelKey},
			quotas: map[string]AntigravityModelQuota{antigravitySonnet46ModelKey: zeroFuture},
			want:   true,
		},
		{
			name:   "sonnet quota zero but reset already passed",
			connID: "test-sonnet-past",
			roster: []string{antigravitySonnet46ModelKey},
			quotas: map[string]AntigravityModelQuota{antigravitySonnet46ModelKey: zeroPast},
			want:   false,
		},
		{
			name:   "sonnet quota zero without reset time",
			connID: "test-sonnet-noreset",
			roster: []string{antigravitySonnet46ModelKey},
			quotas: map[string]AntigravityModelQuota{antigravitySonnet46ModelKey: zeroNoReset},
			want:   false,
		},
		{
			name:       "sonnet zero is a strike block, not quota",
			connID:     "test-sonnet-strike",
			roster:     []string{antigravitySonnet46ModelKey},
			quotas:     map[string]AntigravityModelQuota{antigravitySonnet46ModelKey: zeroFuture},
			strikeTill: &future,
			want:       false,
		},
		{
			name:   "weekly claude_gpt bucket zero",
			connID: "test-sonnet-weekly",
			roster: []string{antigravitySonnet46ModelKey},
			quotas: map[string]AntigravityModelQuota{"claude_gpt_weekly": zeroFuture},
			want:   true,
		},
		{
			name:   "session claude_gpt bucket zero",
			connID: "test-sonnet-session",
			roster: []string{antigravitySonnet46ModelKey},
			quotas: map[string]AntigravityModelQuota{"claude_gpt_session": zeroFuture},
			want:   true,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			seedSonnetZeroFixture(t, tt.connID, tt.roster, tt.quotas, tt.strikeTill)
			if got := IsAntigravitySonnetQuotaZero(tt.connID); got != tt.want {
				t.Errorf("IsAntigravitySonnetQuotaZero(%q) = %v, want %v", tt.connID, got, tt.want)
			}
		})
	}
}

func TestAntigravitySonnetZeroAutoDisableToggle(t *testing.T) {
	// Default is off: a fresh process must never auto-disable.
	SetAntigravitySonnetZeroAutoDisable(false)
	if antigravitySonnetZeroAutoDisableEnabled() {
		t.Errorf("toggle must default to off")
	}
	SetAntigravitySonnetZeroAutoDisable(true)
	if !antigravitySonnetZeroAutoDisableEnabled() {
		t.Errorf("toggle must report on after Set(true)")
	}
	SetAntigravitySonnetZeroAutoDisable(false)
	if antigravitySonnetZeroAutoDisableEnabled() {
		t.Errorf("toggle must report off after Set(false)")
	}
}
