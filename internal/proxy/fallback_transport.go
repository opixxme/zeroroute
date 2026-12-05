// 9RouterX — this file is part of a port maintained by https://github.com/yanstd888/ — https://t.me/aiclub_id
// ZRouterX — fork of 9RouterX by yanstd888 (https://github.com/yanstd888/9routerx), maintained by zaiyin (https://github.com/zaiyin/zrouterx)
package proxy

import (
	"bytes"
	"io"
	"net/http"

	"zrouterx/proxy/internal/branddns"
	"zrouterx/proxy/internal/constants"
	"zrouterx/proxy/internal/log"
)

// FallbackTransport intercepts outbound HTTP requests and automatically retries
// via a direct connection (Proxy: nil) if the environment proxy or local sandbox proxy
// refuses the connection (CONNECT tunnel failed, 403 Forbidden, blocked-by-allowlist).
var defaultDirectTransport = newDirectSafeTransport()

// newDirectSafeTransport builds the FallbackTransport escape leg: a safe
// transport that dials the target itself (Proxy: nil). NewSafeTransport
// honours the ambient proxy, so it cannot serve as the leg that routes around
// a refused one; this keeps the SSRF-filtering dialer with no proxy endpoint
// exempted.
func newDirectSafeTransport() *http.Transport {
	t := constants.DefaultHTTPTransportConfig.NewTransport()
	t.DialContext = newSafeDialerForProxyWithCache(nil, sharedAddrCache).DialContext
	// The escape leg dials the target itself, so a brand host retried here
	// gets the same public-DNS pin as the base leg.
	t.DialContext = branddns.DialContext(t.DialContext)
	return t
}

type FallbackTransport struct {
	Base   http.RoundTripper
	Direct http.RoundTripper
}

// RoundTrip executes the HTTP request through Base, falling back to Direct if Base suffers a proxy refusal.
func (t *FallbackTransport) RoundTrip(req *http.Request) (*http.Response, error) {
	base := t.Base
	if base == nil {
		base = http.DefaultTransport
	}
	direct := t.Direct
	if direct == nil {
		direct = defaultDirectTransport
	}

	// Buffer body if present and not replayable
	var bodyBytes []byte
	if req.Body != nil && req.GetBody == nil {
		var err error
		bodyBytes, err = io.ReadAll(req.Body)
		if err != nil {
			return nil, err
		}
		_ = req.Body.Close()
		req.Body = io.NopCloser(bytes.NewReader(bodyBytes))
		req.GetBody = func() (io.ReadCloser, error) {
			return io.NopCloser(bytes.NewReader(bodyBytes)), nil
		}
	}

	resp, err := base.RoundTrip(req)
	if isProxyFailure(err, resp) {
		// The direct retry replaces this error, so log it here: otherwise
		// the only trace of a refused proxy is the retry's own error,
		// which misattributes the cause (same pattern as doDirectOrClient).
		status := 0
		if resp != nil {
			status = resp.StatusCode
		}
		log.Warn("proxy", "base transport failed, falling back to direct", "url", req.URL.String(), "status", status, "error", err)
		if resp != nil && resp.Body != nil {
			_ = resp.Body.Close()
		}
		directReq := req.Clone(req.Context())
		if req.GetBody != nil {
			directReq.Body, _ = req.GetBody()
		}
		return direct.RoundTrip(directReq)
	}
	if isStaleSocketFailure(err, resp) && req.Context().Err() == nil && replayableRequest(req) {
		// Dead keep-alive socket (9capn v0.5.116: "stop reusing dead
		// keep-alive sockets silently dropped by upstream edges"). An edge
		// that silently dropped the socket answers the reuse with EOF, a
		// reset, or a 502 — and the stdlib transport keeps handing the dead
		// socket out until its 90s idle TTL expires, so every request in
		// the window fails the same way. Close the idle pool so the single
		// replay below dials a fresh socket instead of re-drawing the dead
		// one. One replay only: a second failure is the upstream's, not the
		// socket's.
		//
		// 503/504 are NOT retried: they are the upstream's own verdict
		// ("service unavailable", "gateway timeout"), not a dead socket —
		// and a silent transport replay would double the attempts the
		// combo seat budget accounts for (TestComboSeatAttemptBudget*).
		status := 0
		if resp != nil {
			status = resp.StatusCode
		}
		log.Warn("proxy", "stale keep-alive socket suspected, retrying on a fresh connection", "url", req.URL.String(), "status", status, "error", err)
		if resp != nil && resp.Body != nil {
			_, _ = io.Copy(io.Discard, resp.Body)
			_ = resp.Body.Close()
		}
		closeIdleConnections(base)
		retryReq := req.Clone(req.Context())
		if req.GetBody != nil {
			retryReq.Body, _ = req.GetBody()
		}
		return base.RoundTrip(retryReq)
	}
	return resp, err
}

// isStaleSocketFailure reports whether the base leg failed in a way a dead
// keep-alive socket explains: a transport error (EOF, reset, timeout on a
// reused connection) or a 502 from an edge that dropped the socket. A 502
// the upstream itself produced is indistinguishable from a dead socket, so
// it is retried once too — one replay costs less than serving the edge's
// failure to the client. 503/504 are the upstream's own verdicts, not a
// dead socket, and are left alone (see the call site).
func isStaleSocketFailure(err error, resp *http.Response) bool {
	if err != nil {
		return true
	}
	if resp == nil {
		return false
	}
	return resp.StatusCode == http.StatusBadGateway
}

// replayableRequest reports whether the request can be sent a second time.
// The body was buffered above when GetBody was absent, so a request with a
// body always carries GetBody by this point.
func replayableRequest(req *http.Request) bool {
	return req.Body == nil || req.GetBody != nil
}

// idleConnectionCloser is the CloseIdleConnections method *http.Transport
// exposes; asserting the interface instead of the concrete type keeps the
// fresh-socket replay working through wrappers that forward it.
type idleConnectionCloser interface {
	CloseIdleConnections()
}

// closeIdleConnections drops the base leg's idle keep-alive pool so the next
// dial opens a fresh socket. A RoundTripper that does not expose the method
// (the tls-client stealth leg) simply keeps its own pool management.
func closeIdleConnections(rt http.RoundTripper) {
	if closer, ok := rt.(idleConnectionCloser); ok {
		closer.CloseIdleConnections()
	}
}

// NewFallbackTransport wraps a transport with automatic direct fallback on proxy refusal.
func NewFallbackTransport(base http.RoundTripper) http.RoundTripper {
	if base == nil {
		base = http.DefaultTransport
	}
	return &FallbackTransport{
		Base:   base,
		Direct: defaultDirectTransport,
	}
}
