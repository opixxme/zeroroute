// 9RouterX — this file is part of a port maintained by https://github.com/yanstd888/ — https://t.me/aiclub_id
// ZRouterX — fork of 9RouterX by yanstd888 (https://github.com/yanstd888/9routerx), maintained by zaiyin (https://github.com/zaiyin/zrouterx)
package models

// Meta represents a key-value meta record.
type Meta struct {
	Key   string `json:"key"`
	Value string `json:"value"`
}

// Setting represents a single settings record.
type Setting struct {
	ID   int    `json:"id"`
	Data string `json:"data"` // JSON string representation of the settings data
}

// ProviderConnection represents an upstream provider connection.
type ProviderConnection struct {
	ID       string  `json:"id"`
	Provider string  `json:"provider"`
	AuthType string  `json:"authType"`
	Name     *string `json:"name,omitempty"`
	Email    *string `json:"email,omitempty"`
	Priority *int    `json:"priority,omitempty"`
	IsActive int     `json:"isActive"` // 0 or 1
	Data     string  `json:"data"`     // JSON string representing additional provider config
	// LastUsedAt / ConsecutiveUseCount back persistent round-robin. Upstream
	// keeps no in-memory rotation index: it sorts candidates by lastUsedAt and
	// writes the winner's stamp back (src/sse/services/auth.js:154-189), so the
	// rotation survives a restart and behaves the same in every process.
	LastUsedAt          *string `json:"lastUsedAt,omitempty"`
	ConsecutiveUseCount *int    `json:"consecutiveUseCount,omitempty"`
	DisabledReason      string  `json:"disabledReason,omitempty"`
	DisabledAt          string  `json:"disabledAt,omitempty"`
	CreatedAt           string  `json:"createdAt"`
	UpdatedAt           string  `json:"updatedAt"`
}

// ProviderNode represents a deployment node / executor config.
type ProviderNode struct {
	ID        string  `json:"id"`
	Type      *string `json:"type,omitempty"`
	Name      *string `json:"name,omitempty"`
	Data      string  `json:"data"` // JSON string representing node details
	CreatedAt string  `json:"createdAt"`
	UpdatedAt string  `json:"updatedAt"`
}

// ProxyPool represents a pool of proxies.
type ProxyPool struct {
	ID         string  `json:"id"`
	IsActive   int     `json:"isActive"` // 0 or 1
	TestStatus *string `json:"testStatus,omitempty"`
	Data       string  `json:"data"` // JSON string representing proxy credentials and checks
	CreatedAt  string  `json:"createdAt"`
	UpdatedAt  string  `json:"updatedAt"`
}

// APIKey represents a client-facing authorization key.
type APIKey struct {
	ID        string  `json:"id"`
	Key       string  `json:"key"`
	Name      *string `json:"name,omitempty"`
	MachineID *string `json:"machineId,omitempty"`
	IsActive  int     `json:"isActive"` // 0 or 1
	CreatedAt string  `json:"createdAt"`
	// F-1 Rate Limiting
	RateLimitRPM         *int `json:"rateLimitRpm,omitempty"`
	RateLimitTPM         *int `json:"rateLimitTpm,omitempty"`
	RateLimitConcurrency *int `json:"rateLimitConcurrency,omitempty"`
	// Key Limits (per-key rate limits for reselling): requests per hour and
	// per day, enforced by the same in-memory sliding windows as RPM. 0/nil
	// = unlimited. These are SPEED limits, not budgets: they are enforced
	// independently of LimitKind (see policy.Resolve), so a key measured by
	// cost still cannot burst past its requests/hour cap.
	RateLimitRPH *int `json:"rateLimitRph,omitempty"`
	RateLimitRPD *int `json:"rateLimitRpd,omitempty"`
	// F-1b Budget & queue. TokenQuota caps the key's cumulative
	// prompt+completion tokens across its lifetime (0 = unlimited).
	// QueueTimeoutMs is how long a request waits for a free concurrency slot
	// before it is refused; 0 falls back to the server default.
	TokenQuota     *int `json:"tokenQuota,omitempty"`
	QueueTimeoutMs *int `json:"queueTimeoutMs,omitempty"`
	// Rolling token quota (9Router Pro Priority 2): a token budget over a
	// SLIDING window — "24h" | "7d" | "30d" | "all" — measured from the
	// usageHistory ledger like tokenQuota, but bounded by now-window
	// instead of by lifetime. "all" is the All-time window: the same
	// measurement as tokenQuota under its own reset mark
	// (rollingQuotaResetId), so resetting it never forgives the lifetime
	// quota. 0 / "" means "not set". When both this and tokenQuota are
	// set, the stricter one wins: the lifetime gate runs first (403) and
	// this gate second (429). Enforced only when the key's effective
	// limitKind enforces tokens, like tokenQuota.
	RollingTokenQuota       *int   `json:"rollingTokenQuota,omitempty"`
	RollingTokenQuotaWindow string `json:"rollingTokenQuotaWindow,omitempty"`
	// F-6 Argon2id hashing
	KeyHash    *string `json:"keyHash,omitempty"`
	LookupHash *string `json:"lookupHash,omitempty"`
	KeyDisplay *string `json:"keyDisplay,omitempty"`
	// F-14 Time-limit + resale metadata
	ExpiresAt  *string `json:"expiresAt,omitempty"`
	LastUsedAt *string `json:"lastUsedAt,omitempty"`
	UsedCount  *int    `json:"usedCount,omitempty"`
	Metadata   *string `json:"metadata,omitempty"`
	// F-3 Plans: id of the reusable policy template this key inherits from.
	// Empty means no plan; plan values are defaults the key can override.
	PlanID *string `json:"planId,omitempty"`
	// F-2 Budget: per-period spend ceiling. LimitMicros is USD micros and
	// LimitTokens is prompt+completion tokens, both measured over BudgetPeriod
	// (daily|weekly|monthly|total). AlertPct is the spend percentage at which
	// a warning header is raised and HardCutoff refuses with 402 once the
	// period budget is spent. 0/"" means "not set", which leaves the plan's
	// value in charge.
	LimitMicros  int64  `json:"limitMicros,omitempty"`
	LimitTokens  int64  `json:"limitTokens,omitempty"`
	BudgetPeriod string `json:"budgetPeriod,omitempty"`
	AlertPct     int    `json:"alertPct,omitempty"`
	HardCutoff   bool   `json:"hardCutoff,omitempty"`
	// serenhope per-key governance columns (port(serenhope), apiKeysRepo.js).
	// DailyCostLimit is a USD-per-UTC-day ceiling on the key's spend; CostSpent
	// accumulates the realized cost under CostDay, the UTC date the spend
	// belongs to (a stale CostDay reads as zero spend — the reset is lazy).
	// IPWhitelist is a JSON array of IP/CIDR strings that may use the key
	// (empty allows every address), SystemPrompt is injected per request on
	// the client's wire format, and Permissions is a JSON object naming the
	// endpoint families the key may call. RequestLimit caps requests per
	// RequestResetInterval minutes with UsedRequests/RequestResetAt tracking
	// the counter and its window; a zero interval means the cap is lifetime.
	DailyCostLimit float64 `json:"dailyCostLimit,omitempty"`
	CostSpent      float64 `json:"costSpent,omitempty"`
	CostDay        string  `json:"costDay,omitempty"`
	IPWhitelist    string  `json:"ipWhitelist,omitempty"`
	SystemPrompt   string  `json:"systemPrompt,omitempty"`
	Permissions    string  `json:"permissions,omitempty"`
	// VansRouter ACL (allowedProviders/allowedCombos/allowedKinds): JSON
	// arrays naming what the key may call. "" means unrestricted — every key
	// written before these columns existed keeps working. "[]" means nothing
	// is allowed.
	AllowedProviders     string `json:"allowedProviders,omitempty"`
	AllowedCombos        string `json:"allowedCombos,omitempty"`
	AllowedKinds         string `json:"allowedKinds,omitempty"`
	RequestLimit         int64  `json:"requestLimit,omitempty"`
	UsedRequests         int64  `json:"usedRequests,omitempty"`
	RequestResetInterval int    `json:"requestResetInterval,omitempty"`
	RequestResetAt       string `json:"requestResetAt,omitempty"`
	// LimitKind names the single budget this key is measured by
	// (port(serenhope) limitKind): tokens (the lifetime tokenQuota), cost
	// (the USD-per-UTC-day dailyCostLimit), or requests (the per-interval
	// requestLimit). All three numbers stay stored so switching back loses
	// nothing, but only the selected one is enforced — a stale, exhausted
	// cap of another kind never blocks the key. "" means the operator has
	// not chosen one: the key keeps the legacy behaviour where EVERY
	// configured cap is enforced, so a key written before this column
	// existed — or a key that already has a request/token cap — loses
	// none of its limits until a kind is picked. (A single-kind default
	// of "cost" would have silently un-enforced those caps; the
	// pre-existing request-cap tests pin the legacy behaviour.)
	LimitKind LimitKind `json:"limitKind,omitempty"`
}

// LimitKind is the closed set of per-key budget units.
type LimitKind string

const (
	// LimitKindTokens measures the key in prompt+completion tokens
	// (the lifetime tokenQuota gate).
	LimitKindTokens LimitKind = "tokens"
	// LimitKindCost measures the key in USD per UTC day (the
	// dailyCostLimit gate). This is the kind the dashboard offers first
	// for a new key; it is NOT the enforcement default — see
	// EffectiveLimitKind.
	LimitKindCost LimitKind = "cost"
	// LimitKindRequests measures the key in calls per reset interval
	// (the requestLimit gate).
	LimitKindRequests LimitKind = "requests"
)

// IsValidLimitKind reports whether s names one of the three budget units.
func IsValidLimitKind(s string) bool {
	switch LimitKind(s) {
	case LimitKindTokens, LimitKindCost, LimitKindRequests:
		return true
	default:
		return false
	}
}

// EffectiveLimitKind resolves the budget a key is measured by. A valid
// stored value passes through; an empty or unknown one resolves to "" —
// "not chosen" — which every gate reads as the legacy behaviour (all
// configured caps enforced), never as one kind silently standing in for
// the others. An unknown value resolves the same way on purpose: a
// foreign backup that carries a kind this build does not know must fail
// toward enforcing more, not less.
func EffectiveLimitKind(k *APIKey) LimitKind {
	if k == nil {
		return ""
	}
	if IsValidLimitKind(string(k.LimitKind)) {
		return k.LimitKind
	}
	return ""
}

// Enforces reports whether a key measured by kind is gated by the given
// budget. An empty kind ("not chosen", see EffectiveLimitKind) enforces
// every configured cap, exactly as keys behaved before the column
// existed; a chosen kind enforces only itself.
func (k LimitKind) Enforces(gate LimitKind) bool {
	return k == "" || k == gate
}

// Combo represents a multi-model routing combinated alias.
type Combo struct {
	ID        string  `json:"id"`
	Name      string  `json:"name"`
	Kind      *string `json:"kind,omitempty"`
	Models    string  `json:"models"`   // JSON string representing model selection details
	Strategy  string  `json:"strategy"` // routing strategy: "fallback", "round-robin", "capacity", "fusion"
	CreatedAt string  `json:"createdAt"`
	UpdatedAt string  `json:"updatedAt"`
	// MatchRules is the raw JSON of the combo's smart rules. Empty means the
	// combo has none, which is every combo written before the feature.
	MatchRules string `json:"matchRules,omitempty"`
	// AutoMembers is derived, never stored: the models the rules currently
	// own. The dashboard badges them so an operator can tell a managed member
	// from one they pinned by hand.
	AutoMembers []string `json:"autoMembers,omitempty"`
	// Families is derived, never stored (N9): the distinct model families in
	// ladder order. CrossFamily flags a ladder that mixes them — fallbacks
	// that cross a family behave differently (tokenizer, prompt cache,
	// capability set), and the editor surfaces that before it bites.
	Families    []string `json:"families,omitempty"`
	CrossFamily bool     `json:"crossFamily,omitempty"`
	// BudgetLimitMicros is the combo's spend ceiling for one budget period,
	// in USD micros; zero means unbounded, which is every combo written
	// before the feature. BudgetPeriod names the window (budget package
	// periods) and only matters while the ceiling is armed.
	BudgetLimitMicros int64  `json:"budgetLimitMicros,omitempty"`
	BudgetPeriod      string `json:"budgetPeriod,omitempty"`
}

// DashboardToken is one operator-minted dashboard access token (N5 RBAC).
// The hashes never leave the database: ListDashboardTokens projects the
// public fields only, and the plaintext is shown exactly once, at mint time.
type DashboardToken struct {
	ID         string `json:"id"`
	Name       string `json:"name"`
	Scope      string `json:"scope"`
	CreatedAt  string `json:"createdAt"`
	LastUsedAt string `json:"lastUsedAt,omitempty"`
	RevokedAt  string `json:"revokedAt,omitempty"`
}

// KV represents a scoped key-value store entry.
type KV struct {
	Scope string `json:"scope"`
	Key   string `json:"key"`
	Value string `json:"value"`
}

// UsageHistory represents logged usage metrics for a request.
type UsageHistory struct {
	ID               int64   `json:"id"`
	Timestamp        string  `json:"timestamp"`
	Provider         *string `json:"provider,omitempty"`
	Model            *string `json:"model,omitempty"`
	ConnectionID     *string `json:"connectionId,omitempty"`
	APIKey           *string `json:"apiKey,omitempty"`
	Endpoint         *string `json:"endpoint,omitempty"`
	PromptTokens     int     `json:"promptTokens"`
	CompletionTokens int     `json:"completionTokens"`
	Cost             float64 `json:"cost"`
	Status           *string `json:"status,omitempty"`
	Tokens           *string `json:"tokens,omitempty"` // JSON metadata on pricing / raw details
	Meta             *string `json:"meta,omitempty"`   // Extra metadata JSON
}

// UsageDaily represents aggregated usage per day.
type UsageDaily struct {
	DateKey string `json:"dateKey"`
	Data    string `json:"data"` // JSON string representing daily stats details
}

// RequestDetail represents the cached payload/response logs of requests.
type RequestDetail struct {
	ID           string  `json:"id"`
	Timestamp    string  `json:"timestamp"`
	Provider     *string `json:"provider,omitempty"`
	Model        *string `json:"model,omitempty"`
	ConnectionID *string `json:"connectionId,omitempty"`
	Status       *string `json:"status,omitempty"`
	Data         string  `json:"data"` // JSON representation of request/response payload
}
