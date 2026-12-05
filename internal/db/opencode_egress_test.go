// 9RouterX — source port and modifications by https://github.com/yanstd888/ — https://t.me/aiclub_id
// ZRouterX — fork of 9RouterX by yanstd888 (https://github.com/yanstd888/9routerx), maintained by zaiyin (https://github.com/zaiyin/zrouterx)
package db

import "testing"

// TestParseSettings_OpenCodeEgressMode pins the OpenCode egress lane: only
// the exact "warp" value arms the WARP container; anything else (absent,
// "none", mistyped, unknown) stays on pool selection.
func TestParseSettings_OpenCodeEgressMode(t *testing.T) {
	tests := []struct {
		name string
		raw  string
		want string
	}{
		{name: "absent key defaults none", raw: `{}`, want: "none"},
		{name: "explicit warp parses", raw: `{"opencodeEgressMode": "warp"}`, want: "warp"},
		{name: "explicit none stays none", raw: `{"opencodeEgressMode": "none"}`, want: "none"},
		{name: "unknown value falls back to none", raw: `{"opencodeEgressMode": "socks"}`, want: "none"},
		{name: "wrongly typed value falls back to none", raw: `{"opencodeEgressMode": true}`, want: "none"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			s, ok := parseSettings(tt.raw)
			if !ok {
				t.Fatalf("parseSettings(%s) not ok", tt.raw)
			}
			if s.OpenCodeEgressMode != tt.want {
				t.Fatalf("OpenCodeEgressMode = %q, want %q", s.OpenCodeEgressMode, tt.want)
			}
			if s.OpenCodeEgressWarp() != (tt.want == "warp") {
				t.Fatalf("OpenCodeEgressWarp() = %v, want %v", s.OpenCodeEgressWarp(), tt.want == "warp")
			}
		})
	}
}

// TestGetSettings_OpenCodeEgressModeRoundTrip pins that the stored row reads
// back through the repo path, not just the parser.
func TestGetSettings_OpenCodeEgressModeRoundTrip(t *testing.T) {
	database, cleanup := setupTestDB(t)
	defer cleanup()
	r := NewRepo(database)

	if err := r.UpdateSettingsRaw(map[string]any{"opencodeEgressMode": "warp"}); err != nil {
		t.Fatalf("UpdateSettingsRaw: %v", err)
	}
	s, err := r.GetSettings()
	if err != nil {
		t.Fatalf("GetSettings: %v", err)
	}
	if !s.OpenCodeEgressWarp() {
		t.Fatal("round-trip lost opencodeEgressMode=warp")
	}
}
