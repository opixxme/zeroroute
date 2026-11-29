// ZRouterX — fork of 9RouterX by yanstd888 (https://github.com/yanstd888/9routerx), maintained by zaiyin (https://github.com/zaiyin/zrouterx)
package updater

import "testing"

func TestNpmMarkerEnvCompatibility(t *testing.T) {
	tests := []struct {
		name       string
		canonical  string
		legacy     string
		ninerouter string
		want       bool
	}{
		{name: "canonical wins", canonical: "0", legacy: "1", ninerouter: "1", want: false},
		{name: "9routerx wins over ninerouter", legacy: "1", ninerouter: "0", want: true},
		{name: "ninerouter fallback", ninerouter: "1", want: true},
		{name: "unset is false", want: false},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Setenv(npmInstallMarker, tt.canonical)
			t.Setenv("9ROUTERX_NPM_INSTALL", tt.legacy)
			t.Setenv("NINEROUTER_NPM_INSTALL", tt.ninerouter)

			if got := npmMarkerSet(); got != tt.want {
				t.Errorf("npmMarkerSet() = %v, want %v", got, tt.want)
			}
		})
	}
}
