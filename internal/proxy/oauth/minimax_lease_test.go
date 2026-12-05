// 9RouterX — source port and modifications by https://github.com/yanstd888/ — https://t.me/aiclub_id
// ZRouterX — fork of 9RouterX by yanstd888 (https://github.com/yanstd888/9routerx), maintained by zaiyin (https://github.com/zaiyin/zrouterx)
package oauth

import (
	"bytes"
	"context"
	"encoding/binary"
	"errors"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

func TestEncodeDecodeLeaseFrame(t *testing.T) {
	frame, err := encodeLeaseFrame(leaseRequest{
		Version:    LeaseProtocolVersion,
		RequestID:  "zrx-test-1",
		Capability: strings.Repeat("A", 43),
		Method:     "status",
	})
	if err != nil {
		t.Fatalf("encodeLeaseFrame: %v", err)
	}
	if len(frame) < 4 || binary.BigEndian.Uint32(frame) != uint32(len(frame)-4) {
		t.Fatalf("frame prefix %v does not carry the payload length", frame[:4])
	}
	raw, err := decodeLeaseFrame(bytes.NewReader(frame))
	if err != nil {
		t.Fatalf("decodeLeaseFrame: %v", err)
	}
	if !bytes.Contains(raw, []byte(`"method":"status"`)) {
		t.Errorf("decoded frame %s does not carry the request", raw)
	}
}

func TestDecodeLeaseFrameRejectsOversize(t *testing.T) {
	prefix := make([]byte, 4)
	binary.BigEndian.PutUint32(prefix, LeaseMaxFrameBytes+1)
	if _, err := decodeLeaseFrame(bytes.NewReader(prefix)); err == nil {
		t.Fatal("oversize frame length must be rejected")
	} else {
		var le *LeaseError
		if !errors.As(err, &le) || le.Code != "PROTOCOL_MISMATCH" {
			t.Errorf("err = %v, want LeaseError PROTOCOL_MISMATCH", err)
		}
	}
}

func TestEncodeLeaseFrameRejectsOversize(t *testing.T) {
	huge := strings.Repeat("x", LeaseMaxFrameBytes)
	if _, err := encodeLeaseFrame(map[string]string{"data": huge}); err == nil {
		t.Fatal("oversize payload must be rejected")
	}
}

func TestResolveMcodeDataDir(t *testing.T) {
	t.Setenv("ZROUTERX_MINIMAX_DESKTOP_DATA_DIR", "")
	t.Setenv("MINIMAX_DESKTOP_DATA_DIR", "")
	if got := ResolveMcodeDataDir("/custom/dir"); got != "/custom/dir" {
		t.Errorf("override: got %q", got)
	}
	t.Setenv("ZROUTERX_MINIMAX_DESKTOP_DATA_DIR", "/env/zrx")
	t.Setenv("MINIMAX_DESKTOP_DATA_DIR", "/env/mibp")
	if got := ResolveMcodeDataDir(""); got != "/env/zrx" {
		t.Errorf("ZROUTERX_ env must win: got %q", got)
	}
	t.Setenv("ZROUTERX_MINIMAX_DESKTOP_DATA_DIR", "")
	if got := ResolveMcodeDataDir(""); got != "/env/mibp" {
		t.Errorf("MINIMAX_ fallback: got %q", got)
	}
	t.Setenv("MINIMAX_DESKTOP_DATA_DIR", "")
	if got := ResolveMcodeDataDir(""); !strings.HasSuffix(got, ".minimax") {
		t.Errorf("default: got %q, want ~/.minimax", got)
	}
}

func TestReadCapability(t *testing.T) {
	dir := t.TempDir()
	if _, err := readCapability(filepath.Join(dir, "missing.cap")); err == nil {
		t.Fatal("missing capability file must fail")
	} else {
		var le *LeaseError
		if !errors.As(err, &le) || le.Code != "BROKER_UNAVAILABLE" {
			t.Errorf("err = %v, want LeaseError BROKER_UNAVAILABLE", err)
		}
	}
	bad := filepath.Join(dir, "bad.cap")
	if err := os.WriteFile(bad, []byte("too-short"), 0o600); err != nil {
		t.Fatal(err)
	}
	if _, err := readCapability(bad); err == nil {
		t.Fatal("malformed capability file must fail")
	}
	good := filepath.Join(dir, "good.cap")
	if err := os.WriteFile(good, []byte(strings.Repeat("Ab1-_", 8)+"Ab1"), 0o600); err != nil {
		t.Fatal(err)
	}
	cap, err := readCapability(good)
	if err != nil {
		t.Fatalf("readCapability: %v", err)
	}
	if len(cap) != 43 {
		t.Errorf("capability length = %d, want 43", len(cap))
	}
}

func TestLeaseCallWithoutBrokerFailsFast(t *testing.T) {
	// A data dir with a valid capability file but no socket: the call must
	// fail with BROKER_UNAVAILABLE in well under the 10s lease timeout —
	// a missing desktop app must never hang a request.
	dir := t.TempDir()
	run := filepath.Join(dir, "run")
	if err := os.MkdirAll(run, 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(run, leaseCapabilityFile), []byte(strings.Repeat("A", 43)), 0o600); err != nil {
		t.Fatal(err)
	}
	start := time.Now()
	_, err := RequestLease(context.Background(), dir, time.Minute)
	if err == nil {
		t.Fatal("lease without a broker must fail")
	}
	var le *LeaseError
	if !errors.As(err, &le) || le.Code != "BROKER_UNAVAILABLE" {
		t.Errorf("err = %v, want LeaseError BROKER_UNAVAILABLE", err)
	}
	if elapsed := time.Since(start); elapsed > 5*time.Second {
		t.Errorf("lease without broker took %v, want a fast failure", elapsed)
	}
}
