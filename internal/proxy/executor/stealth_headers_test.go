// 9RouterX — source port and modifications by https://github.com/yanstd888/ — https://t.me/aiclub_id
// ZRouterX — fork of 9RouterX by yanstd888 (https://github.com/yanstd888/9routerx), maintained by zaiyin (https://github.com/zaiyin/zrouterx)
package executor

import (
	"bufio"
	"fmt"
	"net"
	"net/http"
	"net/url"
	"strings"
	"testing"
	"time"

	"zrouterx/proxy/internal/proxy"
)

// TestStealthProxyFromCarriesTheConnectionProxy proves the shared proxy
// recovery still sees an assigned pool after the chat handler wraps the
// client's transport.
//
// The chat path resolves the pool into the transport before the executor runs,
// and wraps it in FallbackTransport (or the strict-pool wrapper for a strict
// assignment). A recovery that asserted *http.Transport directly would see
// only the wrapper, return "", and the stealth client would dial direct —
// which the sandbox answers with plaintext and fails the TLS handshake.
func TestStealthProxyFromCarriesTheConnectionProxy(t *testing.T) {
	proxyURL, err := url.Parse("http://proxy.example:8080")
	if err != nil {
		t.Fatalf("parse proxy url: %v", err)
	}
	reference := &http.Client{Transport: &http.Transport{Proxy: http.ProxyURL(proxyURL)}}
	if got := stealthProxyFrom(reference); got != "http://proxy.example:8080" {
		t.Errorf("stealthProxyFrom() = %q, want the assigned proxy", got)
	}

	// A connection with no pool must yield no proxy, so the direct path is
	// unchanged rather than accidentally routed somewhere.
	if got := stealthProxyFrom(&http.Client{}); got != "" {
		t.Errorf("stealthProxyFrom() = %q, want empty for a transport with no proxy", got)
	}
	if got := stealthProxyFrom(nil); got != "" {
		t.Errorf("stealthProxyFrom(nil) = %q, want empty", got)
	}

	// FallbackTransport wrapper (the chat handler's client) must not drop
	// the assigned proxy.
	fallbackClient := &http.Client{
		Transport: proxy.NewFallbackTransport(reference.Transport),
	}
	if got := stealthProxyFrom(fallbackClient); got != "http://proxy.example:8080" {
		t.Errorf("stealthProxyFrom() through FallbackTransport = %q, want the assigned proxy", got)
	}

	// Strict-pool wrapper must keep the pool proxy for the same reason:
	// dropping it would send a strict connection out over the direct IP.
	strictClient := proxy.ForbidDirectReplay(reference)
	if got := stealthProxyFrom(strictClient); got != "http://proxy.example:8080" {
		t.Errorf("stealthProxyFrom() through ForbidDirectReplay = %q, want the assigned proxy", got)
	}

	// FallbackTransport over a plain base still dials direct.
	plainFallbackClient := &http.Client{
		Transport: proxy.NewFallbackTransport(&http.Transport{}),
	}
	if got := stealthProxyFrom(plainFallbackClient); got != "" {
		t.Errorf("stealthProxyFrom() through FallbackTransport over plain base = %q, want empty", got)
	}
}

// newLocalConnectProxy starts a TCP listener that answers one CONNECT with
// "200 Connection Established" and then closes, and reports the CONNECT
// request line it saw.
//
// It is the shared stub for the stealth-client CONNECT tests: the request
// cannot complete past the stub, so a test that asserts the CONNECT arrived
// proves the client actually used the proxy instead of timing out on the
// CONNECT write.
func newLocalConnectProxy(t *testing.T) (proxyURL *url.URL, sawConnect chan string) {
	t.Helper()
	ln, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatalf("listen CONNECT proxy: %v", err)
	}
	t.Cleanup(func() { _ = ln.Close() })

	sawConnect = make(chan string, 1)
	go func() {
		conn, err := ln.Accept()
		if err != nil {
			return
		}
		defer conn.Close()
		reader := bufio.NewReader(conn)
		line, err := reader.ReadString('\n')
		if err != nil {
			return
		}
		for {
			header, err := reader.ReadString('\n')
			if err != nil || header == "\r\n" || header == "\n" {
				break
			}
		}
		sawConnect <- strings.TrimSpace(line)
		_, _ = fmt.Fprint(conn, "HTTP/1.1 200 Connection Established\r\n\r\n")
	}()

	proxyURL, err = url.Parse("http://" + ln.Addr().String())
	if err != nil {
		t.Fatalf("parse proxy url: %v", err)
	}
	return proxyURL, sawConnect
}

// assertProxySawConnect waits for the stub proxy to report the CONNECT it
// received, and fails when the request never arrived or went elsewhere.
func assertProxySawConnect(t *testing.T, sawConnect chan string, wantHost string) {
	t.Helper()
	select {
	case line := <-sawConnect:
		if !strings.Contains(line, "CONNECT "+wantHost) {
			t.Errorf("proxy saw %q, want a CONNECT to %s", line, wantHost)
		}
	case <-time.After(10 * time.Second):
		t.Fatal("proxy never received a CONNECT")
	}
}

// assertNoConnectTimeout fails when a request died on the CONNECT write.
//
// The client timeout doubles as the CONNECT deadline inside tls-client, so a
// zero timeout makes every proxied request fail instantly with an i/o timeout
// — while direct requests keep working. Any other failure is expected here:
// the stub proxy closes after the CONNECT, so the TLS handshake cannot
// complete.
func assertNoConnectTimeout(t *testing.T, err error) {
	t.Helper()
	if err != nil && strings.Contains(err.Error(), "i/o timeout") {
		t.Errorf("request failed with i/o timeout, the CONNECT never completed: %v", err)
	}
}
