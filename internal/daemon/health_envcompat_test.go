// ZRouterX — fork of 9RouterX by yanstd888 (https://github.com/yanstd888/9routerx), maintained by zaiyin (https://github.com/zaiyin/zrouterx)
package daemon

import "testing"

func TestIsBackgroundProcessEnvCompatibility(t *testing.T) {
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
			t.Setenv(EnvBackground, tt.canonical)
			t.Setenv("9ROUTERX_BACKGROUND", tt.legacy)
			t.Setenv("NINEROUTER_BACKGROUND", tt.ninerouter)

			if got := IsBackgroundProcess(); got != tt.want {
				t.Errorf("IsBackgroundProcess() = %v, want %v", got, tt.want)
			}
		})
	}
}
