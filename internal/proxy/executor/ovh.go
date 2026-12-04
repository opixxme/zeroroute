package executor

import (
	"context"
	"sync"
	"time"
)

const ovhModelInterval = 30 * time.Second

var ovhPacer = struct {
	sync.Mutex
	last map[string]time.Time
}{last: make(map[string]time.Time)}

// ovhNow and ovhWait are the clock and the sleep the pacer uses. They are vars
// only so the pacing test can drive a fake clock and skip two real 30s sleeps;
// production always leaves them as the time package defaults.
var (
	ovhNow  = time.Now
	ovhWait = func(ctx context.Context, d time.Duration) error {
		timer := time.NewTimer(d)
		defer timer.Stop()
		select {
		case <-ctx.Done():
			return ctx.Err()
		case <-timer.C:
			return nil
		}
	}
)

func waitOVHModel(ctx context.Context, model string) error {
	if ctx == nil {
		ctx = context.Background()
	}
	if model == "" {
		model = "unknown"
	}
	ovhPacer.Lock()
	now := ovhNow()
	// last[model] is the next allowed send; the wait is that minus now. On the
	// first call the zero value sits in year 1, so the wait is negative -> 0.
	wait := ovhPacer.last[model].Add(ovhModelInterval).Sub(now)
	if wait < 0 {
		wait = 0
	}
	ovhPacer.last[model] = now.Add(wait)
	ovhPacer.Unlock()
	if wait == 0 {
		return nil
	}
	return ovhWait(ctx, wait)
}

func resetOVHPacingForTest() {
	ovhPacer.Lock()
	clear(ovhPacer.last)
	ovhPacer.Unlock()
}
