// 9RouterX — source port and modifications by https://github.com/yanstd888/ — https://t.me/aiclub_id
// ZRouterX — fork of 9RouterX by yanstd888 (https://github.com/yanstd888/9routerx), maintained by zaiyin (https://github.com/zaiyin/zrouterx)
package chat

import (
	"context"
	"errors"
	"fmt"
	"net/http"
	"strings"

	"zrouterx/proxy/internal/handlerutil"
	"zrouterx/proxy/internal/log"
	"zrouterx/proxy/internal/providers"
	"zrouterx/proxy/internal/proxyfitness"
)

// Proxy-pool fitness marking — port of the MIBP fork's pool-fitness idea
// (mhiqrambg/9router-mibp-version): when a request fails in a way that blames
// the EGRESS rather than the account, the pool that served the attempt is
// marked unfit for the provider::model scope, so the picker skips it until
// the cooldown expires. The mark is advisory (5 minutes) and never touches
// account health: a bad egress must not park a healthy account.

// markPoolUnfitOnEgressError records an unfit mark for the pool that served a
// failed attempt, when the failure looks like an egress block. It is a no-op
// when the attempt used no pool, when fitness is disabled, or in a probe
// context (a probe measures reachability; it must not cool a pool down).
func (h *ChatHandler) markPoolUnfitOnEgressError(ctx context.Context, provider, model string, connData *ConnectionData, err error) {
	if h == nil || connData == nil || connData.ProxyPoolID == "" || err == nil {
		return
	}
	if !proxyfitness.Enabled() {
		return
	}
	if handlerutil.IsProbeContext(ctx) {
		return
	}
	var ue *upstreamError
	if !errors.As(err, &ue) {
		return
	}
	reason, ok := egressBlockReason(provider, ue)
	if !ok {
		return
	}
	poolID := connData.ProxyPoolID
	proxyfitness.MarkUnfit(poolID, proxyfitness.Scope(provider, model), reason)
	log.Warn("proxy-fitness", "pool marked unfit for scope", "pool", poolID,
		"provider", provider, "model", model, "reason", reason)
}

// egressBlockReason classifies an upstream failure as an egress block and
// returns the mark reason. An account-scoped failure (bad key, spent balance,
// model deprecation) is NOT an egress block and returns ok=false: marking it
// would dodge a pool that did nothing wrong while the account keeps failing
// everywhere.
func egressBlockReason(provider string, ue *upstreamError) (string, bool) {
	if ue == nil {
		return "", false
	}
	// The OpenCode free-tier gate refuses per egress, not per account: the
	// account is healthy, the egress is not.
	if isOpencodeFreeTierRefusal(provider, ue) {
		return fmt.Sprintf("HTTP %d: OpenCode free-tier refusal for this egress", ue.StatusCode), true
	}
	body := strings.ToLower(string(ue.Body))
	switch ue.StatusCode {
	case http.StatusFound, http.StatusMovedPermanently, http.StatusTemporaryRedirect, http.StatusPermanentRedirect:
		// A redirect to a block/sorry page (the gemini-web 302 shape).
		return fmt.Sprintf("HTTP %d: upstream redirect (block/sorry page)", ue.StatusCode), true
	case http.StatusForbidden:
		if sig := egressBlockSignal(body, "region", "country", "not available in your", "abuse", "sorry", "limited mode", "limited-mode", "unusual traffic", "verify you are human", "captcha", "free tier", "free-tier"); sig != "" {
			return fmt.Sprintf("HTTP 403: %s", sig), true
		}
	case http.StatusTooManyRequests:
		if sig := egressBlockSignal(body, "abuse", "sorry", "limited mode", "limited-mode", "free tier", "free-tier", "freeusagelimiterror", "freetiererror", "country", "region", "unusual traffic", "verify you are human", "captcha"); sig != "" {
			return fmt.Sprintf("HTTP 429: %s", sig), true
		}
		// A bare 429 on a NoAuth/free-tier provider is egress-scoped: the
		// egress IS the identity there, so the limit belongs to the pool.
		if providers.IsNoAuthProvider(provider) {
			return "HTTP 429: rate limit on a no-auth provider (egress-scoped)", true
		}
	case http.StatusServiceUnavailable:
		if sig := egressBlockSignal(body, "abuse", "sorry", "limited mode", "limited-mode", "overloaded", "capacity"); sig != "" {
			return fmt.Sprintf("HTTP 503: %s", sig), true
		}
	}
	return "", false
}

// egressBlockSignal returns the first egress-block phrase found in the
// lowercased body, or "" when none matches.
func egressBlockSignal(body string, signals ...string) string {
	for _, sig := range signals {
		if strings.Contains(body, sig) {
			return sig
		}
	}
	return ""
}
