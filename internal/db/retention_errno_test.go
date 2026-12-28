// 9RouterX — all source code port and modification by https://github.com/yanstd888/ — https://t.me/aiclub_id
package db

import (
	"context"
	"testing"
	"time"
)

// TestRetentionLoop_CtxAlreadyCancelled releases the once-guard when ctx is
// cancelled during the initial delay, so a later caller can start the loop
// instead of silently doing nothing.
func TestRetentionLoop_CtxAlreadyCancelled(t *testing.T) {
	ctx, cancel := context.WithCancel(context.Background())
	cancel()
	StartRetentionLoop(ctx, &Repo{}, time.Hour)

	// Give the goroutine a moment to observe the cancelled ctx and release the
	// guard.
	deadline := time.Now().Add(2 * time.Second)
	for time.Now().Before(deadline) {
		retentionMu.Lock()
		started := retentionStarted
		retentionMu.Unlock()
		if !started {
			return
		}
		time.Sleep(20 * time.Millisecond)
	}
	t.Errorf("once-guard never released after ctx cancel")
}
