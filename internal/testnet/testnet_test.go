// 9RouterX — this file is part of a port maintained by https://github.com/yanstd888/ — https://t.me/aiclub_id
// ZRouterX — fork of 9RouterX by yanstd888 (https://github.com/yanstd888/9routerx), maintained by zaiyin (https://github.com/zaiyin/zrouterx)
package testnet

import (
	"net"
	"net/http"
	"strings"
	"testing"
)

// TestDialerAllowsLoopbackOnly pins the seal's two halves: a loopback dial
// (what every httptest server is) proceeds, and an outbound dial is refused
// with the stub-your-upstream message.
func TestDialerAllowsLoopbackOnly(t *testing.T) {
	ts := &http.Server{Handler: http.NewServeMux()}
	ln, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatalf("listen loopback: %v", err)
	}
	defer func() { _ = ln.Close() }()
	go func() { _ = ts.Serve(ln) }()

	if _, err := dialer.Dial("tcp", ln.Addr().String()); err != nil {
		t.Errorf("loopback dial blocked: %v", err)
	}

	_, err = dialer.Dial("tcp", "api.elevenlabs.io:443")
	if err == nil {
		t.Fatal("outbound dial allowed through the seal")
	}
	if !strings.Contains(err.Error(), "stub your upstream") {
		t.Errorf("dial error %q does not tell the test to stub its upstream", err)
	}
}

func TestBlockNetEnabledEnvironmentCompatibility(t *testing.T) {
	tests := []struct {
		name    string
		current string
		prefork string
		legacy  string
		want    bool
	}{
		{name: "unset stays disabled"},
		{name: "canonical enables seal", current: "1", want: true},
		{name: "prefork enables seal", prefork: "1", want: true},
		{name: "legacy enables seal", legacy: "1", want: true},
		{name: "canonical disable wins", current: "0", prefork: "1", legacy: "1"},
		{name: "prefork disable wins over legacy", prefork: "0", legacy: "1"},
		{name: "canonical enable wins", current: "1", prefork: "0", legacy: "0", want: true},
		{name: "exact one required", current: "true", legacy: "1"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Setenv("ZROUTERX_BLOCK_NET", tt.current)
			t.Setenv("9ROUTERX_BLOCK_NET", tt.prefork)
			t.Setenv("ROUTERX_BLOCK_NET", tt.legacy)
			if got := blockNetEnabled(); got != tt.want {
				t.Errorf("blockNetEnabled() = %v, want %v", got, tt.want)
			}
		})
	}
}

// TestSealIdempotent proves the explicit TestMain call and the env-gated init
// can both run without the second Seal() panicking on an already-replaced
// dialer.
func TestSealIdempotent(t *testing.T) {
	Seal()
	Seal()
	if http.DefaultTransport.(*http.Transport).DialContext == nil {
		t.Error("seal left the default transport without a dialer")
	}
}
