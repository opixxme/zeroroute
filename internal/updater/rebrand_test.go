// 9RouterX — ported & modified by https://github.com/yanstd888/ — https://t.me/aiclub_id
// ZRouterX — fork of 9RouterX by yanstd888 (https://github.com/yanstd888/9routerx), maintained by zaiyin (https://github.com/zaiyin/zrouterx)
package updater

import (
	"strings"
	"testing"
)

// TestRebrandUpdateChannelPointsAtZRouterX pins the R.1 rebrand: the default
// update channel must answer from the ZRouterX repository, never from the
// upstream fork's. A build that still points at luqman-v1/9routerx would
// offer every user the ORIGINAL author's binary on `zrouterx update` —
// silently overwriting this codebase with someone else's release.
func TestRebrandUpdateChannelPointsAtZRouterX(t *testing.T) {
	if !strings.Contains(DefaultUpdateURL, "zaiyin/zrouterx") {
		t.Errorf("DefaultUpdateURL = %q, must point at zaiyin/zrouterx", DefaultUpdateURL)
	}
	if strings.Contains(DefaultUpdateURL, "luqman-v1") || strings.Contains(DefaultUpdateURL, "9router"+"-go") {
		t.Errorf("DefaultUpdateURL still references the old repo: %q", DefaultUpdateURL)
	}
	if DefaultGitHubRepo != "zaiyin/zrouterx" {
		t.Errorf("DefaultGitHubRepo = %q, want zaiyin/zrouterx", DefaultGitHubRepo)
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
