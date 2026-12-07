// 9RouterX — derived from the work of https://github.com/yanstd888/ — port and modifications by the maintainers — https://t.me/aiclub_id
// ZRouterX — fork of 9RouterX by yanstd888 (https://github.com/yanstd888/9routerx), maintained by zaiyin (https://github.com/zaiyin/zrouterx)
// Package quota enforces a rolling token quota for one API key.
//
// Audit (2026-12-07) — what already existed, not duplicated:
//
//   - BudgetPeriod (internal/budget) is CALENDAR, not rolling: daily starts at
//     local midnight, weekly on Monday, monthly on the 1st (ResolveWindow).
//     It is pinned by the budget tests and the F-2 behaviour, so it is left
//     exactly as it is. This package is the separate rolling mechanism Pro
//     describes: a window that slides from now (24h / 7d / 30d / All-time),
//     so a token spent 25 hours ago stops counting against a 24h quota
//     without waiting for midnight.
//   - TokenQuota (models.APIKey) is a LIFETIME ceiling measured from the
//     usageHistory ledger since the key's quotaResetId mark. A rolling quota
//     with window "all" is the same measurement with its own reset mark
//     (rollingQuotaResetId), so resetting the rolling window never forgives
//     the lifetime quota and vice versa. When both are set, the stricter
//     one wins: the lifetime gate runs first (403) and the rolling gate
//     second (429), and either refusal stops the request.
//   - limitKind selects which BUDGET a key is measured by (tokens / cost /
//     requests). A rolling quota is a token budget, so like the lifetime
//     quota it is enforced only when the key's effective limitKind enforces
//     tokens ("" legacy = enforced, "tokens" = enforced, "cost" or
//     "requests" = not enforced). It is NOT a speed limit like RPH/RPD,
//     which ignore limitKind.
//
// Measurement source: the usageHistory ledger, the same rows the lifetime
// quota and the per-period budget read (prompt+completion tokens per row,
// attributed by the client key's masked form in clientKey plus the raw and
// masked spellings in apiKey). Only tokens the ledger holds are counted —
// which is, in practice, the upstream-reported usage when the upstream
// reported one. The one honest divergence from Pro's "only upstream-reported
// tokens count": handlers/chat/usage.go fills a missing upstream usage with
// a character-count estimate (request/response chars / 4) before the row is
// written, so the ledger cannot tell a reported count from an estimated one
// and the rolling quota counts both, exactly as the lifetime quota and the
// budget already do. Splitting the two would need a new ledger flag; the
// quota here deliberately does not invent one.
//
// Fail-open: a key with no rolling quota configured costs one short-circuit
// and no database read. A read failure, a missing reader, or an unknown
// window also lets the request through — a storage blip must not lock a key
// out of a service it has always been able to call, and the ceiling is a
// spend cap rather than an access grant. The same fail-open choice the
// lifetime quota and the budget make.
package quota

import (
	"context"
	"time"
)

// Window is one rolling window. The four values are the ones the dashboard
// offers and the policy handler validates, so a key cannot name a window
// the engine does not know.
type Window = string

const (
	// Window24h counts tokens spent in the last 24 hours.
	Window24h = "24h"
	// Window7d counts tokens spent in the last 7 days.
	Window7d = "7d"
	// Window30d counts tokens spent in the last 30 days.
	Window30d = "30d"
	// WindowAll counts tokens spent since the key's rolling reset mark (or
	// its whole life when never reset): the All-time window, i.e. the
	// tokenQuota lifetime measurement under its own reset mark.
	WindowAll = "all"
)

// IsValidWindow reports whether s names one of the four rolling windows.
func IsValidWindow(s string) bool {
	switch s {
	case Window24h, Window7d, Window30d, WindowAll:
		return true
	default:
		return false
	}
}

// Duration is how far back a window reaches from now. All-time has no
// length: it is unbounded, and its reset is the operator's Reset button,
// not the clock.
func Duration(window Window) (time.Duration, bool) {
	switch window {
	case Window24h:
		return 24 * time.Hour, true
	case Window7d:
		return 7 * 24 * time.Hour, true
	case Window30d:
		return 30 * 24 * time.Hour, true
	case WindowAll:
		return 0, true
	default:
		return 0, false
	}
}

// Resolved is the [since, now) interval a window covers, plus the instant
// it next rolls. Since is empty for All-time (unbounded); ResetAt is zero
// there, because waiting does not help an All-time quota — only a reset or
// a raised ceiling does.
type Resolved struct {
	Since   string
	ResetAt time.Time
}

// ResolveWindow maps a window onto the interval it covers, measured from
// now. An unknown window resolves to zero values, and Check treats that as
// "not configured" (fail-open) rather than guessing a length.
func ResolveWindow(window Window, now time.Time) Resolved {
	d, ok := Duration(window)
	if !ok {
		return Resolved{}
	}
	if d == 0 {
		return Resolved{}
	}
	return Resolved{
		Since:   now.Add(-d).UTC().Format(time.RFC3339),
		ResetAt: now.Add(d),
	}
}

// Reader is the ledger read the engine needs. *db.Repo satisfies it: it
// resolves the key's rolling reset mark itself, so the caller never has to
// know which mark a window is measured from. The mark is resolved by key
// ID, not by secret: a hashed row holds no plaintext to match on, so a
// lookup by secret would find no mark and silently measure from the key's
// whole life — exactly the reset the operator just pressed being ignored.
type Reader interface {
	// RollingTokensForKey sums one key's prompt+completion tokens inside
	// the window. since is the RFC3339 floor from ResolveWindow ("" reads
	// the whole ledger); includeCarryover adds the prune carryover, which
	// only the All-time window does — pruned rows have no timestamp left,
	// so their age inside a 24h/7d/30d window is unknowable and they must
	// not count there.
	RollingTokensForKey(ctx context.Context, keyID, rawKey, since string, includeCarryover bool) (int64, error)
}

// Decision is what the engine concluded about one request.
type Decision struct {
	// Refuse is true when the request must not be served.
	Refuse bool
	// Used is what was measured inside the window, for the refusal body.
	Used int64
	// Quota is the configured ceiling, for the same.
	Quota int64
	// Window is the window that refused, for the same.
	Window Window
	// ResetAt is when the window rolls, for Retry-After. Zero for an
	// All-time quota, where waiting does not help.
	ResetAt time.Time
}

// Check measures one key's spend inside its rolling window and decides
// whether the request may proceed.
//
// A key with no quota configured returns an empty decision without touching
// the database. A read failure returns an empty decision too (fail-open):
// reporting zero spend for a key that has spent its budget would refuse
// nothing, and reporting zero for a key that has spent nothing would refuse
// everything — so the caller decides nothing from a failed read, and the
// request goes through.
func Check(ctx context.Context, r Reader, keyID, rawKey string, quota int64, window Window, now time.Time) Decision {
	if quota <= 0 || rawKey == "" || r == nil {
		return Decision{}
	}
	resolved := ResolveWindow(window, now)
	if !IsValidWindow(window) {
		return Decision{}
	}
	used, err := r.RollingTokensForKey(ctx, keyID, rawKey, resolved.Since, window == WindowAll)
	if err != nil {
		return Decision{}
	}
	if used < quota {
		return Decision{Used: used, Quota: quota, Window: window, ResetAt: resolved.ResetAt}
	}
	return Decision{Refuse: true, Used: used, Quota: quota, Window: window, ResetAt: resolved.ResetAt}
}
