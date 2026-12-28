// 9RouterX — derived from the work of https://github.com/yanstd888/ — port and modifications by the maintainers — https://t.me/aiclub_id
// ZRouterX — fork of 9RouterX by yanstd888 (https://github.com/yanstd888/9routerx), maintained by zaiyin (https://github.com/zaiyin/zrouterx)
package dashboard

import (
	"net/http"

	"zrouterx/proxy/internal/handlerutil"
	"zrouterx/proxy/internal/middleware"
)

// HandleGetApiKeyRateLimitUsage handles GET /api/keys/{id}/rate-limit-usage.
//
// It reports the live per-key usage the Endpoint page renders — requests in
// the current minute/hour/day windows, TPM-charged tokens this minute, and
// requests in flight — read off the same limiter the data plane enforces, so
// the numbers the operator sees are the windows a request is actually judged
// against. The counters are in-memory and reset on restart, like the windows
// themselves; a handler built outside a boot (no limiter wired) answers
// zeros rather than inventing numbers.
func (h *DashboardHandler) HandleGetApiKeyRateLimitUsage(w http.ResponseWriter, r *http.Request) {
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
	usage := rateLimitUsageFor(h.Limiter, id)
	handlerutil.WriteJSON(w, http.StatusOK, map[string]any{
		"id":                   id,
		"rateLimitRpm":         intOrZero(existing.RateLimitRPM),
		"rateLimitTpm":         intOrZero(existing.RateLimitTPM),
		"rateLimitConcurrency": intOrZero(existing.RateLimitConcurrency),
		"rateLimitRph":         intOrZero(existing.RateLimitRPH),
		"rateLimitRpd":         intOrZero(existing.RateLimitRPD),
		"usage":                usage,
	})
}

// rateLimitUsageFor snapshots one key's live usage, or zeros when no limiter
// is wired (tests, tooling). The zero value is the honest answer there: the
// process has no windows to read, and the listing must not fabricate them.
func rateLimitUsageFor(limiter *middleware.RateLimiter, keyID string) middleware.KeyRateUsage {
	if limiter == nil {
		return middleware.KeyRateUsage{}
	}
	return limiter.UsageSnapshot(keyID)
}
