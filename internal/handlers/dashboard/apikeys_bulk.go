// 9RouterX — derived from the work of https://github.com/yanstd888/ — port and modifications by the maintainers — https://t.me/aiclub_id
// ZRouterX — fork of 9RouterX by yanstd888 (https://github.com/yanstd888/9routerx), maintained by zaiyin (https://github.com/zaiyin/zrouterx)
package dashboard

import (
	json "encoding/json/v2"
	"io"
	"net/http"
	"strings"

	"zrouterx/proxy/internal/db"
	"zrouterx/proxy/internal/handlerutil"
	"zrouterx/proxy/internal/models"
)

// Bulk edit for API keys (port(serenhope) key bulk edit).
//
// PATCH /api/keys/bulk — { ids, patch }.
//
// One body is applied to every selected key in one call, through the same
// applyApiKeyUpdate the single-key PUT uses — a bulk edit cannot drift from
// the single-key rules (validation, merged values, audit, auth-cache
// invalidation). The keys are loaded in one batched read
// (db.GetApiKeysByIDs); a key that disappeared between the tick and the Apply
// is reported in `missing` and dropped, and a key whose apply fails is
// reported in `failed` — neither fails the whole call.
//
// Scope: every field PUT /api/keys/{id} accepts, except the ones that must
// never be bulk-set. The key material, the secret value and the permission
// map stay out on purpose (serenhope's bulk dialog): `permissions` is the
// endpoint-permission map, and there is no field at all for the secret — the
// key is an argon2id verifier plus a lookup hash, and no endpoint reads or
// rewrites them. A bulk body carrying any of those fields, or a field the
// single-key endpoint does not know, is refused before any write.
//
// Divergence note: serenhope later removed `ipWhitelist` from its key
// endpoints entirely, so it is gone from their bulk edit too. ZRouterX still
// accepts and enforces it on the single-key endpoint, so it stays accepted
// here as well — dropping it from bulk alone would make the two endpoints
// disagree about the same field.
const maxBulkEditKeys = 200

// bulkAPIKeyPatchFields is every field apiKeyUpdateRequest accepts, minus
// `permissions` (the permission map, excluded above).
var bulkAPIKeyPatchFields = map[string]bool{
	"rateLimitRpm": true, "rateLimitTpm": true, "rateLimitConcurrency": true,
	"rateLimitRph": true, "rateLimitRpd": true,
	"tokenQuota": true, "queueTimeoutMs": true,
	"limitMicros": true, "limitTokens": true, "budgetPeriod": true,
	"alertPct": true, "hardCutoff": true,
	"expiresAt": true, "metadata": true, "planId": true, "name": true,
	"access":         true,
	"dailyCostLimit": true, "ipWhitelist": true, "systemPrompt": true,
	"allowedProviders": true, "allowedCombos": true, "allowedKinds": true,
	"requestLimit": true, "requestResetInterval": true, "limitKind": true,
}

// bulkAPIKeyForbiddenFields names the fields a bulk body must never carry,
// with the reason the refusal gives. `permissions` is the permission map;
// the rest are key material by another name.
var bulkAPIKeyForbiddenFields = map[string]string{
	"permissions": "the permission map is not changed in bulk",
	"key":         "the key material is not changed in bulk",
	"keyHash":     "the key material is not changed in bulk",
	"lookupHash":  "the key material is not changed in bulk",
	"keyDisplay":  "the key material is not changed in bulk",
	"secret":      "the key material is not changed in bulk",
	"isActive":    "use the batch Enable/Pause actions instead",
}

// validateBulkAPIKeyPatch checks the key-independent rules of a bulk patch:
// every numeric cap non-negative, every enum in its set, every free-form
// field through the same validators the single-key update uses. It is the
// bulk handler's early refusal for a patch no key could accept; the per-key
// apply re-checks everything before writing its own row.
func validateBulkAPIKeyPatch(patch apiKeyUpdateRequest) error {
	for field, v := range map[string]*int{
		"rateLimitRpm": patch.RateLimitRPM, "rateLimitTpm": patch.RateLimitTPM,
		"rateLimitConcurrency": patch.RateLimitConcurrency, "tokenQuota": patch.TokenQuota,
		"rateLimitRph": patch.RateLimitRPH, "rateLimitRpd": patch.RateLimitRPD,
		"queueTimeoutMs": patch.QueueTimeoutMs, "alertPct": patch.AlertPct,
		"requestResetInterval": patch.RequestResetInterval,
	} {
		if v != nil && *v < 0 {
			return errBulkPatch(field + ": must be zero (unlimited) or a positive count")
		}
	}
	if patch.AlertPct != nil && *patch.AlertPct > 100 {
		return errBulkPatch("alertPct: must be between 0 and 100")
	}
	for field, v := range map[string]*int64{
		"limitMicros": patch.LimitMicros, "limitTokens": patch.LimitTokens,
		"requestLimit": patch.RequestLimit,
	} {
		if v != nil && *v < 0 {
			return errBulkPatch(field + ": must be zero or a positive amount")
		}
	}
	if patch.BudgetPeriod != nil {
		period := strings.TrimSpace(*patch.BudgetPeriod)
		if period != "" && !db.IsValidPlanPeriod(period) {
			return errBulkPatch("budgetPeriod: must be daily, weekly, monthly or total")
		}
	}
	if patch.ExpiresAt != nil {
		if err := validateAPIKeyExpiry(strings.TrimSpace(*patch.ExpiresAt)); err != nil {
			return err
		}
	}
	if patch.Metadata != nil {
		if err := validateAPIKeyMetadata(strings.TrimSpace(*patch.Metadata)); err != nil {
			return err
		}
	}
	if patch.Name != nil && len(strings.TrimSpace(*patch.Name)) > maxAPIKeyNameLen {
		return errBulkPatch("name is too long")
	}
	if patch.Access != nil {
		if _, err := validateKeyAccess(patch.Access); err != nil {
			return err
		}
	}
	if patch.DailyCostLimit != nil && *patch.DailyCostLimit < 0 {
		return errBulkPatch("dailyCostLimit: must be zero (unlimited) or a positive amount")
	}
	if patch.IPWhitelist != nil {
		if err := validateAPIKeyIPWhitelist(strings.TrimSpace(*patch.IPWhitelist)); err != nil {
			return err
		}
	}
	if patch.SystemPrompt != nil {
		if err := validateAPIKeySystemPrompt(*patch.SystemPrompt); err != nil {
			return err
		}
	}
	for field, v := range map[string]*string{
		"allowedProviders": patch.AllowedProviders,
		"allowedCombos":    patch.AllowedCombos,
	} {
		if v != nil {
			if err := validateAPIKeyAllowedList(field, strings.TrimSpace(*v), false); err != nil {
				return err
			}
		}
	}
	if patch.AllowedKinds != nil {
		if err := validateAPIKeyAllowedList("allowedKinds", strings.TrimSpace(*patch.AllowedKinds), true); err != nil {
			return err
		}
	}
	if patch.LimitKind != nil {
		kind := strings.TrimSpace(*patch.LimitKind)
		if kind != "" && !models.IsValidLimitKind(kind) {
			return errBulkPatch("limitKind: must be tokens, cost or requests")
		}
	}
	return nil
}

// bulkAPIKeyFailure is one key whose apply failed after the shared checks
// passed, so the caller can retry or inspect exactly that row.
type bulkAPIKeyFailure struct {
	ID    string `json:"id"`
	Error string `json:"error"`
}

// HandleBulkEditApiKeys handles PATCH /api/keys/bulk.
func (h *DashboardHandler) HandleBulkEditApiKeys(w http.ResponseWriter, r *http.Request) {
	body, err := io.ReadAll(r.Body)
	if err != nil {
		handlerutil.WriteJSONError(w, http.StatusBadRequest, "failed to read body")
		return
	}
	defer r.Body.Close()

	var req struct {
		IDs   []string       `json:"ids"`
		Patch map[string]any `json:"patch"`
	}
	if err := json.Unmarshal(body, &req); err != nil {
		handlerutil.WriteJSONError(w, http.StatusBadRequest, "invalid JSON")
		return
	}

	ids := dedupeBulkKeys(req.IDs)
	if len(ids) == 0 {
		handlerutil.WriteJSONError(w, http.StatusBadRequest, "No keys selected")
		return
	}
	if len(ids) > maxBulkEditKeys {
		handlerutil.WriteJSONError(w, http.StatusBadRequest, "Select at most 200 keys at once")
		return
	}
	if len(req.Patch) == 0 {
		handlerutil.WriteJSONError(w, http.StatusBadRequest, "No changes given")
		return
	}
	for field := range req.Patch {
		if reason, forbidden := bulkAPIKeyForbiddenFields[field]; forbidden {
			handlerutil.WriteJSONError(w, http.StatusBadRequest,
				"Field \""+field+"\" cannot be changed in bulk: "+reason)
			return
		}
		if !bulkAPIKeyPatchFields[field] {
			handlerutil.WriteJSONError(w, http.StatusBadRequest,
				"Field \""+field+"\" cannot be changed in bulk")
			return
		}
	}
	encoded, err := json.Marshal(req.Patch)
	if err != nil {
		handlerutil.WriteJSONError(w, http.StatusBadRequest, "patch cannot be encoded")
		return
	}
	var patch apiKeyUpdateRequest
	if err := json.Unmarshal(encoded, &patch); err != nil {
		handlerutil.WriteJSONError(w, http.StatusBadRequest, "patch fields have the wrong type")
		return
	}

	// Key-independent validation, once, before any write: a limitKind no key
	// may carry, or a negative cap, is a property of the patch, not of any
	// one key, so it refuses the whole call here instead of landing in the
	// per-key `failed` list after the keys before it were already written.
	// It mirrors the checks applyApiKeyUpdate performs per key — the apply
	// stays the authority (a row the checks cannot see could still refuse),
	// this is the early refusal.
	if err := validateBulkAPIKeyPatch(patch); err != nil {
		handlerutil.WriteJSONError(w, http.StatusBadRequest, err.Error())
		return
	}

	// Shared validation, once, before any write: a plan id the database does
	// not know would otherwise fail on the first key after the caller already
	// believed the call had started. The per-key apply re-checks it — this
	// is the early refusal, not the only one.
	if patch.PlanID != nil {
		if planID := strings.TrimSpace(*patch.PlanID); planID != "" {
			if _, err := h.Repo.GetPlan(planID); err != nil {
				handlerutil.WriteJSONError(w, http.StatusBadRequest, "unknown plan: "+planID)
				return
			}
		}
	}

	// One batched read for the whole selection: which ids exist is answered
	// here, so the per-key apply never has to re-read its row.
	existing, err := h.Repo.GetApiKeysByIDs(ids)
	if err != nil {
		handlerutil.WriteJSONError(w, http.StatusInternalServerError, err.Error())
		return
	}

	updated := make([]string, 0, len(ids))
	missing := make([]string, 0)
	failed := make([]bulkAPIKeyFailure, 0)
	for _, id := range ids {
		row, ok := existing[id]
		if !ok || row == nil {
			missing = append(missing, id)
			continue
		}
		// The same validation, merge, writes, audit and cache invalidation
		// the single-key PUT performs — reused, not duplicated. A failure
		// here is a per-row failure (a database error, not a shared
		// validation miss, which the checks above already caught), so the
		// keys before it stay applied and the rest are still attempted.
		if _, status, err := h.applyApiKeyUpdate(r, id, patch, row); err != nil {
			failed = append(failed, bulkAPIKeyFailure{ID: id, Error: err.Error()})
			_ = status
			continue
		}
		updated = append(updated, id)
	}

	handlerutil.WriteJSON(w, http.StatusOK, map[string]any{
		"updated": updated,
		"missing": missing,
		"failed":  failed,
		"applied": req.Patch,
	})
}
