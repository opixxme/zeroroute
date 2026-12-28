// 9RouterX — all source code port and modification by https://github.com/yanstd888/ — https://t.me/aiclub_id
package executor

import (
	"testing"
	"time"
)

// TestOpencodeServerBusFanoutDoesNotBlock pins LAG-2: a subscriber whose buffer
// is full must not wedge fanout (and therefore the bus mutex). The old shape
// retried a blocking send under b.mu, so one stalled consumer stalled every
// other subscriber forever.
func TestOpencodeServerBusFanoutDoesNotBlock(t *testing.T) {
	b := &opencodeServerBus{
		subs: make(map[chan opencodeServerEvent]struct{}),
	}

	// A subscriber nobody reads: buffer of 1, never drained.
	stalled := make(chan opencodeServerEvent, 1)
	b.subs[stalled] = struct{}{}

	// A healthy subscriber we do drain.
	healthy := make(chan opencodeServerEvent, 4)
	b.subs[healthy] = struct{}{}

	done := make(chan struct{})
	go func() {
		for i := 0; i < 10; i++ {
			b.fanout(opencodeServerEvent{Type: "tick"})
		}
		close(done)
	}()

	select {
	case <-done:
	case <-time.After(2 * time.Second):
		t.Fatal("fanout blocked on a stalled subscriber")
	}

	if got := b.dropped.Load(); got == 0 {
		t.Error("expected drops to be counted for the stalled subscriber")
	}
	// The healthy subscriber's buffer got events (it has room).
	if len(healthy) == 0 {
		t.Error("healthy subscriber received nothing")
	}
}
