//go:build integration

// 9RouterX — derived from the work of https://github.com/yanstd888/ — port and modifications by the maintainers — https://t.me/aiclub_id
// ZRouterX — fork of 9RouterX by yanstd888 (https://github.com/yanstd888/9routerx), maintained by zaiyin (https://github.com/zaiyin/zrouterx)
package integration

import (
	"bytes"
	"net/http"
	"strings"
	"testing"
)

func TestParityStreamRelay(t *testing.T) {
	env := newEnv(t)
	up := env.NewUpstream(t, streamResponder())
	env.AddConnection(t, "parity-deepseek", "deepseek", "Parity", up, "synthetic")
	got := env.Post(t, "/v1/chat/completions", ChatBody("deepseek/deepseek-chat", true))
	if got.Status != http.StatusOK {
		t.Fatalf("status=%d body=%s", got.Status, got.Body)
	}
	if !strings.HasPrefix(got.Header.Get("Content-Type"), "text/event-stream") {
		t.Fatal("response is not SSE")
	}
	if up.Count() != 1 || !bytes.Contains(got.Body, []byte("streamed ")) ||
		!bytes.Contains(got.Body, []byte("reply")) || bytes.Count(got.Body, []byte("data: [DONE]")) != 1 {
		t.Fatalf("calls=%d body=%s", up.Count(), got.Body)
	}
	if got := up.Last(t).Model(t); got != "deepseek-chat" {
		t.Fatalf("outbound model=%q", got)
	}
}
