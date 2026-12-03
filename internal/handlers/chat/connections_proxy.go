// 9RouterX — this file is part of a port maintained by https://github.com/yanstd888/ — https://t.me/aiclub_id
// ZRouterX — fork of 9RouterX by yanstd888 (https://github.com/yanstd888/9routerx), maintained by zaiyin (https://github.com/zaiyin/zrouterx)
package chat

import (
	"fmt"
	"net/http"
	"net/url"
	"strings"
	"sync"

	"zrouterx/proxy/internal/log"
	internalproxy "zrouterx/proxy/internal/proxy"
)

// maxProxyClients caps rotating-proxy growth: each entry pins a Transport
// plus idle sockets, so unbounded distinct URLs (residential rotation)
// would leak descriptors without eviction.
const maxProxyClients = 128

// strictCachePrefix namespaces the InsecureStrict-free, no-direct-replay
// variants in proxyClients: a strict pool and a lax one may point at the same
// URL, and sharing a client would leak the strict decision onto whichever
// connection asked second.
const strictCachePrefix = "strict\x00"

// relayCachePrefix namespaces relay clients in proxyClients. A relay and an
// HTTP proxy can name the same URL — a pool typed "http" whose host is a
// vercel.app deployment is recognised as a relay — so the two variants must not
// share a cache entry.
const relayCachePrefix = "relay\x00"

var (
	proxyClientsMu sync.RWMutex
	proxyClients   = make(map[string]*http.Client)
	// proxyPoolLogged tracks pool IDs already announced at debug level so the
	// "routing via proxy" line appears once per pool, not on every request.
	proxyPoolLogged sync.Map
)

// logProxyOnce records proxy usage once per pool at debug level, e.g.
// proxy routing requests via proxy pool pool=abc123 url=http://... type=http
// Run with LOG_LEVEL=debug and grep for "proxy" to confirm traffic uses the pool.
func logProxyOnce(poolID, proxyURLStr, proxyType string) {
	if poolID == "" {
		return
	}
	if _, loaded := proxyPoolLogged.LoadOrStore(poolID, true); loaded {
		return
	}
	if proxyType == "" {
		proxyType = "http"
	}
	log.Debug("proxy", "routing requests via proxy pool", "pool", poolID, "url", proxyURLStr, "type", proxyType)
}

// GetClientForConnection returns an http.Client configured with ProxyPool transport if set.
// A connection bound to a pool that cannot serve traffic gets the direct
// client when the assignment is lax, and an error when it is strict:
// silently dropping a strict pool would send the request out from the real
// IP, which is the one thing the assignment exists to prevent. A lax pool is
// a preference, not a guarantee — failing closed on it left a provider that
// can still answer unreachable while the operator's pool is down, and the
// dashboard already shows the connection as unusable. The binding is cleared
// on the returned connection data so the attempt is logged and treated as
// direct downstream (egress, strict marking, relay resolution).
func (h *ChatHandler) GetClientForConnection(connData *ConnectionData) (*http.Client, error) {
	return h.getClientForConnection(connData)
}

func (h *ChatHandler) getClientForConnection(connData *ConnectionData) (*http.Client, error) {
	if connData == nil {
		return h.Client, nil
	}

	var proxyURLStr string
	var proxyType string
	// The row's own flag, which the pool below may override. Seeding it here is
	// what makes a legacy connection's strict setting mean anything: the
	// declaration alone would leave it false for every connection that is not
	// bound to a pool.
	strictProxy := connData.StrictProxy
	// Whether the operator meant this connection to leave through a proxy at
	// all. Upstream gates its strictProxy refusal on exactly this
	// (decolua/9router#4333): executors such as Qoder set strictProxy to mean
	// "do not replay this request directly if the proxy fails" — a replayed
	// COSY signature answers 403 — not "a proxy must exist". With nothing
	// configured those callers must keep working direct, so a strict flag
	// alone may never turn into an error.
	proxyIntended := connData.ProxyPoolID != ""

	// 1. Resolve from ProxyPool. A pool that cannot serve traffic (deleted,
	// inactive, or carrying no URL) fails the request when the assignment is
	// strict, and degrades to the direct client otherwise: the pool is a
	// preference the operator's dashboard already shows as down, not a
	// guarantee, and the direct attempt is what the probe and transport
	// retry layers already do when a live proxy refuses. The binding is
	// cleared on the connection data so the attempt is logged and treated
	// as direct downstream (egress, strict marking, relay resolution).
	if connData.ProxyPoolID != "" {
		pool, err := h.Repo.GetProxyPool(connData.ProxyPoolID)
		poolID := connData.ProxyPoolID
		switch {
		case err != nil || pool == nil:
			if connData.StrictProxy {
				log.Warn("proxy", "assigned pool not found", "pool", poolID)
				return nil, fmt.Errorf("proxy pool %q is assigned but does not exist", poolID)
			}
			log.Warn("proxy", "assigned pool not found, falling back to direct", "pool", poolID)
			connData.ProxyPoolID = ""
		case !pool.IsActive:
			if pool.StrictProxy || connData.StrictProxy {
				log.Warn("proxy", "assigned pool is inactive", "pool", poolID)
				return nil, fmt.Errorf("proxy pool %q is assigned but inactive", poolID)
			}
			log.Warn("proxy", "assigned pool is inactive, falling back to direct", "pool", poolID)
			connData.ProxyPoolID = ""
		default:
			proxyURLStr = pool.NextURL()
			if proxyURLStr == "" {
				if pool.StrictProxy || connData.StrictProxy {
					log.Warn("proxy", "assigned pool has no url", "pool", poolID)
					return nil, fmt.Errorf("proxy pool %q is assigned but carries no url", poolID)
				}
				log.Warn("proxy", "assigned pool has no url, falling back to direct", "pool", poolID)
				connData.ProxyPoolID = ""
			} else {
				proxyType = pool.Type
				strictProxy = pool.StrictProxy
				// Name the pool for the log line. The lookup already happened, so this
				// costs nothing, and "Vercel Relay" answers a question a UUID cannot.
				connData.ResolvedProxyPool = pool.Name

				if pool.IsEdgeRelay() {
					// A relay is an HTTPS endpoint that forwards on x-relay-target /
					// x-relay-path, not a CONNECT proxy: dialing it with http.ProxyURL
					// answers "malformed HTTP status code" (see db.ProxyPool.IsEdgeRelay).
					//
					// The client carries the relay as a RoundTripper, so every provider
					// — including one added later, and every request an executor builds
					// itself — leaves through the relay without provider-specific code.
					// The dial moves; the request keeps the URL it was built for.
					logProxyOnce(connData.ProxyPoolID, proxyURLStr, proxyType)
					return h.relayClient(proxyURLStr), nil
				}
			}
		}
	}

	// 2. Fallback to legacy connection proxy
	if proxyURLStr == "" {
		proxyEnabled := connData.ConnectionProxyEnabled
		proxyURL := connData.ConnectionProxyURL
		if connData.ProviderSpecificData != nil {
			if u, ok := connData.ProviderSpecificData["vercelRelayUrl"].(string); ok && strings.TrimSpace(u) != "" {
				return h.relayClient(strings.TrimSpace(u)), nil
			}
			if en, ok := connData.ProviderSpecificData["connectionProxyEnabled"].(bool); ok {
				proxyEnabled = en
			}
			if u, ok := connData.ProviderSpecificData["connectionProxyUrl"].(string); ok {
				proxyURL = u
			}
			if sp, ok := connData.ProviderSpecificData["strictProxy"].(bool); ok {
				strictProxy = sp
			}
		}
		if proxyEnabled || strings.TrimSpace(proxyURL) != "" {
			proxyIntended = true
		}
		if proxyEnabled && proxyURL != "" {
			proxyURLStr = proxyURL
			proxyType = "http"
		}
	}

	if proxyURLStr == "" {
		if strictProxy && proxyIntended {
			// Strict mode means "never leave over the direct IP". A connection
			// that names a proxy, has one enabled, or is bound to a pool, but
			// resolves no usable URL, is exactly that case: an empty or
			// discarded URL would otherwise go straight out from the real
			// address while the dashboard shows it proxied (#4333).
			log.Error("proxy", "strict proxy enabled but none resolved", "pool", connData.ProxyPoolID, "proxyUrl", connData.ConnectionProxyURL)
			return nil, fmt.Errorf("%w: the connection enables a proxy but resolves none", internalproxy.ErrStrictProxyRequired)
		}
		return h.Client, nil
	}
	logProxyOnce(connData.ProxyPoolID, proxyURLStr, proxyType)

	parsedURL, err := url.Parse(proxyURLStr)
	if err == nil && (parsedURL.Scheme == "" || parsedURL.Host == "") {
		err = fmt.Errorf("no scheme or host in %q", proxyURLStr)
	}
	if err != nil {
		log.Warn("proxy", "invalid proxy pool url", "pool", connData.ProxyPoolID, "url", proxyURLStr, "error", err)
		// The operator named a proxy and the transport cannot dial it. Under a
		// strict connection that is a refusal, not a reason to leave directly.
		if connData.ProxyPoolID != "" {
			// The connection is bound to this pool, so a URL the transport
			// cannot parse is a broken assignment, not a missing one — unless
			// the assignment is lax, in which case it degrades to direct
			// like every other unusable pool above.
			if strictProxy || connData.StrictProxy {
				return nil, fmt.Errorf("proxy pool %q has an unparseable url", connData.ProxyPoolID)
			}
			log.Warn("proxy", "assigned pool url unparseable, falling back to direct", "pool", connData.ProxyPoolID)
			connData.ProxyPoolID = ""
			return h.Client, nil
		}
		if strictProxy {
			log.Error("proxy", "strict proxy enabled but proxy url invalid", "url", proxyURLStr)
			return nil, fmt.Errorf("%w: unparseable proxy url %q", internalproxy.ErrStrictProxyRequired, proxyURLStr)
		}
		return h.Client, nil
	}

	if proxyType == "http" || proxyType == "" {
		cacheKey := proxyURLStr
		if strictProxy {
			cacheKey = strictCachePrefix + proxyURLStr
		}
		proxyClientsMu.RLock()
		client, ok := proxyClients[cacheKey]
		proxyClientsMu.RUnlock()
		if ok {
			return client, nil
		}

		proxyClientsMu.Lock()
		defer proxyClientsMu.Unlock()
		if client, ok = proxyClients[cacheKey]; ok {
			return client, nil
		}
		// Evict idle sockets of a random victim when over cap (amortized O(1);
		// exact LRU is overkill — URLs are hot or dead, never warm).
		if len(proxyClients) >= maxProxyClients {
			for victimURL, victim := range proxyClients {
				victim.CloseIdleConnections()
				delete(proxyClients, victimURL)
				break
			}
		}

		baseTransport := internalproxy.NewSafeTransportForProxy(parsedURL.String())
		client = &http.Client{
			Transport: baseTransport,
			Timeout:   h.Client.Timeout,
		}
		if strictProxy {
			// The marker travels with the client, so every caller that dials a
			// strict pool — the chat forwarder, the media lanes, the executors —
			// refuses the direct replay in proxy.DoRequest without having to
			// thread a flag through each of them.
			client = internalproxy.ForbidDirectReplay(client)
		}
		proxyClients[cacheKey] = client
		return client, nil
	}

	// A pool type the transport cannot dial falls back to the connection's
	// plain client. Relay pools never reach here: they are answered above.
	return h.Client, nil
}

// relayClient is the client a relay pool hands out: the connection's own client
// with an edge relay wrapped around its transport.
//
// Clients are cached per relay URL for the same reason the CONNECT ones are —
// each pins a transport and its idle sockets — and the cache is the same map,
// namespaced so a relay and an HTTP proxy on one URL cannot share an entry.
func (h *ChatHandler) relayClient(relayURL string) *http.Client {
	cacheKey := relayCachePrefix + relayURL
	proxyClientsMu.RLock()
	client, ok := proxyClients[cacheKey]
	proxyClientsMu.RUnlock()
	if ok {
		return client
	}

	proxyClientsMu.Lock()
	defer proxyClientsMu.Unlock()
	if client, ok = proxyClients[cacheKey]; ok {
		return client
	}
	base := h.Client
	if base == nil {
		base = http.DefaultClient
	}
	if len(proxyClients) >= maxProxyClients {
		for victimURL, victim := range proxyClients {
			victim.CloseIdleConnections()
			delete(proxyClients, victimURL)
			break
		}
	}
	clone := *base
	clone.Transport = internalproxy.RelayTransport(relayURL, base.Transport)
	proxyClients[cacheKey] = &clone
	return &clone
}
