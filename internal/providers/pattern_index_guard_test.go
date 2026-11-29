// 9RouterX — source port and modifications by https://github.com/yanstd888/ — https://t.me/aiclub_id
// ZRouterX — fork of 9RouterX by yanstd888 (https://github.com/yanstd888/9routerx), maintained by zaiyin (https://github.com/zaiyin/zrouterx)
package providers

import (
	"strings"
	"testing"
)

func TestPatternTableHasOnlyStarWildcards(t *testing.T) {
	for i := range patternCapabilities {
		p := patternCapabilities[i]
		if strings.ContainsAny(p.pattern, "?[\\") {
			t.Errorf("pattern %q uses a glob metacharacter the fragment prefilter cannot model", p.pattern)
		}
		if !strings.Contains(p.pattern, "*") {
			t.Errorf("pattern %q has no '*' wildcard", p.pattern)
		}
	}
}
