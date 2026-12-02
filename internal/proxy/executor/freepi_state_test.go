package executor

import (
	"context"
	"sync"
	"sync/atomic"
	"testing"
	"time"
)

func TestFreepiQueueConcurrentAcquisitions(t *testing.T) {
	queue := newFreepiTokenQueue(5 * time.Second)
	var active atomic.Int32
	var overlap atomic.Bool
	var workers sync.WaitGroup
	for range 16 {
		workers.Add(1)
		go func() {
			defer workers.Done()
			for range 20 {
				release, err := queue.Acquire(context.Background(), "shared-token")
				if err != nil {
					t.Errorf("acquire: %v", err)
					return
				}
				if active.Add(1) != 1 {
					overlap.Store(true)
				}
				active.Add(-1)
				release()
			}
		}()
	}
	workers.Wait()
	if overlap.Load() {
		t.Fatal("same credential acquired multiple simultaneous slots")
	}
	queue.mu.Lock()
	defer queue.mu.Unlock()
	if len(queue.slots) != 0 || len(queue.inUse) != 0 {
		t.Fatal("completed concurrent acquisitions retained queue state")
	}
}

func TestFreepiAffinityFixedTTL(t *testing.T) {
	now := time.Unix(1000, 0)
	affinity := newFreepiAffinity(time.Hour, func() time.Time { return now })
	if got := affinity.Pin("conversation", "first"); got != "first" {
		t.Fatalf("initial pin=%q", got)
	}
	now = now.Add(30 * time.Minute)
	if got := affinity.Pin("conversation", "second"); got != "first" {
		t.Fatalf("live pin=%q", got)
	}
	now = now.Add(30 * time.Minute)
	if got := affinity.Pin("conversation", "second"); got != "second" {
		t.Fatalf("expired pin=%q", got)
	}
	if got := affinity.Pin("", "unbound"); got != "unbound" {
		t.Fatalf("empty conversation=%q", got)
	}
	now = now.Add(2 * time.Hour)
	affinity.Pin("new-conversation", "new")
	if len(affinity.pins) != 1 {
		t.Fatalf("expired pins retained: %d", len(affinity.pins))
	}
}

func TestForwardFreepiRejectsMissingConfig(t *testing.T) {
	for _, req := range []*Request{nil, {}} {
		if err := ForwardFreepi(nil, req); err == nil {
			t.Error("missing request config was accepted")
		}
	}
}
