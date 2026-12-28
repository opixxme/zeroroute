// 9RouterX — all source code port and modification by https://github.com/yanstd888/ — https://t.me/aiclub_id
package webhooks

import (
	"fmt"
	"testing"
	"time"
)

// TestAllowSendCapped pins the size guard: with enough distinct event types
// past lastSentAtCap, the map must not grow without bound (one hand-added
// notifications.<category> string is enough to open an unbounded map in an
// operator-configured fan-out).
func TestAllowSendCapped(t *testing.T) {
	t.Cleanup(resetRateLimit)
	resetRateLimit()

	base := time.Date(2026, 12, 9, 12, 0, 0, 0, time.UTC)
	for i := 0; i < lastSentAtCap+128; i++ {
		if !allowSend(fmt.Sprintf("event-%05d", i), base) {
			t.Fatalf("event-%05d: unexpected dedupe at i=%d", i, i)
		}
	}

	rateMu.Lock()
	got := len(lastSentAt)
	rateMu.Unlock()

	if got > lastSentAtCap {
		t.Errorf("lastSentAt size = %d, want <= lastSentAtCap (%d)", got, lastSentAtCap)
	}
}

// TestAllowSendWindowStillHoldsAfterCap ensures the rebuild does not break the
// per-minute dedupe once the map is under the cap: two sends of the same event
// within the window still dedupe to one.
func TestAllowSendWindowStillHoldsAfterCap(t *testing.T) {
	t.Cleanup(resetRateLimit)
	resetRateLimit()

	base := time.Date(2026, 12, 9, 12, 0, 0, 0, time.UTC)
	// Fill to just under the cap, then re-send one of the seen events within
	// the same window — allowSend must return false.
	for i := 0; i < lastSentAtCap-1; i++ {
		allowSend(fmt.Sprintf("event-%05d", i), base)
	}
	if allowSend("event-00000", base.Add(30*time.Second)) {
		t.Error("second send within the dedupe window must be refused")
	}
}
