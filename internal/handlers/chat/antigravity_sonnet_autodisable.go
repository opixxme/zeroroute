// 9RouterX — this file is part of a port maintained by https://github.com/yanstd888/ — https://t.me/aiclub_id
// ZRouterX — fork of 9RouterX by yanstd888 (https://github.com/yanstd888/9routerx), maintained by zaiyin (https://github.com/zaiyin/zrouterx)
package chat

import (
	"sync/atomic"
	"time"

	"zrouterx/proxy/internal/translator"
)

// antigravitySonnet46ModelKey is the model whose quota n9router watches for
// its auto-disable (SONNET_46_MODEL_KEY in src/mitm/tokenPool.js).
const antigravitySonnet46ModelKey = "claude-sonnet-4-6"

// antigravitySonnetZeroAutoDisable arms the Sonnet 4.6 auto-off (port of
// n9router's autoDisableAccountIfSonnetQuotaZero). OFF by default: an account
// is never auto-disabled unless the operator turns the switch on in the
// dashboard. Re-enable is the manual account toggle, as usual.
var antigravitySonnetZeroAutoDisable = atomic.Bool{}

// SetAntigravitySonnetZeroAutoDisable applies the stored setting.
func SetAntigravitySonnetZeroAutoDisable(enabled bool) {
	antigravitySonnetZeroAutoDisable.Store(enabled)
}

func antigravitySonnetZeroAutoDisableEnabled() bool {
	return antigravitySonnetZeroAutoDisable.Load()
}

// IsAntigravitySonnetQuotaZero reports whether the cached quota for
// connectionID says Claude Sonnet 4.6 is at 0% — the signal n9router uses to
// auto-disable the account. It only answers true when the account's roster is
// known to serve Sonnet 4.6 (an unknown roster is NOT enough: a destructive
// action must not rest on the lenient default IsAntigravityModelServed
// applies to fresh accounts), and only on genuine quota readings: a 0% entry
// written by the optimistic strike-breaker is a 15-minute suspicion, not a
// drained quota, and must never disable the account.
func IsAntigravitySonnetQuotaZero(connectionID string) bool {
	if connectionID == "" {
		return false
	}
	// Roster must be known and list Sonnet 4.6 (or its synonym).
	agRosterMu.RLock()
	roster, rosterKnown := agRosterCache[connectionID]
	agRosterMu.RUnlock()
	if !rosterKnown || len(roster) == 0 {
		return false
	}
	served := false
	if _, ok := roster[antigravitySonnet46ModelKey]; ok {
		served = true
	} else if canonical, exists := translator.AntigravityModelSynonyms[antigravitySonnet46ModelKey]; exists {
		_, served = roster[canonical]
	}
	if !served {
		return false
	}
	now := time.Now().UTC()

	agQuotaMu.RLock()
	modelsMap, ok := agQuotaCache[connectionID]
	agQuotaMu.RUnlock()
	if !ok || len(modelsMap) == 0 {
		return false
	}

	// Per-model entry (plus synonym): exhausted only when the reading is
	// genuine — an active strike block for the same key means the 0% came
	// from the strike-breaker, not from the quota RPC.
	checkModels := []string{antigravitySonnet46ModelKey}
	if canonical, exists := translator.AntigravityModelSynonyms[antigravitySonnet46ModelKey]; exists && canonical != antigravitySonnet46ModelKey {
		checkModels = append(checkModels, canonical)
	}
	for _, m := range checkModels {
		if q, exists := modelsMap[m]; exists && quotaEntryExhausted(q, now) && !isAntigravityStrikeBlocked(connectionID, m, now) {
			return true
		}
	}

	// Family weekly + 5h-session buckets: for claude- models these are the
	// Sonnet quota (the same keys IsAntigravityModelBlocked consults).
	// Strike blocks never touch weekly keys, so no exclusion is needed here.
	for _, key := range []string{"claude_gpt_weekly", "claude_gpt_session"} {
		if q, exists := modelsMap[key]; exists && quotaEntryExhausted(q, now) {
			return true
		}
	}
	return false
}

// isAntigravityStrikeBlocked reports whether connectionID|model is inside an
// active optimistic strike block.
func isAntigravityStrikeBlocked(connectionID, model string, now time.Time) bool {
	agStrikeMu.Lock()
	defer agStrikeMu.Unlock()
	blockUntil, ok := agStrikeBlocks[connectionID+"|"+model]
	return ok && blockUntil.After(now)
}
