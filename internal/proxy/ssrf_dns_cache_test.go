package proxy

import (
	"context"
	"errors"
	"net"
	"syscall"
	"testing"
	"time"

	"zrouterx/proxy/internal/netguard"
)

// newTestAddrCache builds a cache with an overridable clock and resolver so
// TTL behaviour is testable without sleeping for the production window.
func newTestAddrCache(now func() time.Time, resolve func(context.Context, string) (string, error)) *addrCache {
	c := newAddrCache()
	c.now = now
	c.resolve = resolve
	return c
}

func TestAddrCacheHitMissExpiry(t *testing.T) {
	current := time.Unix(1000, 0)
	lookups := 0
	cache := newTestAddrCache(
		func() time.Time { return current },
		func(_ context.Context, host string) (string, error) {
			lookups++
			return "203.0.113.10", nil
		},
	)
	for range 3 {
		addr, err := cache.get(context.Background(), "provider.example")
		if err != nil || addr != "203.0.113.10" {
			t.Fatalf("get = %q, %v", addr, err)
		}
	}
	if lookups != 1 {
		t.Fatalf("lookups = %d, want 1", lookups)
	}
	current = current.Add(44 * time.Second)
	if _, err := cache.get(context.Background(), "provider.example"); err != nil {
		t.Fatal(err)
	}
	if lookups != 1 {
		t.Fatalf("lookups at 44s = %d, want 1", lookups)
	}
	current = current.Add(2 * time.Second)
	if _, err := cache.get(context.Background(), "provider.example"); err != nil {
		t.Fatal(err)
	}
	if lookups != 2 {
		t.Fatalf("lookups after TTL = %d, want 2", lookups)
	}
}

func TestAddrCacheErrorTTL(t *testing.T) {
	current := time.Unix(2000, 0)
	lookups := 0
	cache := newTestAddrCache(
		func() time.Time { return current },
		func(_ context.Context, _ string) (string, error) {
			lookups++
			return "", errors.New("resolver down")
		},
	)
	if _, err := cache.get(context.Background(), "down.example"); err == nil {
		t.Fatal("expected the resolver error")
	}
	if _, err := cache.get(context.Background(), "down.example"); err == nil {
		t.Fatal("expected the cached error")
	}
	if lookups != 1 {
		t.Fatalf("error lookups = %d, want 1", lookups)
	}
	current = current.Add(4 * time.Second)
	if _, err := cache.get(context.Background(), "down.example"); err == nil {
		t.Fatal("expected a fresh error")
	}
	if lookups != 2 {
		t.Fatalf("error lookups after TTL = %d, want 2", lookups)
	}
}

func TestSafeDialerCachedDNSStillBlocked(t *testing.T) {
	// A hostname that resolves to loopback must still be refused by the SSRF
	// guard even when the resolution is served through the cache.
	current := time.Now()
	testNow := func() time.Time { return current }
	dialer := newSafeDialerForProxyWithCache(nil, newTestAddrCache(testNow, func(_ context.Context, _ string) (string, error) {
		return "127.0.0.1", nil
	}))
	conn, err := dialer.DialContext(context.Background(), "tcp", "internal.example:8080")
	if conn != nil {
		_ = conn.Close()
		t.Fatal("a loopback resolution was dialed")
	}
	if !errors.Is(err, ErrSSRFBlocked) {
		t.Fatalf("error = %v, want ErrSSRFBlocked", err)
	}
}

func TestSafeDialerCachedDNSLiteralSkipsResolver(t *testing.T) {
	lookups := 0
	dialer := newSafeDialerForProxyWithCache(nil, newTestAddrCache(time.Now, func(_ context.Context, _ string) (string, error) {
		lookups++
		return "127.0.0.1", nil
	}))
	conn, err := dialer.DialContext(context.Background(), "tcp", "127.0.0.1:8080")
	if conn != nil {
		_ = conn.Close()
		t.Fatal("a loopback literal was dialed")
	}
	if !errors.Is(err, ErrSSRFBlocked) {
		t.Fatalf("error = %v, want ErrSSRFBlocked", err)
	}
	if lookups != 0 {
		t.Fatalf("literal address performed %d lookups, want 0", lookups)
	}
}

// The base dialer's guard signature is load-bearing for the cached path.
var _ func(context.Context, string, string, syscall.RawConn) error = (&net.Dialer{}).ControlContext

// Silence an unused import when netguard's helper is only used elsewhere.
var _ = netguard.ParseIP
