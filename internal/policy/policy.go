// 9RouterX — derived from the work of https://github.com/yanstd888/ — port and modifications by the maintainers — https://t.me/aiclub_id
// ZRouterX — fork of 9RouterX by yanstd888 (https://github.com/yanstd888/9routerx), maintained by zaiyin (https://github.com/zaiyin/zrouterx)
// Package policy resolves the effective policy for one API key: the reusable
// plan template assigned to the key, overlaid with the key's own columns.
//
// It exists so there is exactly ONE answer to "what limits does this key
// have?". The rate limiter reads RPM, TPM and concurrency from here instead of
// off the key's columns directly, and the model gate unions the plan's
// allowlist with the key's; a plan and a key override that were resolved
// independently would drift into two different answers for the same request.
//
// Precedence, least specific first:
//
//  1. the operator's global rate-limit default (supplied by the caller),
//  2. the plan assigned to the key,
//  3. the key's own column, when set (> 0 / non-empty).
//
// A key with no plan (`planId` empty) resolves to exactly what its columns
// say, so every key minted before this feature behaves as it did before.
package policy

import (
	"strings"

	"zrouterx/proxy/internal/db"
	"zrouterx/proxy/internal/models"
)

// PlanSource loads one plan by id. *db.Repo satisfies it.
type PlanSource interface {
	GetPlan(id string) (db.Plan, error)
}

// EffectivePolicy is the resolved policy for one API key.
//
// The budget fields (LimitMicros, LimitTokens, Period, AlertPct, HardCutoff)
// are carried here so the budget engine reads them from the same resolution
// the limiter uses; before the budget engine lands they are inert data.
type EffectivePolicy struct {
	PlanID string
	RPM    int
	TPM    int
	// Concurrency caps how many requests the key may have in flight.
	Concurrency int
	// RPH/RPD cap requests per hour / per day (Key Limits). They are
	// key-only: a plan template carries no hour/day columns, so there is
	// no plan layer to resolve them from — applyKeyOverrides is the only
	// source. Like RPM they are SPEED limits, enforced independently of
	// LimitKind: LimitKind picks which BUDGET (tokens/cost/requests) the
	// key is measured by, and a speed cap is not a budget, so choosing
	// "cost" never switches an RPH/RPD cap off.
	RPH int
	RPD int
	// QueueTimeoutMs is a per-key wait budget for a free concurrency slot.
	QueueTimeoutMs int
	// TokenQuota caps the key's cumulative prompt+completion tokens across
	// its lifetime. It is never inherited from a plan: a plan's LimitTokens
	// is a per-period budget, which is a different guarantee.
	TokenQuota int
	// RollingTokenQuota / RollingTokenQuotaWindow cap the key's
	// prompt+completion tokens over a SLIDING window ("24h" | "7d" |
	// "30d" | "all"). Key-only like TokenQuota: no plan layer carries a
	// rolling window, and a plan's per-period (calendar) budget is a
	// different guarantee. 0 / "" means "not set".
	RollingTokenQuota       int
	RollingTokenQuotaWindow string
	// LimitMicros is the per-period spend ceiling in USD micros (integer, so
	// no float rounding can let a key overdraw).
	LimitMicros int64
	// LimitTokens is the per-period token ceiling.
	LimitTokens int64
	// Period is the budget window: daily | weekly | monthly | total.
	Period string
	// AlertPct is the spend percentage at which a warning is raised.
	AlertPct int
	// HardCutoff refuses the request once the period budget is exhausted.
	HardCutoff bool
	// AllowedModels is the plan's model allowlist, if any. The model gate
	// unions it with the key's own allowlist.
	AllowedModels []string
}

// Resolve returns the effective policy for a key.
//
// A nil key resolves to the zero policy, and a nil PlanSource means the
// install has no plans wired, both of which leave the caller's global default
// in charge.
func Resolve(plans PlanSource, key *models.APIKey) EffectivePolicy {
	var out EffectivePolicy
	if key == nil {
		return out
	}
	applyPlan(&out, plans, key.PlanID)
	applyKeyOverrides(&out, key)
	return out
}

// applyPlan fills the policy from the key's plan.
//
// A failed or missing plan read degrades to "no plan" rather than failing the
// request: a broken policy read must not refuse traffic the key has always
// been allowed to send. The model allowlist makes the same choice.
func applyPlan(out *EffectivePolicy, plans PlanSource, planID *string) {
	if plans == nil || planID == nil {
		return
	}
	id := strings.TrimSpace(*planID)
	if id == "" {
		return
	}
	plan, err := plans.GetPlan(id)
	if err != nil {
		return
	}
	out.PlanID = plan.ID
	out.RPM = plan.RPMLimit
	out.TPM = plan.TPMLimit
	out.Concurrency = plan.ConcurrencyLimit
	out.LimitMicros = plan.LimitMicros
	out.LimitTokens = plan.LimitTokens
	out.Period = plan.Period
	out.AlertPct = plan.AlertPct
	out.HardCutoff = plan.HardCutoff
	out.AllowedModels = plan.AllowedModels
}

// applyKeyOverrides lets the key's own columns win where they are set.
//
// Only a positive value overrides: 0 means "not set" in every one of these
// columns, which is what keeps a plan from being silently flattened by a key
// that never configured the field.
func applyKeyOverrides(out *EffectivePolicy, key *models.APIKey) {
	if v := derefInt(key.RateLimitRPM); v > 0 {
		out.RPM = v
	}
	if v := derefInt(key.RateLimitTPM); v > 0 {
		out.TPM = v
	}
	if v := derefInt(key.RateLimitConcurrency); v > 0 {
		out.Concurrency = v
	}
	// Key Limits (requests/hour, requests/day): speed limits, resolved
	// here like RPM — a positive key column wins, 0 means "not set".
	// They deliberately ignore LimitKind (see the EffectivePolicy field
	// comment): a budget choice must never silently lift a speed cap.
	if v := derefInt(key.RateLimitRPH); v > 0 {
		out.RPH = v
	}
	if v := derefInt(key.RateLimitRPD); v > 0 {
		out.RPD = v
	}
	if v := derefInt(key.QueueTimeoutMs); v > 0 {
		out.QueueTimeoutMs = v
	}
	if v := derefInt(key.TokenQuota); v > 0 {
		out.TokenQuota = v
	}
	// Rolling token quota: a token budget over a sliding window, key-only
	// like the lifetime quota. A window without a quota (or the reverse)
	// resolves to "not set" — the engine needs both to enforce anything,
	// so a half-configured axis can never refuse traffic.
	if v := derefInt(key.RollingTokenQuota); v > 0 && key.RollingTokenQuotaWindow != "" {
		out.RollingTokenQuota = v
		out.RollingTokenQuotaWindow = key.RollingTokenQuotaWindow
	}
	if key.LimitMicros > 0 {
		out.LimitMicros = key.LimitMicros
	}
	if key.LimitTokens > 0 {
		out.LimitTokens = key.LimitTokens
	}
	if key.BudgetPeriod != "" {
		out.Period = key.BudgetPeriod
	}
	if key.AlertPct > 0 {
		out.AlertPct = key.AlertPct
	}
	if key.HardCutoff {
		out.HardCutoff = true
	}
}

// derefInt reads a nullable int column, treating nil as 0 ("not set").
func derefInt(v *int) int {
	if v == nil {
		return 0
	}
	return *v
}
