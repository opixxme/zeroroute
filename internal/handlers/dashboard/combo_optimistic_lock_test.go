// 9RouterX — this file is part of a port maintained by https://github.com/yanstd888/ — https://t.me/aiclub_id
package dashboard

import "testing"

// TestCheckOptimisticVersion pins A11: an absent version means OFF (save directly,
// the historical default); a matching version passes; a mismatched version returns
// a conflict (409) rather than silently overwriting a concurrent edit.
func TestCheckOptimisticVersion(t *testing.T) {
	cases := []struct {
		name        string
		provided    string
		current     string
		wantBlock   bool
	}{
		{"absent version = off", "", "2026-01-01T00:00:00Z", false},
		{"matching version passes", "2026-01-01T00:00:00Z", "2026-01-01T00:00:00Z", false},
		{"stale version conflicts", "2020-01-01T00:00:00Z", "2026-01-01T00:00:00Z", true},
		{"current empty still compares", "x", "", true},
	}
	for _, tc := range cases {
		block := comboVersionConflicts(tc.provided, tc.current)
		if block != tc.wantBlock {
			t.Errorf("%s: comboVersionConflicts(provided=%q current=%q) = %v, want %v",
				tc.name, tc.provided, tc.current, block, tc.wantBlock)
		}
	}
}
