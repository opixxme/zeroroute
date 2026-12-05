// 9RouterX — this file is part of a port maintained by https://github.com/yanstd888/ — https://t.me/aiclub_id
// ZRouterX — fork of 9RouterX by yanstd888 (https://github.com/yanstd888/9routerx), maintained by zaiyin (https://github.com/zaiyin/zrouterx)
package proxy

import (
	"context"
	"errors"
	"net"
	"net/http"
	"net/url"
	"os"
	"strconv"
	"strings"
	"sync"
	"syscall"
	"time"

	"zrouterx/proxy/internal/branddns"
	"zrouterx/proxy/internal/constants"
	"zrouterx/proxy/internal/netguard"
)

var (
	// ErrSSRFBlocked is returned when an outbound dial attempts to reach a private,
	// loopback, link-local, or cloud metadata IP address without authorization.
	ErrSSRFBlocked = errors.New("request to private/reserved IP blocked by SSRF protection")
)

type allowLoopbackKey struct{}

// WithAllowLoopback returns a child context that permits connections to loopback
// addresses (127.0.0.1, ::1, localhost). Used for local-by-design providers
// like ollama-local.
func WithAllowLoopback(ctx context.Context) context.Context {
	return context.WithValue(ctx, allowLoopbackKey{}, true)
}

// IsLoopbackAllowed reports whether loopback connections are permitted in the context.
func IsLoopbackAllowed(ctx context.Context) bool {
	if ctx == nil {
		return false
	}
	v, _ := ctx.Value(allowLoopbackKey{}).(bool)
	return v
}

// IsPrivateIP reports whether an IP address is private, loopback, link-local,
// cloud metadata, carrier-grade-NAT, or reserved.
//
// The predicate lives in internal/netguard so that every layer which has to
// answer this question can answer it the same way without an import cycle —
// internal/proxy already imports internal/translator. The copy that lived here
// checked only net.IP's stdlib predicates and so missed 100.64.0.0/10, which
// puts Alibaba Cloud's metadata endpoint (100.100.100.200) inside a range the
// guard called public.
//
// A caller that legitimately targets a private address — an ollama on loopback,
// a provider behind a Tailscale overlay — is served by WithAllowLoopback and
// ALLOW_PRIVATE_NETWORKING, which short-circuit the guard rather than needing
// it to be lenient.
func IsPrivateIP(ip net.IP) bool {
	return netguard.IsPrivateOrReserved(ip)
}

// IsPrivateNetworkingAllowed reports whether connections to private/local IPs
// are globally permitted via ALLOW_PRIVATE_NETWORKING=true/1.
func IsPrivateNetworkingAllowed() bool {
	v := strings.TrimSpace(os.Getenv("ALLOW_PRIVATE_NETWORKING"))
	if b, err := strconv.ParseBool(v); err == nil {
		return b
	}
	return false
}

// dnsCacheTTL and dnsErrorCacheTTL bound how long a resolved hostname (or its
// lookup failure) is reused, mirroring upstream O-1: every dial re-resolved
// the host, so a provider under load paid a DNS round trip per request and a
// dead resolver multiplied every failure.
const (
	dnsCacheTTL      = 45 * time.Second
	dnsErrorCacheTTL = 3 * time.Second
)

// addrCacheEntry is one cached resolution. The timestamp is taken BEFORE the
// lookup runs, so a slow resolve shortens the entry's usable lifetime — the
// same convention upstream O-1 pins.
type addrCacheEntry struct {
	addr string
	err  error
	at   time.Time
	ttl  time.Duration
}

// addrCache memoises hostname resolutions for the safe dialer. Entries are
// keyed by host and never bounded: the set of hosts a gateway dials is the
// set of providers it routes to, which is small and operator-chosen.
type addrCache struct {
	mu      sync.Mutex
	entries map[string]addrCacheEntry
	ttl     time.Duration
	errTTL  time.Duration
	now     func() time.Time
	resolve func(context.Context, string) (string, error)
}

// sharedAddrCache is the process-wide resolution memoire; every safe dialer
// branch shares it so concurrent transports for one host also share answers.
var sharedAddrCache = newAddrCache()

func newAddrCache() *addrCache {
	return &addrCache{
		entries: make(map[string]addrCacheEntry),
		ttl:     dnsCacheTTL,
		errTTL:  dnsErrorCacheTTL,
		now:     time.Now,
		resolve: func(ctx context.Context, host string) (string, error) {
			addrs, err := net.DefaultResolver.LookupIPAddr(ctx, host)
			if err != nil {
				return "", err
			}
			for _, a := range addrs {
				ip := netguard.ParseIP(a.String())
				if ip != nil && !ip.IsLoopback() {
					return ip.String(), nil
				}
			}
			if len(addrs) > 0 {
				// Every answer is loopback or unparseable; the first is still
				// the honest answer for the dial path — the SSRF guard below
				// then refuses it, which is the correct outcome.
				return addrs[0].String(), nil
			}
			return "", errors.New("dns: no addresses for " + host)
		},
	}
}

// get returns the cached address for host, resolving on a miss or expiry.
func (c *addrCache) get(ctx context.Context, host string) (string, error) {
	now := c.now()
	c.mu.Lock()
	if entry, ok := c.entries[host]; ok && now.Sub(entry.at) < entry.ttl {
		c.mu.Unlock()
		return entry.addr, entry.err
	}
	c.mu.Unlock()

	addr, err := c.resolve(ctx, host)

	c.mu.Lock()
	if c.entries == nil {
		c.entries = make(map[string]addrCacheEntry)
	}
	ttl := c.ttl
	if err != nil {
		ttl = c.errTTL
	}
	c.entries[host] = addrCacheEntry{addr: addr, err: err, at: now, ttl: ttl}
	c.mu.Unlock()
	return addr, err
}

// cachedDialer wraps a net.Dialer with the shared DNS memoire. The SSRF
// ControlContext hook still runs after resolution on the base dialer, so a
// hostname that resolves to a private address stays blocked (DNS rebinding
// is answered by the same layer that always answered it).
type cachedDialer struct {
	base  *net.Dialer
	cache *addrCache
}

func (d *cachedDialer) DialContext(ctx context.Context, network, address string) (net.Conn, error) {
	host, port, err := net.SplitHostPort(address)
	if err != nil {
		// Not host:port — hand it to the base dialer unchanged.
		return d.base.DialContext(ctx, network, address)
	}
	if net.ParseIP(host) != nil {
		// A literal address needs no lookup and keeps its own guard path.
		return d.base.DialContext(ctx, network, address)
	}
	resolved, err := d.cache.get(ctx, host)
	if err != nil {
		return nil, err
	}
	return d.base.DialContext(ctx, network, net.JoinHostPort(resolved, port))
}

// newSafeDialerForProxyWithCache builds the safe dialer with the given DNS
// memoire attached.
func newSafeDialerForProxyWithCache(allow *proxyAllowlist, cache *addrCache) *cachedDialer {
	return &cachedDialer{base: newSafeDialerForProxy(allow), cache: cache}
}

// NewSafeDialer returns a *net.Dialer equipped with an active socket ControlContext
// hook that aborts connection attempts to private or reserved IP addresses after
// DNS resolution (mitigating DNS rebinding).
func NewSafeDialer() *net.Dialer {
	return newSafeDialerForProxy(ambientProxyAllowlist())
}

// proxyAllowlist holds the outbound-proxy endpoints a transport is allowed to
// dial even though they resolve to a private address.
//
// The socket-level guard exists to stop a *request* from reaching an internal
// address. A request routed through an outbound proxy never dials the target at
// all — the proxy does — so applying the guard to the proxy's own address
// protects nothing and breaks the operator's egress path instead. That is the
// reported failure: an operator running the proxy on loopback (a local CONNECT
// proxy for DNS, a sandbox sidecar, the common Termux setup) had every upstream
// call answered with
//
//	proxyconnect tcp: dial tcp 127.0.0.1:8888: request to private/reserved IP
//	blocked by SSRF protection ... (strictProxy=true)
//
// The set is bounded because a connection pool can rotate endpoints; past the
// bound the first entries stay (they are the ones a pool reuses).
type proxyAllowlist struct {
	mu    sync.RWMutex
	hosts map[string]struct{}
}

// proxyAllowlistMax bounds the remembered proxy endpoints.
const proxyAllowlistMax = 64

func newProxyAllowlist(hosts ...string) *proxyAllowlist {
	a := &proxyAllowlist{}
	for _, h := range hosts {
		a.allow(h)
	}
	return a
}

// allow records hostPort ("127.0.0.1:8888", "proxy.example") as a permitted
// dial target.
//
// Matching happens in allows, on the dial address Go hands ControlContext —
// which is a resolved "ip:port", never a name. A literal address therefore
// matches exactly, and a proxy URL written without a port exempts its host on
// any port (the operator named that host as their proxy; the port is implied by
// the scheme). A proxy named by hostname is resolved to its addresses by
// proxyAllowlistForHost at construction time, so it matches too; see there.
func (a *proxyAllowlist) allow(hostPort string) {
	if a == nil || hostPort == "" {
		return
	}
	a.mu.Lock()
	defer a.mu.Unlock()
	if a.hosts == nil {
		a.hosts = make(map[string]struct{}, 4)
	}
	if _, ok := a.hosts[hostPort]; ok {
		return
	}
	if len(a.hosts) >= proxyAllowlistMax {
		return
	}
	a.hosts[hostPort] = struct{}{}
}

// allows reports whether address matches a remembered proxy endpoint. address is
// the dial target as the ControlContext receives it ("host:port"); a proxy URL
// without an explicit port is remembered bare, so the bare host is tried too.
func (a *proxyAllowlist) allows(address, host string) bool {
	if a == nil {
		return false
	}
	a.mu.RLock()
	defer a.mu.RUnlock()
	if len(a.hosts) == 0 {
		return false
	}
	if _, ok := a.hosts[address]; ok {
		return true
	}
	_, ok := a.hosts[host]
	return ok
}

// proxyAllowlistForHost remembers a proxy endpoint (host or host:port) and
// every address its hostname resolves to. The cached dialer rewrites a
// hostname to its resolved IP before ControlContext sees the dial, so a
// hostname entry alone never matches a proxy that resolves to a private
// address — the exact case of a sandbox egress proxy (hatch-egress-proxy
// resolves to CGNAT space), whose every upstream call then died with
// ErrSSRFBlocked before it could CONNECT. The lookup runs once, at transport
// construction, never in the dial path; a failed lookup degrades to the
// hostname entry alone, i.e. today's behaviour.
func proxyAllowlistForHost(hostPort string) *proxyAllowlist {
	allow := newProxyAllowlist(hostPort)
	host, port, err := net.SplitHostPort(hostPort)
	if err != nil {
		// No port: the entry is a bare host.
		host, port = hostPort, ""
	}
	if net.ParseIP(host) != nil {
		return allow
	}
	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()
	addrs, err := net.DefaultResolver.LookupHost(ctx, host)
	if err != nil {
		return allow
	}
	for _, ip := range addrs {
		if port != "" {
			allow.allow(net.JoinHostPort(ip, port))
		}
		allow.allow(ip)
	}
	return allow
}

// proxyFromEnvironment is http.ProxyFromEnvironment, indirect so a test can
// supply a proxy without mutating the process environment: the stdlib caches
// the environment on first use for the life of the process, which would make an
// env-driven test depend on whether an earlier call had already frozen it.
// The transports install this resolver (see NewSafeTransportForProxy), so in
// production it is the stdlib function itself — which is also what
// proxyFuncIsAssigned compares against to tell an ambient proxy from an
// assigned one.
var proxyFromEnvironment = http.ProxyFromEnvironment

// ambientProxyURL reports the proxy the environment installs for outbound
// requests, or nil when the environment asks for a direct dial. no_proxy is
// resolved for a public host: an environment that only excludes internal
// targets still proxies this one.
func ambientProxyURL() *url.URL {
	req := &http.Request{URL: &url.URL{Scheme: "https", Host: "proxy-target.invalid"}}
	u, err := proxyFromEnvironment(req)
	if err != nil || u == nil || u.Host == "" {
		return nil
	}
	return u
}

// ambientProxyAllowlist permits the environment's own proxy endpoint.
func ambientProxyAllowlist() *proxyAllowlist {
	if u := ambientProxyURL(); u != nil {
		return proxyAllowlistForHost(u.Host)
	}
	return nil
}

// newSafeDialerForProxy returns NewSafeDialer's dialer with the given proxy
// endpoints exempted from the private-IP guard. A nil allowlist behaves exactly
// like NewSafeDialer.
//
// This hook is the resolved-address layer of the SSRF posture: ControlContext
// runs after DNS, and `address` is the "ip:port" the connection will actually
// use, so a hostname that resolved to something internal is refused here even
// though its name looked public at the URL layer (dispatch_guard.go, which
// intentionally judges literals only and never resolves). An address the URL
// layer admitted because the operator opted in still has to get past this hook:
// the WithAllowLoopback marker admits only loopback, everything else needs
// ALLOW_PRIVATE_NETWORKING.
func newSafeDialerForProxy(allow *proxyAllowlist) *net.Dialer {
	return &net.Dialer{
		Timeout:   30 * time.Second,
		KeepAlive: 30 * time.Second,
		ControlContext: func(ctx context.Context, network, address string, c syscall.RawConn) error {
			if IsPrivateNetworkingAllowed() {
				return nil
			}
			host, _, err := net.SplitHostPort(address)
			if err != nil {
				host = address
			}
			// The operator's own egress proxy is not the SSRF surface: the
			// request never reaches an internal target through it that the
			// request-scoped checks above have not already judged.
			if allow.allows(address, host) {
				return nil
			}
			// netguard.ParseIP strips an IPv6 zone. net.ParseIP answers nil
			// for "::1%lo", and the nil branch below is "not an address, let
			// it through" — so a zoned literal dialled a loopback or metadata
			// target this hook exists to refuse.
			ip := netguard.ParseIP(host)
			if ip != nil {
				if ip.IsLoopback() && IsLoopbackAllowed(ctx) {
					return nil
				}
				if IsPrivateIP(ip) {
					return ErrSSRFBlocked
				}
			}
			return nil
		},
	}
}

// NewSafeTransport returns an *http.Transport configured with production pool
// defaults and an active SSRF-filtering DialContext. t.Proxy is the
// environment resolver, so the stdlib honours HTTP_PROXY/HTTPS_PROXY, and the
// dialer permits whatever endpoint that environment names.
//
// A nil Proxy would NOT do that: in Go a nil Proxy means "no proxy at all"
// (only http.DefaultTransport sets ProxyFromEnvironment explicitly), so the
// earlier nil here silently bypassed the operator's egress proxy and every
// upstream call dialled direct — fatal wherever direct egress is filtered
// ("tls: first record does not look like a TLS handshake"). The field holds
// the package resolver rather than the stdlib func so tests can stub it; in
// production it is http.ProxyFromEnvironment, which is also what
// proxiesViaAssignment compares against to tell an ambient proxy from an
// assigned one.
func NewSafeTransport() *http.Transport {
	return NewSafeTransportForProxy("")
}

// NewSafeTransportForProxy returns NewSafeTransport's transport for a caller
// that installs its own proxy: the proxy is set on the transport and its
// endpoint is exempted from the private-IP guard. An empty or unparseable
// proxyURL falls back to the ambient path, so a malformed pool URL cannot
// silently turn into a direct dial.
func NewSafeTransportForProxy(proxyURL string) *http.Transport {
	t := constants.DefaultHTTPTransportConfig.NewTransport()
	if proxyURL != "" {
		if u, err := url.Parse(proxyURL); err == nil && u.Host != "" {
			t.Proxy = http.ProxyURL(u)
			t.DialContext = newSafeDialerForProxyWithCache(proxyAllowlistForHost(u.Host), sharedAddrCache).DialContext
			// The dialer receives the proxy's own address here, never a
			// brand host, so the pin below is a no-op on this leg — it
			// is wrapped uniformly so the direct leg cannot drift.
			t.DialContext = branddns.DialContext(t.DialContext)
			return t
		}
	}
	// No assigned proxy: honour the environment's own egress proxy. This must
	// be an explicit assignment — see NewSafeTransport above for why nil
	// does not mean "use the environment".
	t.Proxy = proxyFromEnvironment
	t.DialContext = newSafeDialerForProxyWithCache(ambientProxyAllowlist(), sharedAddrCache).DialContext
	t.DialContext = branddns.DialContext(t.DialContext)
	return t
}
