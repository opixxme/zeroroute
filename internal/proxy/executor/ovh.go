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

func waitOVHModel(ctx context.Context, model string) error {
	if ctx == nil {
		ctx = context.Background()
	}
	if model == "" {
		model = "unknown"
	}
	ovhPacer.Lock()
	wait := time.Until(ovhPacer.last[model].Add(ovhModelInterval))
	if wait < 0 {
		wait = 0
	}
	ovhPacer.last[model] = time.Now().Add(wait)
	ovhPacer.Unlock()
	if wait == 0 {
		return nil
	}
	timer := time.NewTimer(wait)
	defer timer.Stop()
	select {
	case <-ctx.Done():
		return ctx.Err()
	case <-timer.C:
		return nil
	}
}

func resetOVHPacingForTest() {
	ovhPacer.Lock()
	clear(ovhPacer.last)
	ovhPacer.Unlock()
}
