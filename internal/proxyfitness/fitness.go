// 9RouterX — source port and modifications by https://github.com/yanstd888/ — https://t.me/aiclub_id
// ZRouterX — fork of 9RouterX by yanstd888 (https://github.com/yanstd888/9routerx), maintained by zaiyin (https://github.com/zaiyin/zrouterx)
package proxyfitness

// Proxy-pool fitness registry — in-memory, engine layer. Port of the MIBP
// fork's open-sse/services/proxyPoolFitness.js (mhiqrambg/9router-mibp-version).
//
// Rotation can opt into provider/model-aware pool selection: an executor that
// learns a pool's egress is unfit for a provider/model (e.g. a free-tier
// limited-mode IP, a 302 to a "sorry" page, a region block) marks it here,
// and the pool picker skips it for that scope until the cooldown expires.
//
// Scope format: `provider::model` (e.g. "gemini-web::auto"). A provider-wide
// mark (`provider::*`) covers every model lookup for that provider.
//
// All functions are fail-open: unknown pool/scope ⇒ fit. Marks are advisory
// and short-lived (5 minutes), so they are deliberately NOT persisted — a
// restart drops marks that would have expired within minutes anyway.
//
// The registry is bounded: one entry per (pool, scope) pair, and every read
// prunes expired entries, so a mark cannot outlive its cooldown in memory.

import (
	"strings"
	"sync"
	"time"
)

// DefaultCooldown is how long a pool stays unfit for a scope after marking.
const DefaultCooldown = 5 * time.Minute

// Entry is one unfit mark: the pool must not serve the scope until Until.
type Entry struct {
	Until  time.Time `json:"until"`
	Reason string    `json:"reason"`
}

// Registry is the fitness store. Use Default for the process-wide registry;
// NewRegistry exists so tests can run in isolation.
type Registry struct {
	mu      sync.RWMutex
	enabled bool
	marks   map[string]map[string]Entry // poolID -> scope -> entry
}

// Default is the process-wide registry, enabled.
var Default = NewRegistry()

// NewRegistry returns an enabled, empty registry.
func NewRegistry() *Registry {
	return &Registry{enabled: true, marks: make(map[string]map[string]Entry)}
}

// Scope builds the mark scope for a provider/model pair. An empty model
// means the whole provider (`provider::*`).
func Scope(provider, model string) string {
	if strings.TrimSpace(model) == "" {
		return provider + "::*"
	}
	return provider + "::" + model
}

// providerWildcardScope turns "provider::model" into "provider::*".
func providerWildcardScope(scope string) string {
	sep := strings.Index(scope, "::")
	if sep < 0 {
		return ""
	}
	return scope[:sep] + "::*"
}

// SetEnabled turns fitness filtering on or off process-wide. Disabling stops
// both marking and filtering; existing marks are kept so re-enabling resumes
// where it left off.
func (r *Registry) SetEnabled(enabled bool) {
	r.mu.Lock()
	defer r.mu.Unlock()
	r.enabled = enabled
}

// Enabled reports whether fitness filtering is active.
func (r *Registry) Enabled() bool {
	r.mu.RLock()
	defer r.mu.RUnlock()
	return r.enabled
}

// MarkUnfit records that poolID must not serve scope until now+DefaultCooldown.
func (r *Registry) MarkUnfit(poolID, scope, reason string) {
	r.MarkUnfitUntil(poolID, scope, time.Now().Add(DefaultCooldown), reason)
}

// MarkUnfitUntil records an unfit mark with an explicit expiry. Marks are
// recorded even while the registry is disabled — disabling only stops the
// filtering (IsFit/FitIDs), so re-enabling resumes where it left off.
func (r *Registry) MarkUnfitUntil(poolID, scope string, until time.Time, reason string) {
	if poolID == "" || scope == "" {
		return
	}
	r.mu.Lock()
	defer r.mu.Unlock()
	byScope := r.marks[poolID]
	if byScope == nil {
		byScope = make(map[string]Entry)
		r.marks[poolID] = byScope
	}
	byScope[scope] = Entry{Until: until, Reason: reason}
}

// Clear removes one mark. A scope of "" clears every mark on the pool.
func (r *Registry) Clear(poolID, scope string) {
	if poolID == "" {
		return
	}
	r.mu.Lock()
	defer r.mu.Unlock()
	if scope == "" {
		delete(r.marks, poolID)
		return
	}
	byScope := r.marks[poolID]
	if byScope == nil {
		return
	}
	delete(byScope, scope)
	if len(byScope) == 0 {
		delete(r.marks, poolID)
	}
}

// ClearAll removes every mark — or only scopes belonging to one provider
// (`provider::*`) when provider is non-empty.
func (r *Registry) ClearAll(provider string) {
	r.mu.Lock()
	defer r.mu.Unlock()
	if provider == "" {
		r.marks = make(map[string]map[string]Entry)
		return
	}
	prefix := provider + "::"
	for poolID, byScope := range r.marks {
		for scope := range byScope {
			if strings.HasPrefix(scope, prefix) {
				delete(byScope, scope)
			}
		}
		if len(byScope) == 0 {
			delete(r.marks, poolID)
		}
	}
}

// IsFit reports whether poolID may serve scope right now. A provider-wide
// mark also covers any model lookup for that provider. Expired marks are
// pruned on read so memory stays bounded.
func (r *Registry) IsFit(poolID, scope string) bool {
	if poolID == "" {
		return true
	}
	r.mu.Lock()
	defer r.mu.Unlock()
	if !r.enabled {
		return true
	}
	byScope := r.marks[poolID]
	if byScope == nil {
		return true
	}
	now := time.Now()
	for _, key := range []string{scope, providerWildcardScope(scope)} {
		if key == "" {
			continue
		}
		entry, ok := byScope[key]
		if !ok {
			continue
		}
		if !entry.Until.After(now) {
			delete(byScope, key)
			continue
		}
		return false
	}
	if len(byScope) == 0 {
		delete(r.marks, poolID)
	}
	return true
}

// FitIDs keeps only pool ids that are not in cooldown for the scope.
func (r *Registry) FitIDs(poolIDs []string, scope string) []string {
	if len(poolIDs) == 0 {
		return poolIDs
	}
	kept := make([]string, 0, len(poolIDs))
	for _, id := range poolIDs {
		if r.IsFit(id, scope) {
			kept = append(kept, id)
		}
	}
	return kept
}

// PruneExpired sweeps all expired marks. It returns how many scope entries
// were removed.
func (r *Registry) PruneExpired() int {
	r.mu.Lock()
	defer r.mu.Unlock()
	now := time.Now()
	removed := 0
	for poolID, byScope := range r.marks {
		for scope, entry := range byScope {
			if !entry.Until.After(now) {
				delete(byScope, scope)
				removed++
			}
		}
		if len(byScope) == 0 {
			delete(r.marks, poolID)
		}
	}
	return removed
}

// Snapshot returns the live (non-expired) marks, pruning expired entries
// from the registry as it reads so memory stays bounded.
func (r *Registry) Snapshot() map[string]map[string]Entry {
	r.mu.Lock()
	defer r.mu.Unlock()
	now := time.Now()
	out := make(map[string]map[string]Entry, len(r.marks))
	for poolID, byScope := range r.marks {
		kept := make(map[string]Entry, len(byScope))
		for scope, entry := range byScope {
			if entry.Until.After(now) {
				kept[scope] = entry
			} else {
				delete(byScope, scope)
			}
		}
		if len(kept) > 0 {
			out[poolID] = kept
		} else {
			delete(r.marks, poolID)
		}
	}
	return out
}

// Reset drops all marks (test helper; also used by the dashboard clear-all
// path through ClearAll).
func (r *Registry) Reset() {
	r.ClearAll("")
}

// Package-level helpers on the default registry, mirroring the MIBP module
// functions so call sites stay short.

// MarkUnfit records that poolID must not serve scope until the cooldown expires.
func MarkUnfit(poolID, scope, reason string) { Default.MarkUnfit(poolID, scope, reason) }

// Clear removes one mark (or every mark on the pool when scope is "").
func Clear(poolID, scope string) { Default.Clear(poolID, scope) }

// ClearAll removes every mark, or only one provider's when provider is set.
func ClearAll(provider string) { Default.ClearAll(provider) }

// IsFit reports whether poolID may serve scope right now.
func IsFit(poolID, scope string) bool { return Default.IsFit(poolID, scope) }

// FitIDs keeps only pool ids that are not in cooldown for the scope.
func FitIDs(poolIDs []string, scope string) []string { return Default.FitIDs(poolIDs, scope) }

// Snapshot returns the live (non-expired) marks.
func Snapshot() map[string]map[string]Entry { return Default.Snapshot() }

// SetEnabled turns fitness filtering on or off process-wide.
func SetEnabled(enabled bool) { Default.SetEnabled(enabled) }

// Reset clears every mark and re-enables filtering (tests only).
func Reset() { Default.Reset() }

// Enabled reports whether fitness filtering is active.
func Enabled() bool { return Default.Enabled() }

// PruneExpired sweeps all expired marks.
func PruneExpired() int { return Default.PruneExpired() }
