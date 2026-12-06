// 9RouterX — derived from the work of https://github.com/yanstd888/ — port and modifications by the maintainers — https://t.me/aiclub_id
// ZRouterX — fork of 9RouterX by yanstd888 (https://github.com/yanstd888/9routerx), maintained by zaiyin (https://github.com/zaiyin/zrouterx)
package dashboard

import (
	json "encoding/json/v2"
	"errors"
	"io"
	"net/http"
	"strconv"
	"strings"

	"github.com/google/uuid"

	"zrouterx/proxy/internal/auth"
	"zrouterx/proxy/internal/db"
	"zrouterx/proxy/internal/handlerutil"
	"zrouterx/proxy/internal/keikey"
	"zrouterx/proxy/internal/log"
	"zrouterx/proxy/internal/middleware"
	"zrouterx/proxy/internal/models"
	"zrouterx/proxy/internal/securitylog"
)

// HandleGetApiKeys handles GET /api/keys.
//
// Keys issued by this build store only an argon2id verifier, so their `key`
// field is empty and `revealable` is false; the row carries the mask instead.
// Rows written while issue #199 kept the plaintext are still revealed to a
// dashboard credential so an operator can migrate their clients, and a caller
// holding only an engine client key keeps getting the masked value — one
// leaked key cannot dump the whole key set.
func (h *DashboardHandler) HandleGetApiKeys(w http.ResponseWriter, r *http.Request) {
	protectKeyReveal(w)
	paged := r.URL.Query().Has("page")
	var page db.APIKeyPage
	var keys []*models.APIKey
	var err error
	if paged {
		opts, parseErr := apiKeyPageOptions(r)
		if parseErr != nil {
			handlerutil.WriteJSONError(w, http.StatusBadRequest, parseErr.Error())
			return
		}
		page, err = h.Repo.GetApiKeyPage(r.Context(), opts)
		keys = page.Keys
	} else {
		keys, err = h.Repo.GetApiKeys()
	}
	if err != nil {
		handlerutil.WriteJSONError(w, http.StatusInternalServerError, err.Error())
		return
	}
	privileged := middleware.CallerIsDashboardPrivileged(h.Repo, r)
	// Access is a second table, so it is read in one query for the whole list
	// rather than once per key. A read failure must NOT read as "no
	// restriction": the gate fails closed on exactly that error (see
	// internal/handlers/chat/access.go), so reporting the keys as unrestricted
	// here would have the dashboard advertise an open key the request path is
	// in fact denying. Every key is reported restricted-with-nothing-allowed
	// instead, which is the safe direction and matches what the gate will do.
	ids := apiKeyIDs(keys)
	allowlists, err := h.Repo.GetAllowedModelsForKeys(ids)
	accessReadFailed := err != nil
	if accessReadFailed {
		log.Error("apikeys", "read model allowlists for the key list failed; reporting every key as restricted", "error", err)
		allowlists = map[string][]string{}
	}
	// The effective policy is the key's own rows unioned with its plan's, which
	// is what the gate enforces. The plan half is one joined query for the whole
	// page for the same reason the allowlist is.
	plans, planErr := h.Repo.GetPlansForKeys(ids)
	if planErr != nil && !errors.Is(planErr, db.ErrNoPlansTable) {
		// The plan half of the union is unknown for every key on this page, so
		// the union is unknown — the same fail-closed answer as above rather
		// than reporting the own rows as if they were the whole policy.
		log.Error("apikeys", "read plans for the key list failed; reporting every key as restricted", "error", planErr)
		accessReadFailed = true
	}

	// The spend a tokenQuota is measured against is one statement for the
	// whole page: the ledger scan the sum runs over is the listing's heaviest
	// read, and paying it once per row was the N+1 that dominated the request
	// on a ledger past a hundred thousand rows.
	usage := page.TokenUsage
	var usageErr error
	if usage == nil {
		usage, usageErr = h.Repo.GetApiKeyTokenUsageForKeys(r.Context(), keys)
	}
	if usageErr != nil {
		// A read failure reports 0 rather than failing the listing, because
		// the progress bar is informational; the limiter enforces the same
		// quota from the same repository read on the request path.
		log.Warn("apikeys", "usage read for the key list failed; reporting zero spend", "error", usageErr)
		usage = map[string]int{}
	}

	// The spend a rolling token quota is measured against, one statement
	// for the whole page like the lifetime read above: same N+1 rule, same
	// zero-on-failure rule — the bar is informational, the limiter
	// enforces from the same repository read on the request path.
	rollingUsage, rollingUsageErr := h.Repo.GetRollingTokenUsageForKeys(r.Context(), keys)
	if rollingUsageErr != nil {
		log.Warn("apikeys", "rolling usage read for the key list failed; reporting zero spend", "error", rollingUsageErr)
		rollingUsage = map[string]int{}
	}

	sanitized := make([]map[string]any, 0, len(keys))
	for _, k := range keys {
		if k == nil {
			continue
		}
		var access keyAccess
		if accessReadFailed {
			access = keyAccess{Restricted: true, Allow: []string{}}
		} else {
			// The key's rows alone understate the policy whenever a plan is
			// attached, and the direction is always widening (see
			// withPlanPatterns), so the union is what "what may this key call"
			// has to answer.
			access = accessFromPatterns(unionModelPatterns(allowlists[k.ID], plans[k.ID].AllowedModels))
		}
		secret := apiKeySecretFor(k, privileged)
		if secret != "" {
			logKeyReveal(r, "client_key", k.ID)
		}
		sanitized = append(sanitized, map[string]any{
			// The Node dashboard reads access{restricted,allow}; Go's own
			// clients read the columns above. `access` is the EFFECTIVE policy
			// — the key's rows unioned with its plan's — because that is what
			// the gate enforces and what an operator reading the list means by
			// "what may this key call".
			"access": access,
			"id":     k.ID, "key": secret, "keyDisplay": apiKeyDisplay(k), "name": k.Name,
			// A hash-only row has no plaintext left, so the dashboard must offer
			// no reveal control for it. Legacy rows keep their plaintext for the
			// transition period and stay revealable here.
			"revealable": !db.IsHashedKeyRow(k),
			"machineId":  k.MachineID, "isActive": k.IsActive, "createdAt": k.CreatedAt,
			// The governance columns belong in the list, not only behind a
			// per-key fetch: the dashboard has to tell a constrained key from
			// an unconstrained one at a glance, and omitting them here made
			// every row read as "unrestricted" no matter what was set.
			"rateLimitRpm":         intOrZero(k.RateLimitRPM),
			"rateLimitTpm":         intOrZero(k.RateLimitTPM),
			"rateLimitConcurrency": intOrZero(k.RateLimitConcurrency),
			"rateLimitRph":         intOrZero(k.RateLimitRPH),
			"rateLimitRpd":         intOrZero(k.RateLimitRPD),
			// Live usage, read off the same limiter the data plane enforces
			// (nil outside a boot → zeros, never invented): requests in the
			// current minute/hour/day windows, TPM-charged tokens this
			// minute, and requests in flight right now.
			"rateLimitUsage": rateLimitUsageFor(h.Limiter, k.ID),
			"tokenQuota":           intOrZero(k.TokenQuota),
			// Rolling token quota (9Router Pro Priority 2): ceiling and
			// sliding window, plus the spend inside that window right now
			// — the bar the Endpoint page renders beside the lifetime one.
			// A key with no rolling quota reads 0 / "" and no bar.
			"rollingTokenQuota":       intOrZero(k.RollingTokenQuota),
			"rollingTokenQuotaWindow": k.RollingTokenQuotaWindow,
			"rollingQuotaUsage":       rollingUsage[k.ID],
			"queueTimeoutMs":          intOrZero(k.QueueTimeoutMs),
			// F-2 per-period budget. They travel with the row for the same
			// reason the rate limits do: a key with a ceiling configured has to
			// be distinguishable from one without at a glance, and omitting
			// them made every row read as unbudgeted.
			"limitMicros":  k.LimitMicros,
			"limitTokens":  k.LimitTokens,
			"budgetPeriod": k.BudgetPeriod,
			"alertPct":     k.AlertPct,
			"hardCutoff":   k.HardCutoff,
			"expiresAt":    stringOrEmpty(k.ExpiresAt),
			"lastUsedAt":   stringOrEmpty(k.LastUsedAt),
			"usedCount":    intOrZero(k.UsedCount),
			"metadata":     stringOrEmpty(k.Metadata),
			// #365 The spend a tokenQuota is measured against. The dashboard
			// renders it against the quota as a progress bar and offers a
			// reset, so it has to travel with the row: without it every
			// exhausted key looked untouched and every untouched one looked
			// exhausted.
			"usedTokens": usage[k.ID],
			// serenhope per-key governance (port(serenhope)): the same
			// at-a-glance rule the rate limits follow — the policy modal seeds
			// its fields and the row badges read them straight off this
			// listing, so a column missing here read as "unset" no matter what
			// was stored.
			"dailyCostLimit": k.DailyCostLimit,
			"costSpent":      k.CostSpent,
			"costDay":        k.CostDay,
			"ipWhitelist":    k.IPWhitelist,
			"systemPrompt":   k.SystemPrompt,
			"permissions":    k.Permissions,
			// VansRouter ACL lists (port): the policy modal seeds its fields
			// and the bulk-edit dialog reads them straight off this listing,
			// so a column missing here read as "unrestricted" no matter what
			// was stored — the same at-a-glance rule as the governance
			// columns above.
			"allowedProviders":     k.AllowedProviders,
			"allowedCombos":        k.AllowedCombos,
			"allowedKinds":         k.AllowedKinds,
			"requestLimit":         k.RequestLimit,
			"usedRequests":         k.UsedRequests,
			"requestResetInterval": k.RequestResetInterval,
			"requestResetAt":       k.RequestResetAt,
			// The single budget the key is measured by (port(serenhope)
			// limitKind), as stored: "" means the operator has not chosen
			// one, and the key keeps the legacy behaviour where every
			// configured cap is enforced. It is NOT resolved to "cost"
			// here — the frontend needs to tell "not chosen" apart from
			// an explicit cost choice.
			"limitKind": string(k.LimitKind),
		})
	}
	if paged {
		handlerutil.WriteJSON(w, http.StatusOK, struct {
			Keys       []map[string]any          `json:"keys"`
			Pagination db.ConnectionPagination   `json:"pagination"`
			Metrics    db.APIKeyInventoryMetrics `json:"metrics"`
		}{sanitized, page.Pagination, page.Metrics})
		return
	}
	handlerutil.WriteJSON(w, http.StatusOK, sanitized)
}

// apiKeyPageOptions validates the opt-in list contract. Omitting page keeps
// the legacy full-array endpoint used by explicit export and bulk actions.
func apiKeyPageOptions(r *http.Request) (db.APIKeyPageOptions, error) {
	query := r.URL.Query()
	opts := db.APIKeyPageOptions{Page: 1, PageSize: 50, Search: query.Get("search"), Sort: db.APIKeySortNewest}
	for _, parameter := range []struct {
		name  string
		value *int
	}{{"page", &opts.Page}, {"pageSize", &opts.PageSize}} {
		if value := query.Get(parameter.name); value != "" {
			parsed, err := strconv.Atoi(value)
			if err != nil || parsed < 1 {
				return opts, errors.New(parameter.name + " must be a positive integer")
			}
			*parameter.value = parsed
		}
	}
	for _, parameter := range []struct {
		name  string
		value *db.APIKeyPillPhase
	}{{"active", &opts.Active}, {"requests", &opts.Requests}, {"tokens", &opts.Tokens}, {"unused", &opts.Unused}} {
		phase := db.APIKeyPillPhase(query.Get(parameter.name))
		switch phase {
		case "", db.APIKeyPillOff:
			phase = db.APIKeyPillOff
		case db.APIKeyPillForward, db.APIKeyPillReverse:
		default:
			return opts, errors.New(parameter.name + " must be off, forward or reverse")
		}
		*parameter.value = phase
	}
	if sort := db.APIKeySort(query.Get("sort")); sort != "" {
		switch sort {
		case db.APIKeySortNewest, db.APIKeySortName, db.APIKeySortRequests:
			opts.Sort = sort
		default:
			return opts, errors.New("sort must be newest, name or requests")
		}
	}
	return opts, nil
}

// apiKeySecretFor returns the stored secret to a dashboard credential and the
// masked value to everyone else. A hash-only row has no plaintext left — its
// secret exists only as a verifier — so it returns an empty string and the UI
// falls back to the mask with no reveal control.
func apiKeySecretFor(k *models.APIKey, privileged bool) string {
	if !privileged || db.IsHashedKeyRow(k) {
		return ""
	}
	return k.Key
}

// apiKeyDisplay returns the masked value for a key, falling back to masking
// the plaintext on the fly for a row that never recorded one.
func apiKeyDisplay(k *models.APIKey) string {
	if k.KeyDisplay != nil && *k.KeyDisplay != "" {
		return *k.KeyDisplay
	}
	return maskClientKey(k.Key)
}

// maskClientKey shows the first/last few chars of a client key (dashboard
// display only).
//
// The mask keeps the key's exact length. Collapsing the middle to a single
// ellipsis told the reader two things it had no business knowing: that the key
// was longer than twelve characters, and roughly how much longer. A mask whose
// length tracks the thing it hides is not a mask — it is a length oracle.
//
// Keeping the count also means a revealed key and its mask occupy the same
// width, so the row does not reflow when the operator presses reveal and the
// buttons beside the value stay where they were.
func maskClientKey(key string) string {
	n := handlerutil.RuneCount(key)
	if n <= 12 {
		return "***"
	}
	const prefix = 6
	const suffix = 4
	return handlerutil.RunePrefix(key, prefix) +
		strings.Repeat("•", n-prefix-suffix) +
		handlerutil.RuneSuffix(key, suffix)
}

// apiKeyIDs collects the non-empty ids of a key listing, for the single
// batched allowlist read behind the list's `access` field.
func apiKeyIDs(keys []*models.APIKey) []string {
	ids := make([]string, 0, len(keys))
	for _, k := range keys {
		if k != nil && k.ID != "" {
			ids = append(ids, k.ID)
		}
	}
	return ids
}

// intOrZero unwraps an optional int column, treating NULL and 0 alike: both
// mean "no limit configured".
func intOrZero(v *int) int {
	if v == nil {
		return 0
	}
	return *v
}

// stringOrEmpty unwraps an optional text column, normalizing NULL to "".
func stringOrEmpty(v *string) string {
	if v == nil {
		return ""
	}
	return *v
}

// apiKeyQuotaResetAt was the reset stamp reader. The mark is a usageHistory row
// id now (#365), and the list does not carry it: the dashboard's progress bar
// needs the spend, and the reset action reads the mark from its own response.

// HandleCreateApiKey handles POST /api/keys.
// Creates new apiKey (generates uuid if empty, or key if empty sk-...).
//
// The secret is returned exactly once, in this response, and stored only as an
// argon2id verifier plus a mask: a later listing cannot reveal it. That is the
// trade-off issue #199 reversed and this policy reinstates deliberately — an
// operator who loses the value rotates the key, they do not read it back.
func (h *DashboardHandler) HandleCreateApiKey(w http.ResponseWriter, r *http.Request) {
	body, err := io.ReadAll(r.Body)
	if err != nil {
		handlerutil.WriteJSONError(w, http.StatusBadRequest, "failed to read body")
		return
	}
	defer r.Body.Close()

	var req struct {
		ID        string `json:"id"`
		Key       string `json:"key"`
		Name      string `json:"name"`
		MachineID string `json:"machineId"`
	}
	if len(body) > 0 {
		if err := json.Unmarshal(body, &req); err != nil {
			handlerutil.WriteJSONError(w, http.StatusBadRequest, "invalid JSON")
			return
		}
	}
	// The name is trimmed and capped here for the same reason PUT caps it: it
	// rides along on every /api/keys listing and is rendered in the dashboard
	// list, so a pasted megabyte would be echoed on every call. Trimming also
	// stores a whitespace-only name as empty rather than as a row the table
	// renders blank, which is what the operator typed by accident.
	req.Name = strings.TrimSpace(req.Name)
	if len(req.Name) > maxAPIKeyNameLen {
		handlerutil.WriteJSONError(w, http.StatusBadRequest, "name is too long")
		return
	}
	if req.ID == "" {
		req.ID = uuid.New().String()
	}
	if req.Key == "" {
		req.Key = "sk-" + strings.ReplaceAll(uuid.New().String(), "-", "")
	}

	verifier, err := keikey.Hash(req.Key)
	if err != nil {
		handlerutil.WriteJSONError(w, http.StatusInternalServerError, err.Error())
		return
	}
	display := handlerutil.MaskAPIKey(req.Key)

	// Write-ahead audit: the create is trailed before it happens, so a failed
	// create still leaves a trace. The secret never enters the log — the id
	// and the operator-facing fields are what an auditor needs.
	h.recordAudit(r, AuditActionCreateKey, req.ID, nil, map[string]any{
		"id": req.ID, "name": req.Name, "machineId": req.MachineID,
	})
	if err := h.Repo.CreateHashedApiKey(req.ID, verifier, keikey.LookupHash(req.Key), display, req.Name, req.MachineID); err != nil {
		handlerutil.WriteJSONError(w, http.StatusInternalServerError, err.Error())
		return
	}

	handlerutil.WriteJSON(w, http.StatusOK, map[string]any{
		"status":     "ok",
		"id":         req.ID,
		"key":        req.Key,
		"revealable": false,
	})
}

// HandleRotateApiKey handles POST /api/keys/{id}/rotate.
//
// Rotation mints a replacement secret in place: the row keeps its id, policy,
// usage history and allowlist, so a leaked key can be replaced without
// deleting the record.
func (h *DashboardHandler) HandleRotateApiKey(w http.ResponseWriter, r *http.Request) {
	id := getURLParam(r, "id")
	if id == "" {
		handlerutil.WriteJSONError(w, http.StatusBadRequest, "missing apiKey id")
		return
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

	plaintext := "sk-" + strings.ReplaceAll(uuid.New().String(), "-", "")
	verifier, err := keikey.Hash(plaintext)
	if err != nil {
		handlerutil.WriteJSONError(w, http.StatusInternalServerError, err.Error())
		return
	}
	if err := h.Repo.RotateApiKeySecret(id, verifier, keikey.LookupHash(plaintext), handlerutil.MaskAPIKey(plaintext)); err != nil {
		log.Error("apikeys", "rotate: store secret failed", "error", err)
		handlerutil.WriteJSONError(w, http.StatusInternalServerError, err.Error())
		return
	}
	// The old key is live in the auth cache for its TTL; without this the
	// leaked secret keeps working after the operator rotated it away.
	keikey.DefaultAuthCache().InvalidateByID(id)

	// The replacement is handed back once, like a create: the row keeps only a
	// verifier, so this is the only moment the operator can copy it.
	handlerutil.WriteJSON(w, http.StatusOK, map[string]any{
		"status":     "ok",
		"id":         id,
		"key":        plaintext,
		"revealable": false,
	})
}

// HandleResetApiKeyQuota handles POST /api/keys/{id}/reset-quota (#365).
//
// It gives an exhausted key a fresh token budget without deleting the usage
// history behind it: the spend a quota is measured against is summed from the
// reset stamp forward, so analytics keep every row while the limiter starts the
// key at zero on its next request. The response carries the spend the key now
// has, which is what the dashboard renders as an empty progress bar.
//
// The optional body selects which window resets (port of n9router's
// per-window usage reset): {"window": "tokens"} is the default and the old
// behavior; "requests" zeroes the per-interval request counter and restarts
// its window now; "rolling" clears the rolling token quota window
// (9Router Pro Priority 2: the 24h/7d/30d/All-time spend starts over from
// the current end of history, while the lifetime quota's mark is untouched);
// "all" does tokens, requests and rolling together. Every reset is written
// to the security log, which is the reset history the dashboard's Security
// panel shows.
func (h *DashboardHandler) HandleResetApiKeyQuota(w http.ResponseWriter, r *http.Request) {
	id := getURLParam(r, "id")
	if id == "" {
		handlerutil.WriteJSONError(w, http.StatusBadRequest, "missing apiKey id")
		return
	}
	window := "tokens"
	if raw, err := io.ReadAll(r.Body); err == nil && len(raw) > 0 {
		var body struct {
			Window string `json:"window"`
		}
		if err := json.Unmarshal(raw, &body); err != nil {
			handlerutil.WriteJSONError(w, http.StatusBadRequest, "invalid request body")
			return
		}
		if body.Window != "" {
			window = strings.ToLower(strings.TrimSpace(body.Window))
		}
	}
	switch window {
	case "tokens", "requests", "rolling", "all":
	default:
		handlerutil.WriteJSONError(w, http.StatusBadRequest, "unknown window: use tokens, requests, rolling or all")
		return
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

	mark := 0
	if window == "tokens" || window == "all" {
		mark, err = h.Repo.ResetApiKeyQuota(r.Context(), id)
		if err != nil {
			log.Error("apikeys", "quota reset failed", "error", err, "apiKeyId", id)
			handlerutil.WriteJSONError(w, http.StatusInternalServerError, err.Error())
			return
		}
	}
	if window == "requests" || window == "all" {
		if err := h.Repo.ResetApiKeyRequests(r.Context(), id); err != nil {
			log.Error("apikeys", "requests reset failed", "error", err, "apiKeyId", id)
			handlerutil.WriteJSONError(w, http.StatusInternalServerError, err.Error())
			return
		}
	}
	// The rolling window has its own reset mark: clearing it must not
	// forgive the lifetime quota, so it is a separate write from the
	// tokens reset above, and "all" performs both.
	rollingMark := 0
	if window == "rolling" || window == "all" {
		rollingMark, err = h.Repo.ResetApiKeyRollingQuota(r.Context(), id)
		if err != nil {
			log.Error("apikeys", "rolling quota reset failed", "error", err, "apiKeyId", id)
			handlerutil.WriteJSONError(w, http.StatusInternalServerError, err.Error())
			return
		}
	}
	// F-R1: the limiter holds an in-process reservation taken against the OLD
	// spend. A reset rewinds the cached spend to 0 — the same figure the
	// reservation was admitted against — so the limiter's own reconciliation
	// cannot tell a reset from a still-open admission and would keep refusing.
	// Drop the reservation explicitly so the key is genuinely reopened.
	middleware.ClearQuotaReservation(id)

	used, err := h.Repo.GetApiKeyTokenUsageByID(r.Context(), id)
	if err != nil {
		// The reset itself succeeded; a failed read-back is reported as 0
		// rather than turned into a failed reset the operator would retry.
		log.Warn("apikeys", "quota reset: usage read failed", "error", err, "apiKeyId", id)
		used = 0
	}
	usedRequests := int64(0)
	if after, err := h.Repo.GetApiKeyByID(id); err == nil && after != nil {
		usedRequests = after.UsedRequests
	}
	rollingUsed, err := h.Repo.GetRollingTokenUsageByID(r.Context(), id)
	if err != nil {
		log.Warn("apikeys", "quota reset: rolling usage read failed", "error", err, "apiKeyId", id)
		rollingUsed = 0
	}

	// Reset history: one security-log entry per reset, naming the window, so
	// the operator can see who cleared what and when.
	name := id
	if existing.Name != nil && *existing.Name != "" {
		name = *existing.Name
	}
	detail := "API key " + name + " usage reset (" + window + ")"
	securitylog.Record(securitylog.Entry{
		Type:     "api_key_usage_reset",
		Severity: "info",
		IP:       auth.LoginClientIP(r),
		Actor:    "dashboard",
		Method:   "POST",
		Path:     r.URL.Path,
		Status:   http.StatusOK,
		Detail:   detail,
	})

	handlerutil.WriteJSON(w, http.StatusOK, map[string]any{
		"status":            "ok",
		"id":                id,
		"window":            window,
		"usedTokens":        used,
		"usedRequests":      usedRequests,
		"tokenQuota":        intOrZero(existing.TokenQuota),
		"rollingQuotaUsage": rollingUsed,
		// The mark is a usageHistory row id, so it is reported as one: a
		// timestamp here would invite callers to compare it with the
		// second-precision stamp in the history and get the boundary wrong.
		"quotaResetId":        mark,
		"rollingQuotaResetId": rollingMark,
	})
}

// HandleDeleteApiKey handles DELETE /api/keys/{id}.
// Deletes client apiKey by ID.
func (h *DashboardHandler) HandleDeleteApiKey(w http.ResponseWriter, r *http.Request) {
	id := getURLParam(r, "id")
	if id == "" {
		handlerutil.WriteJSONError(w, http.StatusBadRequest, "missing apiKey id")
		return
	}

	// Best-effort read for the audit trail: what the key was called is the one
	// thing a deleted row can never say for itself. A failed read does not
	// block the delete — the audit entry then just carries less.
	existing, _ := h.Repo.GetApiKeyByID(id)
	h.recordAudit(r, AuditActionDeleteKey, id, apiKeyAuditState(existing), nil)

	if err := h.Repo.DeleteApiKey(id); err != nil {
		handlerutil.WriteJSONError(w, http.StatusInternalServerError, err.Error())
		return
	}

	// The auth cache holds the verified row for its TTL, so without this a key
	// deleted here keeps authenticating until the entry expires.
	keikey.DefaultAuthCache().InvalidateByID(id)

	handlerutil.WriteJSON(w, http.StatusOK, map[string]any{"status": "ok", "id": id})
}

// HandleToggleApiKey handles PUT /api/keys/{id}/toggle.
// Toggles isActive flag of client apiKey or sets it to specified boolean if provided.
func (h *DashboardHandler) HandleToggleApiKey(w http.ResponseWriter, r *http.Request) {
	id := getURLParam(r, "id")
	if id == "" {
		handlerutil.WriteJSONError(w, http.StatusBadRequest, "missing apiKey id")
		return
	}

	var req struct {
		IsActive *bool `json:"isActive"`
	}
	if r.Body != nil {
		body, _ := io.ReadAll(r.Body)
		r.Body.Close()
		if len(body) > 0 {
			_ = json.Unmarshal(body, &req)
		}
	}

	var newStatus bool
	var oldStatus *bool
	if req.IsActive != nil {
		newStatus = *req.IsActive
	} else {
		keys, err := h.Repo.GetApiKeys()
		if err != nil {
			handlerutil.WriteJSONError(w, http.StatusInternalServerError, err.Error())
			return
		}
		found := false
		for _, k := range keys {
			if k.ID == id {
				was := k.IsActive == 1
				oldStatus = &was
				newStatus = !was
				found = true
				break
			}
		}
		if !found {
			handlerutil.WriteJSONError(w, http.StatusNotFound, "api key not found")
			return
		}
	}

	// Write-ahead audit: the toggle is trailed with the state it came from
	// when that state was read, and the state it is headed to.
	h.recordAudit(r, AuditActionToggleKey, id, mapIsActive(oldStatus), map[string]any{"isActive": newStatus})
	if err := h.Repo.SetApiKeyStatus(id, newStatus); err != nil {
		handlerutil.WriteJSONError(w, http.StatusInternalServerError, err.Error())
		return
	}

	// Same reason as the delete path: the cached row would otherwise keep the
	// key authenticating after it was deactivated, and deactivating is exactly
	// what an operator does when they believe a key has leaked.
	keikey.DefaultAuthCache().InvalidateByID(id)

	handlerutil.WriteJSON(w, http.StatusOK, map[string]any{
		"status":   "ok",
		"id":       id,
		"isActive": newStatus,
	})
}
