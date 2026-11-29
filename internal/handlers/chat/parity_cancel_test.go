// 9RouterX — source port and modifications by https://github.com/yanstd888/ — https://t.me/aiclub_id
// ZRouterX — fork of 9RouterX by yanstd888 (https://github.com/yanstd888/9routerx), maintained by zaiyin (https://github.com/zaiyin/zrouterx)
package chat

import (
	"context"
	"errors"
	"testing"
)

func TestParityUpstreamCancelIsNotClientAbort(t *testing.T) {
	for _, err := range []error{context.Canceled, context.DeadlineExceeded,
		errors.New("upstream: client closed"), errors.New("upstream: broken pipe")} {
		if isClientCanceled(context.Background(), err) {
			t.Fatalf("misclassified %v", err)
		}
	}
	ctx, cancel := context.WithCancel(context.Background())
	cancel()
	if !isClientCanceled(ctx, context.Canceled) {
		t.Fatal("client abort not detected")
	}
}
