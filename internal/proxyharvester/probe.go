// 9RouterX — this file is part of a port maintained by https://github.com/yanstd888/ — https://t.me/aiclub_id
// ZRouterX — fork of 9RouterX by yanstd888 (https://github.com/yanstd888/9routerx), maintained by zaiyin (https://github.com/zaiyin/zrouterx)
package proxyharvester

// Network seams for the harvester: every call the daemon makes to the
// network goes through one of these interfaces, so unit tests substitute
// fakes and the suite stays offline.

import (
	"bufio"
	"context"
	"fmt"
	"io"
	"net"
	"net/http"
	"net/url"
	"strconv"
	"strings"
	"time"
)

// Fetcher pulls one feed body. The production fetcher enforces the
// reference's 4s timeout and a body cap: a feed is untrusted input, and
// an unbounded read is a memory leak with a schedule.
type Fetcher interface {
	Fetch(ctx context.Context, feedURL string) (string, error)
}

// Dialer answers whether a candidate's TCP port is reachable at all.
// The production dialer enforces the reference's 800ms precheck with an
// explicit timeout, so a SYN dropped by a firewall settles as dead
// instead of hanging the worker.
type Dialer interface {
	Alive(ctx context.Context, hostPort string) bool
}

// ProbeResult is the verdict of one trace probe through a candidate.
type ProbeResult struct {
	OK        bool
	EgressIP  string
	Loc       string
	LatencyMs int64
}

// Prober verifies a candidate end to end: a real request through it to
// the Cloudflare trace endpoint, which reports the egress address.
type Prober interface {
	Probe(ctx context.Context, hostPort string) (ProbeResult, error)
}

// HTTPFetcher is the production Fetcher: one GET per feed, 4s timeout,
// 2 MiB body cap, http/https only.
type HTTPFetcher struct {
	Client *http.Client
}

// Fetch implements Fetcher.
func (f HTTPFetcher) Fetch(ctx context.Context, feedURL string) (string, error) {
	parsed, err := url.Parse(strings.TrimSpace(feedURL))
	if err != nil || (parsed.Scheme != "http" && parsed.Scheme != "https") || parsed.Host == "" {
		return "", fmt.Errorf("proxyharvester: feed URL must be http(s): %q", feedURL)
	}
	timeoutCtx, cancel := context.WithTimeout(ctx, FeedFetchTimeout)
	defer cancel()
	client := f.Client
	if client == nil {
		client = http.DefaultClient
	}
	req, err := http.NewRequestWithContext(timeoutCtx, http.MethodGet, parsed.String(), nil)
	if err != nil {
		return "", fmt.Errorf("proxyharvester: build feed request: %w", err)
	}
	req.Header.Set("User-Agent", "Mozilla/5.0")
	resp, err := client.Do(req)
	if err != nil {
		return "", fmt.Errorf("proxyharvester: fetch feed: %w", err)
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		return "", fmt.Errorf("proxyharvester: feed answered HTTP %d", resp.StatusCode)
	}
	body, err := io.ReadAll(io.LimitReader(resp.Body, 2<<20))
	if err != nil {
		return "", fmt.Errorf("proxyharvester: read feed body: %w", err)
	}
	return string(body), nil
}

// TCPDialer is the production Dialer: one TCP handshake with an explicit
// 800ms timeout. The timeout is set on the dialer itself, not only on the
// context, so a dropped SYN cannot outlive it.
type TCPDialer struct {
	Timeout time.Duration
}

// Alive implements Dialer.
func (d TCPDialer) Alive(ctx context.Context, hostPort string) bool {
	host, portStr, err := net.SplitHostPort(hostPort)
	if err != nil || host == "" {
		return false
	}
	if port, err := strconv.Atoi(portStr); err != nil || port <= 0 || port > 65535 {
		return false
	}
	timeout := d.Timeout
	if timeout <= 0 {
		timeout = TCPPrecheckTimeout
	}
	dialer := &net.Dialer{Timeout: timeout}
	conn, err := dialer.DialContext(ctx, "tcp", hostPort)
	if err != nil {
		return false
	}
	_ = conn.Close()
	return true
}

// TCPPrecheckTimeout bounds one TCP precheck (reference: 800ms).
const TCPPrecheckTimeout = 800 * time.Millisecond

// ProbeTimeout bounds one trace probe through a candidate (reference:
// 2500ms).
const ProbeTimeout = 2500 * time.Millisecond

// TraceURL is the endpoint a probe fetches through the candidate. The
// response body carries ip= (egress address) and loc= (country code).
const TraceURL = "https://1.1.1.1/cdn-cgi/trace"

// TraceProber is the production Prober: GET the trace URL through the
// candidate as an HTTP proxy, parse ip= and loc= out of the body. The
// transport is closed explicitly after every probe — a graceful close can
// hang on a half-open tunnel, so the connection is destroyed instead,
// exactly as the reference's 2026-11-11 fix does with dispatcher.destroy.
type TraceProber struct {
	TraceURL string
	Timeout  time.Duration
}

// Probe implements Prober.
func (p TraceProber) Probe(ctx context.Context, hostPort string) (ProbeResult, error) {
	proxyURL, err := url.Parse("http://" + strings.TrimSpace(hostPort))
	if err != nil || proxyURL.Host == "" {
		return ProbeResult{}, fmt.Errorf("proxyharvester: bad candidate %q", hostPort)
	}
	timeout := p.Timeout
	if timeout <= 0 {
		timeout = ProbeTimeout
	}
	traceURL := p.TraceURL
	if traceURL == "" {
		traceURL = TraceURL
	}
	transport := &http.Transport{
		Proxy:             http.ProxyURL(proxyURL),
		DisableKeepAlives: true,
	}
	defer transport.CloseIdleConnections()
	client := &http.Client{Transport: transport, Timeout: timeout}
	probeCtx, cancel := context.WithTimeout(ctx, timeout)
	defer cancel()
	start := time.Now()
	req, err := http.NewRequestWithContext(probeCtx, http.MethodGet, traceURL, nil)
	if err != nil {
		return ProbeResult{}, fmt.Errorf("proxyharvester: build probe request: %w", err)
	}
	req.Header.Set("User-Agent", "ZeroRoute")
	resp, err := client.Do(req)
	if err != nil {
		return ProbeResult{}, fmt.Errorf("proxyharvester: probe via %s: %w", hostPort, err)
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		return ProbeResult{}, fmt.Errorf("proxyharvester: probe answered HTTP %d", resp.StatusCode)
	}
	body, err := io.ReadAll(io.LimitReader(resp.Body, 64*1024))
	if err != nil {
		return ProbeResult{}, fmt.Errorf("proxyharvester: read probe body: %w", err)
	}
	ip, loc := ParseTrace(string(body))
	if ip == "" {
		return ProbeResult{}, fmt.Errorf("proxyharvester: probe body carries no ip=")
	}
	return ProbeResult{OK: true, EgressIP: ip, Loc: loc, LatencyMs: time.Since(start).Milliseconds()}, nil
}

// ParseTrace reads a cdn-cgi/trace body: ip= is the egress address, loc=
// the country code. Either may be absent; a body with no ip= is not a
// usable probe result.
func ParseTrace(body string) (ip, loc string) {
	scanner := bufio.NewScanner(strings.NewReader(body))
	for scanner.Scan() {
		line := strings.TrimSpace(scanner.Text())
		key, value, ok := strings.Cut(line, "=")
		if !ok {
			continue
		}
		switch strings.TrimSpace(key) {
		case "ip":
			ip = strings.TrimSpace(value)
		case "loc":
			loc = strings.TrimSpace(value)
		}
	}
	return ip, loc
}
