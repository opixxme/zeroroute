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
	return resp, err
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
