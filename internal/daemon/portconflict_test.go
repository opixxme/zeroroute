// 9RouterX — ported & modified by https://github.com/yanstd888/ — https://t.me/aiclub_id
// ZRouterX — fork of 9RouterX by yanstd888 (https://github.com/yanstd888/9routerx), maintained by zaiyin (https://github.com/zaiyin/zrouterx)
package daemon

import (
	"fmt"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
)

func TestPortConflictFingerprints(t *testing.T) {
	for _, tc := range []struct {
		name, body, health string
		kind               GatewayKind
		hint               bool
	}{
		{"ZeroRoute title", "<title>ZeroRoute — AI Gateway</title>", "", GatewayX, true},
		{"ZeroRoute health fallback", "hello", `{"status":"ok","name":"ZeroRoute"}`, GatewayX, true},
		{"unrelated page mentions ZeroRoute", "<title>Other</title>Connect to ZeroRoute", "", GatewayUnknown, false},
		{"X", "<title>ZRouterX</title>", "", GatewayX, true},
		{"historical X title", "<title>9RouterX</title>", "", GatewayX, true},
		{"X health fallback", "hello", `{"service":"zrouterx","status":"ok"}`, GatewayX, true},
		{"historical X health fallback", "hello", `{"service":"9routerx","status":"ok"}`, GatewayX, true},
		{"legacy title", "<title>9Router</title>", "", GatewayLegacy, true},
		{"legacy Next", "<title>9Router</title><script src=\"/_next/main.js\"></script>", "", GatewayLegacy, true},
		{"unrelated Next", "<title>Other</title><script src=\"/_next/main.js\"></script>", "", GatewayUnknown, false},
		{"unrelated", "hello", "", GatewayUnknown, false},
	} {
		t.Run(tc.name, func(t *testing.T) {
			server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
				if r.URL.Path == "/health" {
					fmt.Fprint(w, tc.health)
					return
				}
				fmt.Fprint(w, tc.body)
			}))
			defer server.Close()
			// HTTP evidence is tested separately from process fallback: this test executable
			// itself legitimately contains zrouterx in its path.
			got := fingerprintGateway(server.URL)
			if got != tc.kind {
				t.Fatalf("kind=%s, want %s", got, tc.kind)
			}
			p := PortConflict{Kind: got, Port: 20128, Busy: true}
			if strings.Contains(p.Error(), "service take-over") != tc.hint {
				t.Fatal(p.Error())
			}
			if !strings.Contains(p.Error(), "PORT=20129") {
				t.Fatal(p.Error())
			}
		})
	}
}
func TestPortConflictDoesNotFollowExternalRedirect(t *testing.T) {
	called := false
	remote := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) { called = true; fmt.Fprint(w, "zrouterx") }))
	defer remote.Close()
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) { http.Redirect(w, r, remote.URL, http.StatusFound) }))
	defer server.Close()
	if got := fingerprintGateway(server.URL); got != GatewayUnknown {
		t.Fatal(got)
	}
	if called {
		t.Fatal("fingerprint followed another origin")
	}
}
func TestRefuseUnverifiedProcessKill(t *testing.T) {
	for _, kind := range []GatewayKind{GatewayX, GatewayLegacy, GatewayUnknown} {
		t.Run(string(kind), func(t *testing.T) {
			p := PortConflict{Kind: kind, Port: 1, Process: ProcessInfo{PID: 1}}
			if err := RequestPortStop(p); err == nil {
				t.Fatal("unverified graceful signal accepted")
			}
			if err := ForcePortStop(p); err == nil {
				t.Fatal("unverified force kill accepted")
			}
		})
	}
}
func TestProcessGatewayDoesNotClassifyArbitraryArguments(t *testing.T) {
	for _, tc := range []struct {
		name string
		p    ProcessInfo
		want GatewayKind
	}{
		{"current app name", ProcessInfo{Executable: "/usr/local/bin/ZeroRoute"}, GatewayX},
		{"X Unix", ProcessInfo{Executable: "/usr/local/bin/zrouterx"}, GatewayX},
		{"historical X Unix", ProcessInfo{Executable: "/usr/local/bin/9routerx"}, GatewayX},
		{"X Windows", ProcessInfo{Executable: `C:\\bin\\zrouterx.exe`}, GatewayX},
		{"historical X Windows", ProcessInfo{Executable: `C:\\bin\\9routerx.exe`}, GatewayX},
		{"X name fallback", ProcessInfo{Name: "zrouterx"}, GatewayX},
		{"historical X name fallback", ProcessInfo{Name: "9RouterX.exe"}, GatewayX},
		{"legacy Unix", ProcessInfo{Executable: "/usr/local/bin/9router"}, GatewayLegacy},
		{"legacy Windows", ProcessInfo{Executable: `C:\\bin\\9router.exe`}, GatewayLegacy},
		{"legacy Node", ProcessInfo{Executable: `C:\\bin\\node.exe`, CommandLine: `node C:\\apps\\9router\\server.js`}, GatewayLegacy},
		{"X argument only", ProcessInfo{Executable: `C:\\bin\\python.exe`, CommandLine: `python unrelated.py --notes=zrouterx`}, GatewayUnknown},
		{"historical X argument only", ProcessInfo{Executable: `C:\\bin\\python.exe`, CommandLine: `python unrelated.py --notes=9routerx`}, GatewayUnknown},
		{"X test binary", ProcessInfo{Executable: `C:\\bin\\zrouterx.test.exe`}, GatewayUnknown},
		{"historical X test binary", ProcessInfo{Executable: `C:\\bin\\9routerx.test.exe`}, GatewayUnknown},
		{"historical X directory only", ProcessInfo{Executable: "/opt/9routerx/python"}, GatewayUnknown},
		{"name cannot override executable", ProcessInfo{Name: "9routerx", Executable: "/usr/bin/python"}, GatewayUnknown},
	} {
		t.Run(tc.name, func(t *testing.T) {
			if got := processGateway(tc.p); got != tc.want {
				t.Fatalf("%+v: got %s, want %s", tc.p, got, tc.want)
			}
		})
	}
}

func TestAlternativePortBoundary(t *testing.T) {
	if AlternativePort(65535) != 20129 {
		t.Fatal("invalid fallback port")
	}
}
