// 9RouterX — ported & modified by https://github.com/yanstd888/ — https://t.me/aiclub_id
// ZRouterX — fork of 9RouterX by yanstd888 (https://github.com/yanstd888/9routerx), maintained by zaiyin (https://github.com/zaiyin/zrouterx)
package models

import "testing"

// limitkind_test.go covers the serenhope per-key budget kind
// (port(serenhope) limitKind): the resolution rule that an empty or unknown
// stored value means "not chosen" — legacy, every configured cap enforced —
// and the Enforces predicate every gate, notification and badge reads.

// TestEffectiveLimitKind proves a valid stored kind passes through while an
// empty, unknown or nil key resolves to "" (not chosen), never to one kind
// silently standing in for the others.
func TestEffectiveLimitKind(t *testing.T) {
	tests := []struct {
		name string
		key  *APIKey
		want LimitKind
	}{
		{"nil key is not chosen", nil, ""},
		{"empty kind is not chosen", &APIKey{ID: "k"}, ""},
		{"unknown kind is not chosen", &APIKey{ID: "k", LimitKind: "bogus"}, ""},
		{"tokens passes through", &APIKey{ID: "k", LimitKind: LimitKindTokens}, LimitKindTokens},
		{"cost passes through", &APIKey{ID: "k", LimitKind: LimitKindCost}, LimitKindCost},
		{"requests passes through", &APIKey{ID: "k", LimitKind: LimitKindRequests}, LimitKindRequests},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			if got := EffectiveLimitKind(tt.key); got != tt.want {
				t.Errorf("EffectiveLimitKind() = %q, want %q", got, tt.want)
			}
		})
	}
}

// TestLimitKindEnforces proves the gate predicate: a chosen kind enforces
// only itself, while an empty kind ("not chosen") enforces every cap —
// the legacy behaviour a key written before the column existed keeps.
func TestLimitKindEnforces(t *testing.T) {
	tests := []struct {
		name string
		kind LimitKind
		gate LimitKind
		want bool
	}{
		{"not chosen enforces tokens", "", LimitKindTokens, true},
		{"not chosen enforces cost", "", LimitKindCost, true},
		{"not chosen enforces requests", "", LimitKindRequests, true},
		{"tokens enforces tokens", LimitKindTokens, LimitKindTokens, true},
		{"tokens skips cost", LimitKindTokens, LimitKindCost, false},
		{"tokens skips requests", LimitKindTokens, LimitKindRequests, false},
		{"cost enforces cost", LimitKindCost, LimitKindCost, true},
		{"cost skips tokens", LimitKindCost, LimitKindTokens, false},
		{"cost skips requests", LimitKindCost, LimitKindRequests, false},
		{"requests enforces requests", LimitKindRequests, LimitKindRequests, true},
		{"requests skips tokens", LimitKindRequests, LimitKindTokens, false},
		{"requests skips cost", LimitKindRequests, LimitKindCost, false},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			if got := tt.kind.Enforces(tt.gate); got != tt.want {
				t.Errorf("LimitKind(%q).Enforces(%q) = %v, want %v", tt.kind, tt.gate, got, tt.want)
			}
		})
	}
}
