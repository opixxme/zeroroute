// 9RouterX — derived from the work of https://github.com/yanstd888/ — port and modifications by the maintainers — https://t.me/aiclub_id
// ZRouterX — fork of 9RouterX by yanstd888 (https://github.com/yanstd888/9routerx), maintained by zaiyin (https://github.com/zaiyin/zrouterx)
package quota

import (
	"context"
	"errors"
	"testing"
	"time"
)

// fakeReader answers a fixed spend, or an error, so the decision logic is
// tested without a database.
type fakeReader struct {
	used int64
	err  error
	// lastSince records the floor the engine asked for, so the window
	// resolution is pinned by the test, not just the verdict.
	lastSince          string
	lastIncludeCarry   bool
}

func (f *fakeReader) RollingTokensForKey(ctx context.Context, keyID, rawKey, since string, includeCarryover bool) (int64, error) {
	f.lastSince = since
	f.lastIncludeCarry = includeCarryover
	return f.used, f.err
}

func TestResolveWindow(t *testing.T) {
	now := time.Date(2026, 12, 7, 12, 0, 0, 0, time.UTC)
	tests := []struct {
		name      string
		window    Window
		wantSince string
		wantReset time.Time
	}{
		{"24h slides from now", Window24h, "2026-12-06T12:00:00Z", now.Add(24 * time.Hour)},
		{"7d slides from now", Window7d, "2026-11-30T12:00:00Z", now.Add(7 * 24 * time.Hour)},
		{"30d slides from now", Window30d, "2026-11-07T12:00:00Z", now.Add(30 * 24 * time.Hour)},
		{"all-time is unbounded", WindowAll, "", time.Time{}},
		{"unknown window resolves to nothing", "fortnight", "", time.Time{}},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			got := ResolveWindow(tt.window, now)
			if got.Since != tt.wantSince {
				t.Errorf("Since = %q, want %q", got.Since, tt.wantSince)
			}
			if !got.ResetAt.Equal(tt.wantReset) {
				t.Errorf("ResetAt = %v, want %v", got.ResetAt, tt.wantReset)
			}
		})
	}
}

func TestCheck(t *testing.T) {
	now := time.Date(2026, 12, 7, 12, 0, 0, 0, time.UTC)
	tests := []struct {
		name       string
		used       int64
		quota      int64
		window     Window
		readerErr  error
		wantRefuse bool
		wantUsed   int64
	}{
		{"under quota passes", 500, 1000, Window24h, nil, false, 500},
		{"at quota refuses", 1000, 1000, Window24h, nil, true, 1000},
		{"over quota refuses", 1500, 1000, Window7d, nil, true, 1500},
		{"zero quota is unmetered", 999999, 0, Window24h, nil, false, 0},
		{"unknown window fail-opens", 999999, 1000, "fortnight", nil, false, 0},
		{"reader error fail-opens", 0, 1000, Window24h, errors.New("ledger down"), false, 0},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			r := &fakeReader{used: tt.used, err: tt.readerErr}
			d := Check(context.Background(), r, "k1", "<redacted>", tt.quota, tt.window, now)
			if d.Refuse != tt.wantRefuse {
				t.Errorf("Refuse = %v, want %v", d.Refuse, tt.wantRefuse)
			}
			if d.Used != tt.wantUsed {
				t.Errorf("Used = %d, want %d", d.Used, tt.wantUsed)
			}
		})
	}
}

func TestCheckNilReaderFailOpens(t *testing.T) {
	d := Check(context.Background(), nil, "k1", "<redacted>", 1000, Window24h, time.Now())
	if d.Refuse {
		t.Errorf("nil reader refused, want fail-open")
	}
}

func TestCheckWindowFloorAndCarryover(t *testing.T) {
	now := time.Date(2026, 12, 7, 12, 0, 0, 0, time.UTC)
	// A 24h window asks for a floor 24h back and no carryover: pruned rows
	// have no timestamp, so their age inside the window is unknowable.
	r := &fakeReader{used: 10}
	Check(context.Background(), r, "k1", "<redacted>", 1000, Window24h, now)
	if r.lastSince != "2026-12-06T12:00:00Z" {
		t.Errorf("24h since = %q, want 24h floor", r.lastSince)
	}
	if r.lastIncludeCarry {
		t.Errorf("24h asked for carryover, want it excluded")
	}
	// All-time asks for no floor and includes the carryover.
	r = &fakeReader{used: 10}
	Check(context.Background(), r, "k1", "<redacted>", 1000, WindowAll, now)
	if r.lastSince != "" {
		t.Errorf("all-time since = %q, want unbounded", r.lastSince)
	}
	if !r.lastIncludeCarry {
		t.Errorf("all-time did not ask for carryover, want it included")
	}
}

func TestIsValidWindow(t *testing.T) {
	for _, w := range []Window{Window24h, Window7d, Window30d, WindowAll} {
		if !IsValidWindow(w) {
			t.Errorf("IsValidWindow(%q) = false, want true", w)
		}
	}
	if IsValidWindow("daily") {
		t.Errorf("IsValidWindow(daily) = true: the calendar budget period is not a rolling window")
	}
	if IsValidWindow("") {
		t.Errorf("IsValidWindow(\"\") = true, want false")
	}
}
