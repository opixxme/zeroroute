// ZRouterX — fork of 9RouterX by yanstd888 (https://github.com/yanstd888/9routerx), maintained by zaiyin (https://github.com/zaiyin/zrouterx)
package executor

import (
	"os"
	"strings"
	"testing"
)

func TestReplicateOriginalNoticesPreserved(t *testing.T) {
	const original = "// 9RouterX — ported from OmniRoute open-sse/executors/replicate.ts (pin 632d84f5)."
	const fork = "// ZRouterX — fork of 9RouterX by yanstd888 (https://github.com/yanstd888/9routerx), maintained by zaiyin (https://github.com/zaiyin/zrouterx)"
	files := []string{
		"replicate.go",
		"replicate_error.go",
		"replicate_payload.go",
		"replicate_poll.go",
		"replicate_response.go",
		"replicate_stream.go",
	}
	for _, name := range files {
		t.Run(name, func(t *testing.T) {
			data, err := os.ReadFile(name)
			if err != nil {
				t.Fatal(err)
			}
			text := strings.ReplaceAll(string(data), "\r\n", "\n")
			if !strings.HasPrefix(text, original+"\n"+fork+"\n") {
				t.Fatal("original OmniRoute port notice must precede separate ZRouterX fork notice")
			}
		})
	}
}
