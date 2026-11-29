// ZRouterX — fork of 9RouterX by yanstd888 (https://github.com/yanstd888/9routerx), maintained by zaiyin (https://github.com/zaiyin/zrouterx)
package main

import (
	"bytes"
	"strings"
	"testing"

	"zrouterx/proxy/internal/daemon"
)

func TestMigrationStopRequiresConfirmationForEveryGatewayKind(t *testing.T) {
	for _, kind := range []daemon.GatewayKind{daemon.GatewayX, daemon.GatewayLegacy, daemon.GatewayUnknown} {
		t.Run(string(kind), func(t *testing.T) {
			var out bytes.Buffer
			p := migrationPrompts{out: &out}
			if err := p.stopGateway(daemon.PortConflict{Kind: kind, Busy: true}); err == nil {
				t.Fatal("stopGateway accepted missing terminal confirmation")
			}
			if !strings.Contains(out.String(), "Stop the process occupying the configured gateway port?") {
				t.Fatalf("missing stop confirmation: %s", &out)
			}
			if strings.Contains(out.String(), "Graceful stop:") {
				t.Fatalf("attempted stop despite missing confirmation: %s", &out)
			}
		})
	}
}

func TestMigrationLegacyAutostartScanStaysLegacyOnly(t *testing.T) {
	for _, tc := range []struct {
		name string
		old  daemon.PortConflict
	}{
		{"X including historical 9RouterX", daemon.PortConflict{Busy: true, Kind: daemon.GatewayX}},
		{"unknown listener", daemon.PortConflict{Busy: true, Kind: daemon.GatewayUnknown}},
		{"free legacy port", daemon.PortConflict{Kind: daemon.GatewayLegacy}},
	} {
		t.Run(tc.name, func(t *testing.T) {
			var out bytes.Buffer
			p := migrationPrompts{out: &out}
			disabled, err := p.disableLegacy(tc.old)
			if err != nil || len(disabled) != 0 || out.Len() != 0 {
				t.Fatalf("disableLegacy() = %v, %v; output %q, want no legacy scan", disabled, err, out.String())
			}
		})
	}
}
