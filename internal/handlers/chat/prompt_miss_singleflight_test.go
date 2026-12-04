// 9RouterX — port and modifications by https://github.com/yanstd888/ — https://t.me/aiclub_id
package chat

import (
	"sync"
	"sync/atomic"
	"testing"
	"time"
)

// TestPromptCacheMissSingleflight proves ten concurrent identical misses
// produce a single upstream call; every waiter receives the same result.
func TestPromptCacheMissSingleflight(t *testing.T) {
	var calls atomic.Int64
	entered := make(chan struct{}, 1)
	release := make(chan struct{})
	upstream := func() ([]byte, error) {
		calls.Add(1)
		select {
		case entered <- struct{}{}:
		default:
		}
		<-release
		return []byte(`{"ok":true}`), nil
	}
	d := &promptMissFlight{}
	var wg sync.WaitGroup
	start := make(chan struct{})
	ready := sync.WaitGroup{}
	ready.Add(10)
	for i := 0; i < 10; i++ {
		wg.Add(1)
		go func() {
			defer wg.Done()
			ready.Done()
			<-start
			body, err, _ := d.Do("same-key", upstream)
			if err != nil || string(body) != `{"ok":true}` {
				t.Errorf("result = (%s, %v)", body, err)
			}
		}()
	}
	ready.Wait()
	close(start)
	<-entered
	// Give every waiter time to reach singleflight.Do while the sole upstream
	// call is still blocked; then release it.
	time.Sleep(30 * time.Millisecond)
	close(release)
	wg.Wait()
	if got := calls.Load(); got != 1 {
		t.Fatalf("upstream called %d times, want 1", got)
	}
}

func TestPromptCacheMissSingleflightDistinctKeys(t *testing.T) {
	var calls atomic.Int64
	upstream := func() ([]byte, error) { calls.Add(1); return []byte("ok"), nil }
	d := &promptMissFlight{}
	var wg sync.WaitGroup
	for _, key := range []string{"a", "b"} {
		wg.Add(1)
		go func(k string) {
			defer wg.Done()
			_, _, _ = d.Do(k, upstream)
		}(key)
	}
	wg.Wait()
	if got := calls.Load(); got != 2 {
		t.Fatalf("distinct keys called upstream %d times, want 2", got)
	}
}
