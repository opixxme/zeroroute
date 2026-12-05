// Package branddns pins CodeBuddy / WorkBuddy host resolution to public DNS.
//
// Port of 9capn open-sse/utils/brandDns.js. The CDN behind CodeBuddy /
// WorkBuddy answers its A record with the blackhole 0.0.0.1 for some
// resolvers and the real address for others; a resolver that hands out the
// blackhole poisons that host consistently, so every call to it dies as a
// connect timeout (9capn measured 10_554 ms before the pin, 66 ms with it).
// The device flow surfaces it as "no device code for codebuddy-intl", and
// the same poison takes token refresh, usage metering and chat with it.
//
// Brand hosts are resolved through public resolvers here, the blackhole
// answer is refused, and the socket is pinned to the address we vetted.
// Only the address is pinned — TLS still verifies the hostname the caller
// asked for, so an on-path attacker presenting a different certificate is
// still rejected.
//
// Two deliberate limits, same as the reference:
//
//   - Hosts outside the brands keep the system resolver untouched.
//   - A brand host we cannot resolve is left to the system resolver too.
//     The pin only ever removes a poisoned answer; it never invents one,
//     and it never turns a working setup into a failing one.
//
// One deliberate deviation from the reference: when the vetted address
// itself cannot be dialled, the error is returned as-is instead of
// retrying through the system resolver. A second dial against the poisoned
// answer would hang until the dial timeout and would defeat the chat
// path's fast failover to the next account; the resolution fallback above
// already covers the case where the pin has nothing trustworthy to dial.
package branddns

import (
	"context"
	"net"
	"net/http"
	"strings"
	"sync"
	"time"
)

// publicDNSServers are the resolvers brand hosts are asked of, one by one.
// Overridable in tests to point at a fake local UDP DNS server.
var publicDNSServers = []string{"1.1.1.1", "1.0.0.1", "8.8.8.8"}

// blockedIPs are answers that are never usable, mirroring the reference's
// BLOCKED_IPS. The loopback/private guard in usableBrandIP covers the rest.
var blockedIPs = map[string]bool{
	"0.0.0.0":   true,
	"0.0.0.1":   true,
	"127.0.0.1": true,
	"::":        true,
	"::1":       true,
}

// brandDNSCacheTTL bounds how long a vetted answer is reused; failures are
// never cached, so a blip cannot outlive itself.
const brandDNSCacheTTL = 5 * time.Minute

// brandDNSLookupTimeout bounds one public-resolver query.
const brandDNSLookupTimeout = 3 * time.Second

type brandDNSCacheEntry struct {
	ip      string
	expires time.Time
}

var (
	brandDNSCacheMu sync.Mutex
	brandDNSCache   = map[string]brandDNSCacheEntry{}
)

// IsBrandHost reports whether host is codebuddy.ai / workbuddy.ai or one of
// their subdomains. A trailing dot and a port are tolerated so the check is
// safe on raw URL hosts as well as bare names.
func IsBrandHost(host string) bool {
	h := strings.ToLower(strings.TrimSpace(host))
	h = strings.TrimSuffix(h, ".")
	if strings.HasPrefix(h, "[") && strings.HasSuffix(h, "]") {
		h = h[1 : len(h)-1]
	}
	if h == "codebuddy.ai" || h == "workbuddy.ai" {
		return true
	}
	return strings.HasSuffix(h, ".codebuddy.ai") || strings.HasSuffix(h, ".workbuddy.ai")
}

// DialContext wraps base so brand hosts are dialled at a vetted public-DNS
// address while every other host passes through untouched. When no proxy is
// set the dialer receives the brand hostname directly, so the pin applies;
// when a proxy is set the dialer receives the proxy's address instead and
// the wrapper is a no-op for that hop.
func DialContext(base func(ctx context.Context, network, address string) (net.Conn, error)) func(ctx context.Context, network, address string) (net.Conn, error) {
	if base == nil {
		d := &net.Dialer{Timeout: 30 * time.Second}
		base = d.DialContext
	}
	return func(ctx context.Context, network, address string) (net.Conn, error) {
		host, port, err := net.SplitHostPort(address)
		if err != nil || !IsBrandHost(host) {
			return base(ctx, network, address)
		}
		if ip, ok := resolveBrandIPCached(ctx, host); ok {
			return base(ctx, network, net.JoinHostPort(ip, port))
		}
		return base(ctx, network, address)
	}
}

// WrapTransport clones t and pins brand hosts on the clone's DialContext.
// The original transport is left untouched, so callers that share the
// process-wide http.DefaultTransport never mutate it.
func WrapTransport(t *http.Transport) *http.Transport {
	if t == nil {
		return nil
	}
	c := t.Clone()
	c.DialContext = DialContext(c.DialContext)
	return c
}

// PinnedDefaultTransport returns a clone of http.DefaultTransport with
// brand hosts pinned, for clients that otherwise dial through the default
// transport (device flow, usage fetch, OAuth refresh).
func PinnedDefaultTransport() *http.Transport {
	if dt, ok := http.DefaultTransport.(*http.Transport); ok {
		return WrapTransport(dt)
	}
	return WrapTransport(&http.Transport{Proxy: http.ProxyFromEnvironment})
}

func resolveBrandIPCached(ctx context.Context, host string) (string, bool) {
	key := strings.ToLower(strings.TrimSpace(host))
	brandDNSCacheMu.Lock()
	if e, ok := brandDNSCache[key]; ok && time.Now().Before(e.expires) {
		brandDNSCacheMu.Unlock()
		return e.ip, true
	}
	brandDNSCacheMu.Unlock()

	ip, ok := resolveBrandIP(ctx, key)
	if !ok {
		return "", false
	}
	brandDNSCacheMu.Lock()
	brandDNSCache[key] = brandDNSCacheEntry{ip: ip, expires: time.Now().Add(brandDNSCacheTTL)}
	brandDNSCacheMu.Unlock()
	return ip, true
}

// resolveBrandIP asks the public resolvers one by one for the first usable
// IPv4 answer, "" when none of them has one. The resolver's Dial ignores
// the system-configured server address and dials the chosen public server
// instead — the stdlib Resolver has no server list of its own.
//
// The exchange runs over TCP, not UDP: DNS-over-TCP is mandatory for
// servers (RFC 7766) and works through egress filters that drop UDP, while
// a brand-host lookup happens at most once per cache TTL. The resolver
// picks the stream round-trip itself when Dial hands it a TCP connection.
func resolveBrandIP(ctx context.Context, host string) (string, bool) {
	for _, server := range publicDNSServers {
		srv := server
		r := &net.Resolver{
			PreferGo: true,
			Dial: func(ctx context.Context, network, address string) (net.Conn, error) {
				// The entries are bare IPs in production; a test entry
				// may already carry its port.
				target := srv
				if _, _, err := net.SplitHostPort(srv); err != nil {
					target = net.JoinHostPort(srv, "53")
				}
				d := &net.Dialer{Timeout: brandDNSLookupTimeout}
				return d.DialContext(ctx, "tcp", target)
			},
		}
		sctx, cancel := context.WithTimeout(ctx, brandDNSLookupTimeout)
		addrs, err := r.LookupIP(sctx, "ip4", host)
		cancel()
		if err != nil {
			continue
		}
		for _, a := range addrs {
			if ip := usableBrandIP(a); ip != "" {
				return ip, true
			}
		}
	}
	return "", false
}

// usableBrandIP returns the dotted-quad form of an IPv4 answer, or "" when
// the answer must not be trusted. IPv4 only, like the reference's
// resolve4; a blackhole, loopback or private answer is refused so the
// caller falls back to the system resolver instead of dialling poison.
func usableBrandIP(ip net.IP) string {
	if ip == nil {
		return ""
	}
	v4 := ip.To4()
	if v4 == nil {
		return ""
	}
	s := v4.String()
	if blockedIPs[s] {
		return ""
	}
	if v4.IsLoopback() || v4.IsPrivate() || v4.IsUnspecified() {
		return ""
	}
	return s
}
