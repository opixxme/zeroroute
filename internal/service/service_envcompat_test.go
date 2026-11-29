// ZRouterX — fork of 9RouterX by yanstd888 (https://github.com/yanstd888/9routerx), maintained by zaiyin (https://github.com/zaiyin/zrouterx)
package service

import "testing"

func TestDetectOverrideEnvCompatibility(t *testing.T) {
	tests := []struct {
		name       string
		canonical  string
		legacy     string
		ninerouter string
		want       Backend
	}{
		{name: "canonical wins", canonical: "cron", legacy: "runit", ninerouter: "openrc", want: BackendCron},
		{name: "9routerx wins over ninerouter", legacy: "runit", ninerouter: "openrc", want: BackendRunit},
		{name: "ninerouter fallback", ninerouter: "openrc", want: BackendOpenRC},
		{name: "unset uses host detection", want: BackendNone},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Setenv(BackendOverrideEnv, tt.canonical)
			t.Setenv("9ROUTERX_SERVICE_BACKEND", tt.legacy)
			t.Setenv("NINEROUTER_SERVICE_BACKEND", tt.ninerouter)
			stubHost(t, hostStub{goos: "linux", euid: 1000})

			if got := Detect(); got != tt.want {
				t.Errorf("Detect() = %q, want %q", got, tt.want)
			}
		})
	}
}
