// 9RouterX — source port and modifications by https://github.com/yanstd888/ — https://t.me/aiclub_id
// ZRouterX — fork of 9RouterX by yanstd888 (https://github.com/yanstd888/9routerx), maintained by zaiyin (https://github.com/zaiyin/zrouterx)
//go:build !windows

package oauth

import (
	"context"
	"encoding/binary"
	"encoding/json"
	"errors"
	"io"
	"net"
	"os"
	"path/filepath"
	"strings"
	"sync/atomic"
	"testing"
	"time"
)

// fakeLeaseBroker serves one canned response per connection on a unix socket.
type fakeLeaseBroker struct {
	t        *testing.T
	listener net.Listener
	calls    atomic.Int32
	respond  func(req map[string]any) map[string]any
}

func newFakeLeaseBroker(t *testing.T, dataDir string, respond func(req map[string]any) map[string]any) *fakeLeaseBroker {
	t.Helper()
	run := filepath.Join(dataDir, "run")
	if err := os.MkdirAll(run, 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(run, leaseCapabilityFile), []byte(strings.Repeat("A", 43)), 0o600); err != nil {
		t.Fatal(err)
	}
	ln, err := net.Listen("unix", filepath.Join(run, leaseSocketFile))
	if err != nil {
		t.Fatal(err)
	}
	b := &fakeLeaseBroker{t: t, listener: ln, respond: respond}
	go func() {
		for {
			conn, err := ln.Accept()
			if err != nil {
				return
			}
			go b.serve(conn)
		}
	}()
	t.Cleanup(func() { ln.Close() })
	return b
}

func (b *fakeLeaseBroker) serve(conn net.Conn) {
	defer conn.Close()
	var prefix [4]byte
	if _, err := io.ReadFull(conn, prefix[:]); err != nil {
		return
	}
	n := binary.BigEndian.Uint32(prefix[:])
	if n == 0 || n > LeaseMaxFrameBytes {
		return
	}
	payload := make([]byte, n)
	if _, err := io.ReadFull(conn, payload); err != nil {
		return
	}
	var req map[string]any
	if err := json.Unmarshal(payload, &req); err != nil {
		return
	}
	b.calls.Add(1)
	resp := b.respond(req)
	frame, err := encodeLeaseFrame(resp)
	if err != nil {
		return
	}
	_, _ = conn.Write(frame)
}

func leaseOKResponse(token string, expiresAtMs int64) map[string]any {
	return map[string]any{
		"ok": true,
		"result": map[string]any{
			"accessToken": token,
			"expiresAtMs": expiresAtMs,
			"generation":  7,
			"status":      "authenticated",
		},
	}
}

func TestRequestLeaseAgainstFakeBroker(t *testing.T) {
	ResetLeaseManagersForTest()
	dir := t.TempDir()
	broker := newFakeLeaseBroker(t, dir, func(req map[string]any) map[string]any {
		if req["method"] != "lease" {
			return map[string]any{"ok": false, "error": map[string]any{"code": "INVALID_REQUEST"}}
		}
		return leaseOKResponse("leased-token-1", time.Now().Add(10*time.Minute).UnixMilli())
	})
	tok, err := RequestLease(context.Background(), dir, 5*time.Minute)
	if err != nil {
		t.Fatalf("RequestLease: %v", err)
	}
	if tok.AccessToken != "leased-token-1" || tok.Generation != 7 {
		t.Errorf("token = %+v, want leased-token-1 generation 7", tok)
	}
	if broker.calls.Load() != 1 {
		t.Errorf("broker calls = %d, want 1", broker.calls.Load())
	}
}

func TestGetLeaseTokenCachesAndInvalidates(t *testing.T) {
	ResetLeaseManagersForTest()
	dir := t.TempDir()
	broker := newFakeLeaseBroker(t, dir, func(req map[string]any) map[string]any {
		return leaseOKResponse("leased-token-2", time.Now().Add(10*time.Minute).UnixMilli())
	})
	tok1, err := GetLeaseToken(context.Background(), dir)
	if err != nil {
		t.Fatalf("GetLeaseToken: %v", err)
	}
	tok2, err := GetLeaseToken(context.Background(), dir)
	if err != nil {
		t.Fatalf("GetLeaseToken (cached): %v", err)
	}
	if tok1.AccessToken != tok2.AccessToken {
		t.Errorf("cached token changed: %q vs %q", tok1.AccessToken, tok2.AccessToken)
	}
	if broker.calls.Load() != 1 {
		t.Errorf("broker calls = %d, want 1 (second call must hit the cache)", broker.calls.Load())
	}
	InvalidateLeaseToken(dir)
	if _, err := GetLeaseToken(context.Background(), dir); err != nil {
		t.Fatalf("GetLeaseToken after invalidate: %v", err)
	}
	if broker.calls.Load() != 2 {
		t.Errorf("broker calls = %d, want 2 after invalidate", broker.calls.Load())
	}
}

func TestRequestLeaseStatusAgainstFakeBroker(t *testing.T) {
	dir := t.TempDir()
	newFakeLeaseBroker(t, dir, func(req map[string]any) map[string]any {
		return map[string]any{
			"ok": true,
			"result": map[string]any{
				"status":      "authenticated",
				"generation":  3,
				"expiresAtMs": time.Now().Add(4 * time.Minute).UnixMilli(),
			},
		}
	})
	st, err := RequestLeaseStatus(context.Background(), dir)
	if err != nil {
		t.Fatalf("RequestLeaseStatus: %v", err)
	}
	if st.Status != "authenticated" || st.Generation != 3 {
		t.Errorf("status = %+v, want authenticated generation 3", st)
	}
}

func TestLeaseBrokerErrorPropagatesCode(t *testing.T) {
	dir := t.TempDir()
	newFakeLeaseBroker(t, dir, func(req map[string]any) map[string]any {
		return map[string]any{"ok": false, "error": map[string]any{"code": "AUTH_REQUIRED"}}
	})
	_, err := RequestLease(context.Background(), dir, time.Minute)
	if err == nil {
		t.Fatal("broker error must fail the lease")
	}
	var le *LeaseError
	if !errors.As(err, &le) || le.Code != "AUTH_REQUIRED" {
		t.Errorf("err = %v, want LeaseError AUTH_REQUIRED", err)
	}
}
