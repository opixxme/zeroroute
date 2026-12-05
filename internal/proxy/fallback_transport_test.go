// 9RouterX — this file is part of a port maintained by https://github.com/yanstd888/ — https://t.me/aiclub_id
// ZRouterX — fork of 9RouterX by yanstd888 (https://github.com/yanstd888/9routerx), maintained by zaiyin (https://github.com/zaiyin/zrouterx)
package proxy

import (
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync/atomic"
	"testing"
)

// TestFallbackTransportRetriesStaleSocket pins the fresh-socket replay (9capn
// v0.5.116): an edge that dropped the keep-alive socket answers the reuse
// with a 502, and the transport must replay once on a fresh connection
// instead of serving the edge's failure to the client.
func TestFallbackTransportRetriesStaleSocket(t *testing.T) {
	var hits atomic.Int32
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if hits.Add(1) == 1 {
			w.WriteHeader(http.StatusBadGateway)
			_, _ = w.Write([]byte("bad gateway"))
			return
		}
		w.WriteHeader(http.StatusOK)
		_, _ = w.Write([]byte("ok"))
	}))
	defer srv.Close()

	tr := NewFallbackTransport(srv.Client().Transport)
	client := &http.Client{Transport: tr}
	resp, err := client.Get(srv.URL)
	if err != nil {
		t.Fatalf("Get: %v", err)
	}
	defer resp.Body.Close()
	body, _ := io.ReadAll(resp.Body)
	if resp.StatusCode != http.StatusOK || string(body) != "ok" {
		t.Errorf("Get = %d %q, want 200 ok", resp.StatusCode, body)
	}
	if got := hits.Load(); got != 2 {
		t.Errorf("upstream saw %d requests, want 2 (one stale 502 + one replay)", got)
	}
}

// A second 502 is the upstream's, not the socket's: exactly one replay.
func TestFallbackTransportRetriesStaleSocketOnce(t *testing.T) {
	var hits atomic.Int32
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		hits.Add(1)
		w.WriteHeader(http.StatusBadGateway)
	}))
	defer srv.Close()

	tr := NewFallbackTransport(srv.Client().Transport)
	client := &http.Client{Transport: tr}
	resp, err := client.Get(srv.URL)
	if err != nil {
		t.Fatalf("Get: %v", err)
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusBadGateway {
		t.Errorf("Get = %d, want 502", resp.StatusCode)
	}
	if got := hits.Load(); got != 2 {
		t.Errorf("upstream saw %d requests, want 2 (one replay, no more)", got)
	}
}

// A transport error on the first attempt (the classic dead-socket EOF) is
// replayed the same way.
func TestFallbackTransportRetriesTransportError(t *testing.T) {
	var hits atomic.Int32
	srv := httptest.NewUnstartedServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if hits.Add(1) == 1 {
			// Drop the connection without a response: the client sees EOF,
			// the signature of a socket the edge silently closed.
			hj, ok := w.(http.Hijacker)
			if !ok {
				t.Error("hijack unsupported")
				return
			}
			conn, _, err := hj.Hijack()
			if err != nil {
				t.Errorf("hijack: %v", err)
				return
			}
			_ = conn.Close()
			return
		}
		w.WriteHeader(http.StatusOK)
		_, _ = w.Write([]byte("ok"))
	}))
	srv.Start()
	defer srv.Close()

	tr := NewFallbackTransport(srv.Client().Transport)
	client := &http.Client{Transport: tr}
	resp, err := client.Get(srv.URL)
	if err != nil {
		t.Fatalf("Get: %v", err)
	}
	defer resp.Body.Close()
	body, _ := io.ReadAll(resp.Body)
	if resp.StatusCode != http.StatusOK || string(body) != "ok" {
		t.Errorf("Get = %d %q, want 200 ok", resp.StatusCode, body)
	}
	if got := hits.Load(); got != 2 {
		t.Errorf("upstream saw %d requests, want 2", got)
	}
}

// A healthy 200 is never replayed, and a 4xx — or a 503/504, which is the
// upstream's own verdict rather than a dead socket — is not a socket failure.
func TestFallbackTransportDoesNotReplayHealthyResponses(t *testing.T) {
	for _, status := range []int{http.StatusOK, http.StatusNotFound, http.StatusTooManyRequests, http.StatusServiceUnavailable, http.StatusGatewayTimeout} {
		var hits atomic.Int32
		srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			hits.Add(1)
			w.WriteHeader(status)
		}))
		tr := NewFallbackTransport(srv.Client().Transport)
		client := &http.Client{Transport: tr}
		resp, err := client.Get(srv.URL)
		if err != nil {
			t.Fatalf("Get(%d): %v", status, err)
		}
		_, _ = io.Copy(io.Discard, resp.Body)
		_ = resp.Body.Close()
		srv.Close()
		if got := hits.Load(); got != 1 {
			t.Errorf("status %d: upstream saw %d requests, want 1", status, got)
		}
	}
}

// A POST with a body is replayed from the buffered copy.
func TestFallbackTransportReplaysPostBody(t *testing.T) {
	var hits atomic.Int32
	var bodies []string
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		body, _ := io.ReadAll(r.Body)
		bodies = append(bodies, string(body))
		if hits.Add(1) == 1 {
			w.WriteHeader(http.StatusBadGateway)
			return
		}
		w.WriteHeader(http.StatusOK)
	}))
	defer srv.Close()

	tr := NewFallbackTransport(srv.Client().Transport)
	client := &http.Client{Transport: tr}
	resp, err := client.Post(srv.URL, "application/json", strings.NewReader(`{"prompt":"hi"}`))
	if err != nil {
		t.Fatalf("Post: %v", err)
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		t.Errorf("Post = %d, want 200", resp.StatusCode)
	}
	if len(bodies) != 2 || bodies[0] != `{"prompt":"hi"}` || bodies[1] != `{"prompt":"hi"}` {
		t.Errorf("upstream bodies = %v, want the same body twice", bodies)
	}
}
