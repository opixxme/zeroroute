// ZRouterX — FreePI state adapted from yanstd888/9routerx v1.5.70.
package executor

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"sync"
	"time"
)

// ErrFreepiQueueTimeout indicates that a credential stayed busy too long.
var ErrFreepiQueueTimeout = errors.New("freepi: queue slot wait timed out")

type freepiTokenQueue struct {
	mu      sync.Mutex
	slots   map[string]chan struct{}
	inUse   map[string]int // holders AND waiters; never retire a live channel
	waitMax time.Duration
}

func newFreepiTokenQueue(waitMax time.Duration) *freepiTokenQueue {
	return &freepiTokenQueue{
		slots: make(map[string]chan struct{}), inUse: make(map[string]int), waitMax: waitMax,
	}
}

func (q *freepiTokenQueue) Acquire(ctx context.Context, token string) (func(), error) {
	if err := ctx.Err(); err != nil {
		return nil, err
	}
	q.mu.Lock()
	slot := q.slots[token]
	if slot == nil {
		slot = make(chan struct{}, 1)
		slot <- struct{}{}
		q.slots[token] = slot
	}
	q.inUse[token]++
	q.mu.Unlock()

	timer := time.NewTimer(q.waitMax)
	defer timer.Stop()
	select {
	case <-ctx.Done():
		q.release(token, slot, false)
		return nil, ctx.Err()
	case <-timer.C:
		q.release(token, slot, false)
		return nil, ErrFreepiQueueTimeout
	case <-slot:
		if err := ctx.Err(); err != nil {
			q.release(token, slot, true)
			return nil, err
		}
		var once sync.Once
		return func() { once.Do(func() { q.release(token, slot, true) }) }, nil
	}
}

func (q *freepiTokenQueue) release(token string, slot chan struct{}, acquired bool) {
	q.mu.Lock()
	defer q.mu.Unlock()
	if acquired {
		slot <- struct{}{}
	}
	q.inUse[token]--
	if q.inUse[token] == 0 {
		delete(q.inUse, token)
		delete(q.slots, token)
	}
}

type freepiPin struct {
	account string
	expires time.Time
}

type freepiAffinity struct {
	mu        sync.Mutex
	ttl       time.Duration
	now       func() time.Time
	pins      map[string]freepiPin
	lastSweep time.Time
}

func newFreepiAffinity(ttl time.Duration, now func() time.Time) *freepiAffinity {
	if now == nil {
		now = time.Now
	}
	return &freepiAffinity{ttl: ttl, now: now, pins: make(map[string]freepiPin)}
}

func (a *freepiAffinity) Pin(conversation, account string) string {
	if conversation == "" {
		return account
	}
	a.mu.Lock()
	defer a.mu.Unlock()
	now := a.now()
	if a.lastSweep.IsZero() || now.Sub(a.lastSweep) >= 5*time.Minute {
		for key, pin := range a.pins {
			if !now.Before(pin.expires) {
				delete(a.pins, key)
			}
		}
		a.lastSweep = now
	}
	if pin, ok := a.pins[conversation]; ok && now.Before(pin.expires) {
		return pin.account
	}
	// ponytail: cap optional affinity at 1024 sessions; excess uses credential
	// queuing only. Increase the cap only after measuring memory on small hosts.
	if _, exists := a.pins[conversation]; exists || len(a.pins) < 1024 {
		a.pins[conversation] = freepiPin{account: account, expires: now.Add(a.ttl)}
	}
	return account
}

func freepiTokenFingerprint(token string) string {
	sum := sha256.Sum256([]byte(token))
	return hex.EncodeToString(sum[:])
}
