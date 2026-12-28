// 9RouterX — derived from the work of https://github.com/yanstd888/ — port and modifications by the maintainers — https://t.me/aiclub_id
// ZRouterX — fork of 9RouterX by yanstd888 (https://github.com/yanstd888/9routerx), maintained by zaiyin (https://github.com/zaiyin/zrouterx)
package dashboard

import (
	json "encoding/json/v2"
	"errors"
	"io"
	"net/http"
	"strings"

	"zrouterx/proxy/internal/db"
	"zrouterx/proxy/internal/handlerutil"
	"zrouterx/proxy/internal/keikey"
	"zrouterx/proxy/internal/models"
	quotaengine "zrouterx/proxy/internal/quota"
)

// HandleUpdateApiKey handles PUT /api/keys/{id}.
//
// It applies a partial update to the per-key governance columns: rate limits,
// expiry, resale metadata and the key's display name. Every field is a pointer
// so an omitted field is left alone rather than silently reset to zero — an
// operator editing only the expiry must not wipe the rate limits.
//
// The secret is not reachable from here: the key is an argon2id verifier plus
// a lookup hash, and there is no field that reads or rewrites them.

// maxAPIKeyNameLen bounds the operator-facing key name. The name is echoed in
// every /api/keys response and rendered in the dashboard list, so a pasted
// megabyte would ride along on each call.
const maxAPIKeyNameLen = 200

// apiKeyUpdateRequest is the partial-update body of PUT /api/keys/{id}
// (and of PATCH /api/keys/bulk, which applies one body to many keys).
// Every field is a pointer so an omitted field leaves the stored value
// alone; an explicit zero/"" is a deliberate "disable this axis". The
// secret is not reachable from here: there is no field that reads or
// rewrites the key material, the verifier or the lookup hash.
type apiKeyUpdateRequest struct {
	RateLimitRPM         *int `json:"rateLimitRpm"`
	RateLimitTPM         *int `json:"rateLimitTpm"`
	RateLimitConcurrency *int `json:"rateLimitConcurrency"`
	// Key Limits: requests per hour / per day. Same pointer rule as the
	// other caps: omitted leaves the stored value alone, an explicit 0
	// disables the axis.
	RateLimitRPH *int `json:"rateLimitRph"`
	RateLimitRPD *int `json:"rateLimitRpd"`
	TokenQuota   *int `json:"tokenQuota"`
	// Rolling token quota (9Router Pro Priority 2): a token budget over a
	// sliding window. Pointers like every field above: omitted leaves the
	// stored value alone, an explicit 0 / "" disables the axis.
	RollingTokenQuota       *int    `json:"rollingTokenQuota"`
	RollingTokenQuotaWindow *string `json:"rollingTokenQuotaWindow"`
	QueueTimeoutMs          *int    `json:"queueTimeoutMs"`
	// F-2 per-period budget. Pointers so an omitted field leaves the
	// stored value alone; an explicit 0 / "" is a deliberate "disable this
	// axis", which is what the dashboard sends when the operator blanks
	// the field.
	LimitMicros  *int64  `json:"limitMicros"`
	LimitTokens  *int64  `json:"limitTokens"`
	BudgetPeriod *string `json:"budgetPeriod"`
	AlertPct     *int    `json:"alertPct"`
	HardCutoff   *bool   `json:"hardCutoff"`
	ExpiresAt    *string `json:"expiresAt"`
	Metadata     *string `json:"metadata"`
	// F-3: the reusable policy template this key inherits from. Pointer so
	// an omitted field leaves the assignment alone; an empty string is a
	// deliberate "detach from the plan".
	PlanID *string `json:"planId"`
	// Renaming a key. `name` is a pointer so an omitted field leaves the
	// stored name alone; an empty string is a deliberate "clear the name",
	// which is what the dashboard's edit dialog sends when the operator
	// blanks the field.
	Name *string `json:"name"`
	// Model access, in the shape the Node dashboard sends: an object, not
	// the flat `models` list. Omitted leaves the stored allowlist alone;
	// present is validated and written whole (see apikeys_access.go).
	Access *keyAccessInput `json:"access"`
	// serenhope per-key governance (port(serenhope)). Pointers like every
	// field above: an omitted field leaves the stored value alone, an
	// explicit zero/"" is a deliberate "disable this axis".
	DailyCostLimit *float64 `json:"dailyCostLimit"`
	IPWhitelist    *string  `json:"ipWhitelist"`
	SystemPrompt   *string  `json:"systemPrompt"`
	Permissions    *string  `json:"permissions"`
	// VansRouter ACL lists (port). Same pointer rule: omitted leaves the
	// stored list alone, "" is a deliberate "unrestricted", a JSON array
	// restricts. Validated as JSON arrays before the first write.
	AllowedProviders     *string `json:"allowedProviders"`
	AllowedCombos        *string `json:"allowedCombos"`
	AllowedKinds         *string `json:"allowedKinds"`
	RequestLimit         *int64  `json:"requestLimit"`
	RequestResetInterval *int    `json:"requestResetInterval"`
	// limitKind names the single budget the key is measured by
	// (port(serenhope)): tokens, cost or requests. A pointer like every
	// field above: omitted leaves the stored kind alone, an explicit
	// value switches the enforced budget (the other caps stay stored).
	LimitKind *string `json:"limitKind"`
}

// apiKeyUpdateOutcome is what a successful applyApiKeyUpdate applied, so
// the single-key handler can answer with the same shape it always did.
type apiKeyUpdateOutcome struct {
	PlanID         string
	LimitKind      string
	RPM            int
	TPM            int
	Concurrency    int
	RPH            int
	RPD            int
	TokenQuota     int
	RollingQuota   int
	RollingWindow  string
	QueueTimeoutMs int
}

// HandleUpdateApiKey handles PUT /api/keys/{id}, a partial update: an omitted
// field is left as stored rather than reset.
//
// The secret is not reachable from here: the key is an argon2id verifier plus
// a lookup hash, and there is no field that reads or rewrites them.
func (h *DashboardHandler) HandleUpdateApiKey(w http.ResponseWriter, r *http.Request) {
	id := getURLParam(r, "id")
	if id == "" {
		handlerutil.WriteJSONError(w, http.StatusBadRequest, "missing apiKey id")
		return
	}

	body, err := io.ReadAll(r.Body)
	if err != nil {
		handlerutil.WriteJSONError(w, http.StatusBadRequest, "failed to read body")
		return
	}
	defer r.Body.Close()

	var req apiKeyUpdateRequest
	if len(body) > 0 {
		if err := json.Unmarshal(body, &req); err != nil {
			handlerutil.WriteJSONError(w, http.StatusBadRequest, "invalid JSON")
			return
		}
	}

	existing, err := h.Repo.GetApiKeyByID(id)
	if err != nil {
		handlerutil.WriteJSONError(w, http.StatusInternalServerError, err.Error())
		return
	}
	if existing == nil {
		handlerutil.WriteJSONError(w, http.StatusNotFound, "api key not found")
		return
	}

	outcome, status, err := h.applyApiKeyUpdate(r, id, req, existing)
	if err != nil {
		handlerutil.WriteJSONError(w, status, err.Error())
		return
	}
	handlerutil.WriteJSON(w, http.StatusOK, map[string]any{
		"status":                  "ok",
		"id":                      id,
		"planId":                  outcome.PlanID,
		"limitKind":               outcome.LimitKind,
		"rollingTokenQuotaWindow": outcome.RollingWindow,
		"limits": map[string]int{
			"rpm": outcome.RPM, "tpm": outcome.TPM, "concurrency": outcome.Concurrency,
			"rph": outcome.RPH, "rpd": outcome.RPD,
			"tokenQuota": outcome.TokenQuota, "rollingTokenQuota": outcome.RollingQuota, "queueTimeoutMs": outcome.QueueTimeoutMs,
		},
	})
}

// applyApiKeyUpdate applies one partial-update body to one already-loaded
// key: every field is validated before the first write, the merged values
// are written, the audit entry is recorded and the auth cache is
// invalidated. It is shared by PUT /api/keys/{id} and PATCH /api/keys/bulk
// so a bulk edit cannot drift from the single-key rules (the bulk caller
// loads its keys in one batched read and passes each row in).
//
// On failure it returns the HTTP status the caller should answer with and
// the message for it; the row is left exactly as it was, because validation
// runs before any write.
func (h *DashboardHandler) applyApiKeyUpdate(r *http.Request, id string, req apiKeyUpdateRequest, existing *models.APIKey) (*apiKeyUpdateOutcome, int, error) {
	// A limit is only meaningful when it is a whole non-negative number; a
	// negative value would read as "unlimited" in the limiter while looking
	// like a configured limit in the dashboard.
	rpm, err := mergeLimit(req.RateLimitRPM, existing.RateLimitRPM)
	if err != nil {
		return nil, http.StatusBadRequest, errors.New("rateLimitRpm: " + err.Error())
	}
	tpm, err := mergeLimit(req.RateLimitTPM, existing.RateLimitTPM)
	if err != nil {
		return nil, http.StatusBadRequest, errors.New("rateLimitTpm: " + err.Error())
	}
	conc, err := mergeLimit(req.RateLimitConcurrency, existing.RateLimitConcurrency)
	if err != nil {
		return nil, http.StatusBadRequest, errors.New("rateLimitConcurrency: " + err.Error())
	}
	rph, err := mergeLimit(req.RateLimitRPH, existing.RateLimitRPH)
	if err != nil {
		return nil, http.StatusBadRequest, errors.New("rateLimitRph: " + err.Error())
	}
	rpd, err := mergeLimit(req.RateLimitRPD, existing.RateLimitRPD)
	if err != nil {
		return nil, http.StatusBadRequest, errors.New("rateLimitRpd: " + err.Error())
	}
	quota, err := mergeLimit(req.TokenQuota, existing.TokenQuota)
	if err != nil {
		return nil, http.StatusBadRequest, errors.New("tokenQuota: " + err.Error())
	}
	// Rolling token quota (9Router Pro Priority 2). The same merge rule as
	// the rate limits: an omitted field keeps what is stored, an explicit
	// zero clears the ceiling. The window is validated against the four
	// windows the engine resolves, so a typo cannot silently fail-open —
	// the engine would otherwise read a misconfigured key as unmetered.
	// A quota without a window (or the reverse) resolves to "not set" in
	// policy.Resolve, so a half-configured axis can never refuse traffic.
	rollingQuota, err := mergeLimit(req.RollingTokenQuota, existing.RollingTokenQuota)
	if err != nil {
		return nil, http.StatusBadRequest, errors.New("rollingTokenQuota: " + err.Error())
	}
	rollingWindow := existing.RollingTokenQuotaWindow
	if req.RollingTokenQuotaWindow != nil {
		rollingWindow = strings.TrimSpace(*req.RollingTokenQuotaWindow)
		if rollingWindow != "" && !quotaengine.IsValidWindow(rollingWindow) {
			return nil, http.StatusBadRequest, errors.New("rollingTokenQuotaWindow: must be 24h, 7d, 30d or all")
		}
	}
	queueMs, err := mergeLimit(req.QueueTimeoutMs, existing.QueueTimeoutMs)
	if err != nil {
		return nil, http.StatusBadRequest, errors.New("queueTimeoutMs: " + err.Error())
	}
	// Per-period budget. The same merge rule as the rate limits: an omitted
	// field keeps what is stored, an explicit zero clears that axis. The
	// period is validated against the four windows the engine resolves, so a
	// typo cannot silently fall back to monthly — the engine's own fallback
	// would otherwise make a misconfigured key look correctly configured.
	budgetMicros := existing.LimitMicros
	if req.LimitMicros != nil {
		if *req.LimitMicros < 0 {
			return nil, http.StatusBadRequest, errors.New("limitMicros: must be zero or a positive amount")
		}
		budgetMicros = *req.LimitMicros
	}
	budgetTokens := existing.LimitTokens
	if req.LimitTokens != nil {
		if *req.LimitTokens < 0 {
			return nil, http.StatusBadRequest, errors.New("limitTokens: must be zero or a positive count")
		}
		budgetTokens = *req.LimitTokens
	}
	budgetPeriod := existing.BudgetPeriod
	if req.BudgetPeriod != nil {
		budgetPeriod = strings.TrimSpace(*req.BudgetPeriod)
		if budgetPeriod != "" && !db.IsValidPlanPeriod(budgetPeriod) {
			return nil, http.StatusBadRequest, errors.New("budgetPeriod: must be daily, weekly, monthly or total")
		}
	}
	alertPct := existing.AlertPct
	if req.AlertPct != nil {
		if *req.AlertPct < 0 || *req.AlertPct > 100 {
			return nil, http.StatusBadRequest, errors.New("alertPct: must be between 0 and 100")
		}
		alertPct = *req.AlertPct
	}
	hardCutoff := existing.HardCutoff
	if req.HardCutoff != nil {
		hardCutoff = *req.HardCutoff
	}

	// Every field is validated before the first write, so a refused request
	// leaves the row exactly as it was instead of applying the fields that
	// happened to be checked first.
	expiresAt := ""
	if req.ExpiresAt != nil {
		expiresAt = strings.TrimSpace(*req.ExpiresAt)
		if err := validateAPIKeyExpiry(expiresAt); err != nil {
			return nil, http.StatusBadRequest, errors.New(err.Error())
		}
	}
	meta := ""
	if req.Metadata != nil {
		meta = strings.TrimSpace(*req.Metadata)
		if err := validateAPIKeyMetadata(meta); err != nil {
			return nil, http.StatusBadRequest, errors.New(err.Error())
		}
	}
	name := ""
	if req.Name != nil {
		// A name is operator-facing only, but an unbounded one is stored in the
		// dashboard's list and in the auth cache, so cap it rather than let a
		// pasted megabyte ride along in every response.
		name = strings.TrimSpace(*req.Name)
		if len(name) > maxAPIKeyNameLen {
			return nil, http.StatusBadRequest, errors.New("name is too long")
		}
	}
	// F-3 plan assignment. An unknown plan is refused rather than stored: a
	// dangling id would silently resolve to "no plan", so the key would keep
	// its old limits while the dashboard showed it on a template.
	planID := ""
	if req.PlanID != nil {
		planID = strings.TrimSpace(*req.PlanID)
		if planID != "" {
			if _, err := h.Repo.GetPlan(planID); err != nil {
				return nil, http.StatusBadRequest, errors.New("unknown plan: " + planID)
			}
		}
	}
	// Access is validated before the first write like every other field: the
	// handler writes the governance columns unconditionally, so a body rejected
	// here must not have applied the rate limits already.
	var accessPatterns []string
	if req.Access != nil {
		patterns, err := validateKeyAccess(req.Access)
		if err != nil {
			return nil, http.StatusBadRequest, errors.New(err.Error())
		}
		accessPatterns = patterns
	}
	// serenhope per-key fields, validated before the first write like access.
	if req.DailyCostLimit != nil && *req.DailyCostLimit < 0 {
		return nil, http.StatusBadRequest, errors.New("dailyCostLimit: must be zero (unlimited) or a positive amount")
	}
	ipWhitelist := ""
	if req.IPWhitelist != nil {
		ipWhitelist = strings.TrimSpace(*req.IPWhitelist)
		if err := validateAPIKeyIPWhitelist(ipWhitelist); err != nil {
			return nil, http.StatusBadRequest, errors.New(err.Error())
		}
	}
	systemPrompt := ""
	if req.SystemPrompt != nil {
		systemPrompt = *req.SystemPrompt
		if err := validateAPIKeySystemPrompt(systemPrompt); err != nil {
			return nil, http.StatusBadRequest, errors.New(err.Error())
		}
	}
	permissions := ""
	if req.Permissions != nil {
		permissions = strings.TrimSpace(*req.Permissions)
		if err := validateAPIKeyPermissions(permissions); err != nil {
			return nil, http.StatusBadRequest, errors.New(err.Error())
		}
	}
	// VansRouter ACL lists, validated before the first write like the
	// serenhope fields above.
	allowedProviders, allowedCombos, allowedKinds := "", "", ""
	if req.AllowedProviders != nil {
		allowedProviders = strings.TrimSpace(*req.AllowedProviders)
		if err := validateAPIKeyAllowedList("allowedProviders", allowedProviders, false); err != nil {
			return nil, http.StatusBadRequest, errors.New(err.Error())
		}
	}
	if req.AllowedCombos != nil {
		allowedCombos = strings.TrimSpace(*req.AllowedCombos)
		if err := validateAPIKeyAllowedList("allowedCombos", allowedCombos, false); err != nil {
			return nil, http.StatusBadRequest, errors.New(err.Error())
		}
	}
	if req.AllowedKinds != nil {
		allowedKinds = strings.TrimSpace(*req.AllowedKinds)
		if err := validateAPIKeyAllowedList("allowedKinds", allowedKinds, true); err != nil {
			return nil, http.StatusBadRequest, errors.New(err.Error())
		}
	}
	// The request cap and its interval are one axis and one setter, so an
	// omitted side merges from the stored row like every other pair.
	requestLimit := existing.RequestLimit
	if req.RequestLimit != nil {
		if *req.RequestLimit < 0 {
			return nil, http.StatusBadRequest, errors.New("requestLimit: must be zero (unlimited) or a positive count")
		}
		requestLimit = *req.RequestLimit
	}
	requestInterval := existing.RequestResetInterval
	if req.RequestResetInterval != nil {
		if *req.RequestResetInterval < 0 {
			return nil, http.StatusBadRequest, errors.New("requestResetInterval: must be zero (lifetime) or a positive number of minutes")
		}
		requestInterval = *req.RequestResetInterval
	}
	// limitKind is the one budget the key is measured by (port(serenhope)):
	// tokens, cost or requests. An empty string sent explicitly clears the
	// choice back to "not chosen" (legacy: every configured cap enforced),
	// so the dashboard's "All set limits" option round-trips; an omitted
	// field leaves the stored kind alone; anything else outside the three
	// kinds is refused before the first write.
	limitKind := existing.LimitKind
	if req.LimitKind != nil {
		limitKind = models.LimitKind(strings.TrimSpace(*req.LimitKind))
		if limitKind != "" && !models.IsValidLimitKind(string(limitKind)) {
			return nil, http.StatusBadRequest, errors.New("limitKind: must be tokens, cost or requests")
		}
	}
	// Write-ahead audit: every validated value is already in hand, so the
	// entry describes the state this request is about to store. Optional axes
	// appear only when the request set them, so an omitted field never reads
	// as "cleared". No secret enters the log.
	after := map[string]any{
		"rateLimitRpm": rpm, "rateLimitTpm": tpm, "rateLimitConcurrency": conc,
		"rateLimitRph": rph, "rateLimitRpd": rpd,
		"tokenQuota": quota, "rollingTokenQuota": rollingQuota, "rollingTokenQuotaWindow": rollingWindow, "queueTimeoutMs": queueMs,
		"limitMicros": budgetMicros, "limitTokens": budgetTokens,
		"budgetPeriod": budgetPeriod, "alertPct": alertPct, "hardCutoff": hardCutoff,
	}
	if req.Name != nil {
		after["name"] = name
	}
	if req.ExpiresAt != nil {
		after["expiresAt"] = expiresAt
	}
	if req.Metadata != nil {
		after["metadata"] = meta
	}
	if req.PlanID != nil {
		after["planId"] = planID
	}
	if req.Access != nil {
		after["access"] = accessPatterns
	}
	if req.AllowedProviders != nil {
		after["allowedProviders"] = allowedProviders
	}
	if req.AllowedCombos != nil {
		after["allowedCombos"] = allowedCombos
	}
	if req.AllowedKinds != nil {
		after["allowedKinds"] = allowedKinds
	}
	if req.LimitKind != nil {
		after["limitKind"] = string(limitKind)
	}
	h.recordAudit(r, AuditActionUpdateKey, id, apiKeyAuditState(existing), after)

	if err := h.Repo.SetApiKeyRateLimit(id, rpm, tpm, conc, rph, rpd); err != nil {
		return nil, http.StatusInternalServerError, errors.New(err.Error())
	}
	if err := h.Repo.SetApiKeyBudget(id, quota, queueMs); err != nil {
		return nil, http.StatusInternalServerError, errors.New(err.Error())
	}
	// The rolling quota writes unconditionally, like the rate limits
	// above: the handler already holds the merged ceiling and window, and
	// a conditional write would leave a cleared axis stale.
	if err := h.Repo.SetApiKeyRollingQuota(id, rollingQuota, rollingWindow); err != nil {
		return nil, http.StatusInternalServerError, errors.New(err.Error())
	}
	// The per-period budget is written unconditionally, like the rate limits
	// above: the handler already holds the merged value, and a conditional
	// write would leave a cleared axis stale.
	if err := h.Repo.SetApiKeyPeriodBudget(id, budgetMicros, budgetTokens, budgetPeriod, alertPct, hardCutoff); err != nil {
		return nil, http.StatusInternalServerError, errors.New(err.Error())
	}
	if req.ExpiresAt != nil {
		if err := h.Repo.SetApiKeyExpiry(id, expiresAt); err != nil {
			return nil, http.StatusInternalServerError, errors.New(err.Error())
		}
	}
	if req.Metadata != nil {
		if err := h.Repo.SetApiKeyMetadata(id, meta); err != nil {
			return nil, http.StatusInternalServerError, errors.New(err.Error())
		}
	}
	if req.Name != nil {
		if err := h.Repo.SetApiKeyName(id, name); err != nil {
			return nil, http.StatusInternalServerError, errors.New(err.Error())
		}
	}
	if req.PlanID != nil {
		if err := h.Repo.SetApiKeyPlan(id, planID); err != nil {
			return nil, http.StatusInternalServerError, errors.New(err.Error())
		}
	}
	// Access was validated above with every other field and is written here, so
	// a refused body leaves the allowlist exactly as it was.
	if req.Access != nil {
		if err := h.Repo.SetAllowedModels(id, accessPatterns); err != nil {
			return nil, http.StatusInternalServerError, errors.New(err.Error())
		}
	}
	// The serenhope per-key fields write only when present, so an edit that
	// touches one axis never resets the others.
	if req.DailyCostLimit != nil {
		if err := h.Repo.SetApiKeyDailyCostLimit(id, *req.DailyCostLimit); err != nil {
			return nil, http.StatusInternalServerError, errors.New(err.Error())
		}
	}
	if req.IPWhitelist != nil {
		if err := h.Repo.SetApiKeyIPWhitelist(id, ipWhitelist); err != nil {
			return nil, http.StatusInternalServerError, errors.New(err.Error())
		}
	}
	if req.SystemPrompt != nil {
		if err := h.Repo.SetApiKeySystemPrompt(id, systemPrompt); err != nil {
			return nil, http.StatusInternalServerError, errors.New(err.Error())
		}
	}
	if req.Permissions != nil {
		if err := h.Repo.SetApiKeyPermissions(id, permissions); err != nil {
			return nil, http.StatusInternalServerError, errors.New(err.Error())
		}
	}
	// The ACL lists write through one setter, but only when at least one
	// list was sent: an edit that touches one list must never reset the
	// others, so omitted sides merge from the stored row first.
	if req.AllowedProviders != nil || req.AllowedCombos != nil || req.AllowedKinds != nil {
		if req.AllowedProviders == nil {
			allowedProviders = existing.AllowedProviders
		}
		if req.AllowedCombos == nil {
			allowedCombos = existing.AllowedCombos
		}
		if req.AllowedKinds == nil {
			allowedKinds = existing.AllowedKinds
		}
		if err := h.Repo.SetApiKeyAllowedLists(id, allowedProviders, allowedCombos, allowedKinds); err != nil {
			return nil, http.StatusInternalServerError, errors.New(err.Error())
		}
	}
	if req.RequestLimit != nil || req.RequestResetInterval != nil {
		if err := h.Repo.SetApiKeyRequestLimit(id, requestLimit, requestInterval); err != nil {
			return nil, http.StatusInternalServerError, errors.New(err.Error())
		}
	}
	// The budget kind writes only when sent: an edit that touches another
	// axis must never reset the kind the operator already chose.
	if req.LimitKind != nil {
		if err := h.Repo.SetApiKeyLimitKind(id, string(limitKind)); err != nil {
			return nil, http.StatusInternalServerError, errors.New(err.Error())
		}
	}
	// The auth cache holds a verified key row for a few seconds so argon2
	// does not run on every request. A policy change is not a latency trade-off:
	// the operator just revoked access, so the cached row must go now — an
	// expired, newly limited, or re-planned key must not keep working until its
	// TTL lapses.
	keikey.DefaultAuthCache().InvalidateByID(id)
	return &apiKeyUpdateOutcome{PlanID: planID, LimitKind: string(limitKind), RPM: rpm, TPM: tpm, Concurrency: conc, RPH: rph, RPD: rpd, TokenQuota: quota, RollingQuota: rollingQuota, RollingWindow: rollingWindow, QueueTimeoutMs: queueMs}, http.StatusOK, nil
}

// mergeLimit resolves an optional field against the stored value.
func mergeLimit(patch, existing *int) (int, error) {
	if patch == nil {
		if existing == nil {
			return 0, nil
		}
		return *existing, nil
	}
	if *patch < 0 {
		return 0, errNegativeLimit
	}
	return *patch, nil
}

var errNegativeLimit = errNegative("must be zero (unlimited) or a positive count")

type errNegative string

func (e errNegative) Error() string { return string(e) }
