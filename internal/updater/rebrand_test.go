// 9RouterX — ported & modified by https://github.com/yanstd888/ — https://t.me/aiclub_id
// ZRouterX — fork of 9RouterX by yanstd888 (https://github.com/yanstd888/9routerx), maintained by zaiyin (https://github.com/zaiyin/zrouterx)
package updater

import (
	"testing"
)

func TestDefaultUpdateChannelPointsAtZeroRoute(t *testing.T) {
	const wantURL = "https://raw.githubusercontent.com/opixxme/zeroroute/main/version.json"
	if DefaultUpdateURL != wantURL {
		t.Errorf("DefaultUpdateURL = %q, want %q", DefaultUpdateURL, wantURL)
	}
	const wantRepo = "opixxme/zeroroute"
	if DefaultGitHubRepo != wantRepo {
		t.Errorf("DefaultGitHubRepo = %q, want %q", DefaultGitHubRepo, wantRepo)
	}
}

func TestScoreArchiveEntryProductNames(t *testing.T) {
	genericScore := scoreArchiveEntry("gateway", nil)
	for _, name := range []string{"zrouterx", "9routerx", "9router_go", "ZRouterX"} {
		t.Run(name, func(t *testing.T) {
			if got := scoreArchiveEntry(name, nil); got != genericScore+10 {
				t.Errorf("scoreArchiveEntry(%q) = %d, want %d", name, got, genericScore+10)
			}
		})
	}
}
