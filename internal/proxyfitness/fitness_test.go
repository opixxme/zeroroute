// 9RouterX — source port and modifications by https://github.com/yanstd888/ — https://t.me/aiclub_id
// ZRouterX — fork of 9RouterX by yanstd888 (https://github.com/yanstd888/9routerx), maintained by zaiyin (https://github.com/zaiyin/zrouterx)
package proxyfitness

import (
	"testing"
	"time"
)

func TestScope(t *testing.T) {
	tests := []struct {
		name     string
		provider string
		model    string
		want     string
	}{
		{name: "provider and model", provider: "gemini-web", model: "auto", want: "gemini-web::auto"},
		{name: "empty model is provider wildcard", provider: "gemini-web", model: "", want: "gemini-web::*"},
		{name: "blank model is provider wildcard", provider: "freebuff", model: "  ", want: "freebuff::*"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			if got := Scope(tt.provider, tt.model); got != tt.want {
				t.Errorf("Scope(%q, %q) = %q, want %q", tt.provider, tt.model, got, tt.want)
			}
		})
	}
}

func TestRegistryMarkAndFit(t *testing.T) {
	r := NewRegistry()
	if !r.IsFit("pool-1", "gemini-web::auto") {
		t.Fatal("unknown pool/scope must be fit")
	}
	r.MarkUnfit("pool-1", "gemini-web::auto", "HTTP 429: free-tier rate limit")
	if r.IsFit("pool-1", "gemini-web::auto") {
		t.Error("marked scope must be unfit")
	}
	if !r.IsFit("pool-1", "gemini-web::gemini-4-neon") {
		t.Error("a mark for one model must not block another model")
	}
	if !r.IsFit("pool-2", "gemini-web::auto") {
		t.Error("a mark for one pool must not block another pool")
	}
	// A provider-wide mark covers every model of that provider.
	r.MarkUnfit("pool-1", "freebuff::*", "HTTP 403: region block")
	if r.IsFit("pool-1", "freebuff::openai/gpt-5.6-luna") {
		t.Error("provider-wide mark must cover any model of that provider")
	}
	if !r.IsFit("pool-1", "gemini-web::gemini-4-neon") {
		t.Error("provider-wide mark must not cover other providers")
	}
}

func TestRegistryExpiry(t *testing.T) {
	r := NewRegistry()
	r.MarkUnfitUntil("pool-1", "gemini-web::auto", time.Now().Add(-time.Second), "expired")
	if !r.IsFit("pool-1", "gemini-web::auto") {
		t.Error("expired mark must be fit again")
	}
	if got := len(r.Snapshot()); got != 0 {
		t.Errorf("Snapshot() after expiry = %d pools, want 0", got)
	}
}

func TestRegistryClear(t *testing.T) {
	r := NewRegistry()
	r.MarkUnfit("pool-1", "gemini-web::auto", "x")
	r.MarkUnfit("pool-1", "freebuff::*", "y")
	r.MarkUnfit("pool-2", "gemini-web::auto", "z")
	r.Clear("pool-1", "gemini-web::auto")
	if r.IsFit("pool-1", "gemini-web::auto") {
		// cleared mark is fit again
	} else {
		t.Error("Clear(pool, scope) must remove that mark")
	}
	if r.IsFit("pool-1", "freebuff::*") {
		t.Error("Clear must not remove other scopes on the same pool")
	}
	r.ClearAll("gemini-web")
	if r.IsFit("pool-2", "gemini-web::auto") {
		// cleared
	} else {
		t.Error("ClearAll(provider) must remove that provider's marks")
	}
	if r.IsFit("pool-1", "freebuff::*") {
		t.Error("ClearAll(provider) must not remove other providers' marks")
	}
	r.ClearAll("")
	if got := len(r.Snapshot()); got != 0 {
		t.Errorf("ClearAll(\"\") must empty the registry, got %d pools", got)
	}
}

func TestRegistryFitIDs(t *testing.T) {
	r := NewRegistry()
	r.MarkUnfit("pool-2", "gemini-web::auto", "x")
	got := r.FitIDs([]string{"pool-1", "pool-2", "pool-3"}, "gemini-web::auto")
	if len(got) != 2 || got[0] != "pool-1" || got[1] != "pool-3" {
		t.Errorf("FitIDs() = %v, want [pool-1 pool-3]", got)
	}
}

func TestRegistryDisabled(t *testing.T) {
	r := NewRegistry()
	r.SetEnabled(false)
	r.MarkUnfit("pool-1", "gemini-web::auto", "x")
	if !r.IsFit("pool-1", "gemini-web::auto") {
		t.Error("disabled registry must report every pool fit")
	}
	if got := r.FitIDs([]string{"pool-1"}, "gemini-web::auto"); len(got) != 1 {
		t.Errorf("disabled FitIDs() = %v, want [pool-1]", got)
	}
	r.SetEnabled(true)
	if r.IsFit("pool-1", "gemini-web::auto") {
		t.Error("re-enabling must resume filtering (marks were kept)")
	}
}

func TestRegistrySnapshotPrunes(t *testing.T) {
	r := NewRegistry()
	r.MarkUnfit("pool-1", "gemini-web::auto", "live")
	r.MarkUnfitUntil("pool-1", "freebuff::*", time.Now().Add(-time.Second), "dead")
	snap := r.Snapshot()
	byScope, ok := snap["pool-1"]
	if !ok || len(byScope) != 1 {
		t.Fatalf("Snapshot() = %v, want only the live mark", snap)
	}
	if _, ok := byScope["gemini-web::auto"]; !ok {
		t.Errorf("Snapshot() missing live mark: %v", snap)
	}
	// A second snapshot must not resurrect the expired entry.
	if got := len(r.Snapshot()["pool-1"]); got != 1 {
		t.Errorf("second Snapshot() pool-1 has %d scopes, want 1", got)
	}
}

func TestRegistryPruneExpired(t *testing.T) {
	r := NewRegistry()
	r.MarkUnfit("pool-1", "gemini-web::auto", "live")
	r.MarkUnfitUntil("pool-1", "freebuff::*", time.Now().Add(-time.Second), "dead")
	r.MarkUnfitUntil("pool-2", "gemini-web::auto", time.Now().Add(-time.Second), "dead")
	if removed := r.PruneExpired(); removed != 2 {
		t.Errorf("PruneExpired() = %d, want 2", removed)
	}
	if got := len(r.Snapshot()); got != 1 {
		t.Errorf("Snapshot() after prune = %d pools, want 1", got)
	}
}
