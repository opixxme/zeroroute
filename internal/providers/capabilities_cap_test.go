// 9RouterX — all source code port and modification by https://github.com/yanstd888/ — https://t.me/aiclub_id
package providers

import (
	"sync"
	"testing"
)

// TestCapsCacheCapped pins the size cap that stops capsCache from growing
// monotonically on a gateway that rotates through many model ids. The sibling
// tokenLimitsCache already carries the same guard.
func TestCapsCacheCapped(t *testing.T) {
	t.Cleanup(func() { InvalidateCapabilitiesCache() })
	InvalidateCapabilitiesCache()

	// Seed way past the cap via the same public writer the gateway uses.
	over := capsCacheMax + 128
	for i := 0; i < over; i++ {
		_ = GetCapabilitiesForModel("cap-test-provider", "model-00000")
	}

	capsCacheMu.RLock()
	got := len(capsCache)
	capsCacheMu.RUnlock()

	if got > capsCacheMax {
		t.Errorf("capsCache size = %d, want <= capsCacheMax (%d)", got, capsCacheMax)
	}
	if got == 0 {
		t.Error("capsCache must not be empty after a flood of distinct ids")
	}
}

// TestCapsCacheConcurrentCapped exercises the writer under concurrent access to
// surface any torn state from the len-check + assignment under the mutex.
func TestCapsCacheConcurrentCapped(t *testing.T) {
	t.Cleanup(func() { InvalidateCapabilitiesCache() })
	InvalidateCapabilitiesCache()

	var wg sync.WaitGroup
	for i := 0; i < 2000; i++ {
		wg.Add(1)
		go func(i int) {
			defer wg.Done()
			_ = GetCapabilitiesForModel("concurrent-provider", "model-")
		}(i)
	}
	wg.Wait()

	capsCacheMu.RLock()
	got := len(capsCache)
	capsCacheMu.RUnlock()
	if got > capsCacheMax {
		t.Errorf("capsCache size = %d, want <= capsCacheMax (%d)", got, capsCacheMax)
	}
}
