// 9RouterX — source port and modifications by https://github.com/yanstd888/ — https://t.me/aiclub_id
// ZRouterX — fork of 9RouterX by yanstd888 (https://github.com/yanstd888/9routerx), maintained by zaiyin (https://github.com/zaiyin/zrouterx)
package dashboard

import (
	"testing"
	"time"
)

func TestUsageLocalFallbackQuotas_SkipsExpiredResets(t *testing.T) {
	now := time.Date(2026, 12, 3, 12, 0, 0, 0, time.UTC)
	past := "2026-11-23T00:11:14Z"
	future := "2026-12-05T00:11:14Z"

	tests := []struct {
		name     string
		data     map[string]any
		wantKeys []string
	}{
		{
			name:     "expired rateLimitedUntil is skipped",
			data:     map[string]any{"rateLimitedUntil": past},
			wantKeys: nil,
		},
		{
			name:     "future rateLimitedUntil is kept",
			data:     map[string]any{"rateLimitedUntil": future},
			wantKeys: []string{"default"},
		},
		{
			name:     "expired model locks are skipped, future one kept",
			data:     map[string]any{"modelLock_a": past, "modelLock_b": future, "modelLock_c": past},
			wantKeys: []string{"b"},
		},
		{
			name:     "all expired yields no rows",
			data:     map[string]any{"rateLimitedUntil": past, "modelLock_a": past},
			wantKeys: nil,
		},
		{
			name:     "unparseable timestamp is kept, not hidden",
			data:     map[string]any{"rateLimitedUntil": "not-a-date"},
			wantKeys: []string{"default"},
		},
		{
			name:     "empty and nil data yield no rows",
			data:     map[string]any{},
			wantKeys: nil,
		},
		{
			name:     "unrelated fields are ignored",
			data:     map[string]any{"apiKey": "sk-x", "backoffLevel": float64(2)},
			wantKeys: nil,
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			got := usageLocalFallbackQuotasAt(tt.data, "tokenharbor", now)
			if len(got) != len(tt.wantKeys) {
				t.Fatalf("usageLocalFallbackQuotas() keys = %v, want %v", keysOf(got), tt.wantKeys)
			}
			for _, k := range tt.wantKeys {
				if _, ok := got[k]; !ok {
					t.Errorf("missing quota row %q in %v", k, keysOf(got))
				}
			}
		})
	}
}

func TestUsageResetExpired(t *testing.T) {
	now := time.Date(2026, 12, 3, 12, 0, 0, 0, time.UTC)
	tests := []struct {
		name    string
		resetAt string
		want    bool
	}{
		{"past timestamp is expired", "2026-11-23T00:11:14.560Z", true},
		{"future timestamp is not expired", "2026-12-05T00:11:14Z", false},
		{"timestamp exactly now is expired", "2026-12-03T12:00:00Z", true},
		{"unparseable timestamp is not treated as expired", "garbage", false},
		{"empty timestamp is not treated as expired", "", false},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			if got := usageResetExpired(tt.resetAt, now); got != tt.want {
				t.Errorf("usageResetExpired(%q) = %v, want %v", tt.resetAt, got, tt.want)
			}
		})
	}
}
