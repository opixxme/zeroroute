// 9RouterX — source port and modifications by https://github.com/yanstd888/ — https://t.me/aiclub_id
// ZRouterX — fork of 9RouterX by yanstd888 (https://github.com/yanstd888/9routerx), maintained by zaiyin (https://github.com/zaiyin/zrouterx)
package envcompat

import "testing"

// TestGetenvNewNameWins pins the R.4 compat contract: the ZROUTERX_ spelling
// is authoritative, the pre-rename spelling answers only when the new one is
// unset, and neither the presence of the old name nor its precedence order
// among the arguments changes which value wins.
func TestGetenvNewNameWins(t *testing.T) {
	t.Setenv("ZROUTERX_URL", "https://new.example")
	t.Setenv("9ROUTERX_URL", "")
	t.Setenv("NINEROUTER_URL", "https://old.example")
	if got := Getenv("ZROUTERX_URL", "NINEROUTER_URL"); got != "https://new.example" {
		t.Errorf("Getenv = %q, want the new name to win", got)
	}

	t.Setenv("ZROUTERX_URL", "")
	if got := Getenv("ZROUTERX_URL", "NINEROUTER_URL"); got != "https://old.example" {
		t.Errorf("Getenv = %q, want the legacy fallback to answer", got)
	}

	t.Setenv("NINEROUTER_URL", "")
	if got := Getenv("ZROUTERX_URL", "NINEROUTER_URL"); got != "" {
		t.Errorf("Getenv = %q, want empty when both unset", got)
	}
}

// TestGetenv9RouterXFallback pins the fork-rename contract: a call site that
// only names the current ZROUTERX_ spelling must still answer with the
// pre-fork 9ROUTERX_ value, ranked between the current spelling and any
// explicit extra legacy name the caller passes.
func TestGetenv9RouterXFallback(t *testing.T) {
	t.Setenv("ZROUTERX_URL", "")
	t.Setenv("9ROUTERX_URL", "https://prefork.example")
	if got := Getenv("ZROUTERX_URL"); got != "https://prefork.example" {
		t.Errorf("Getenv = %q, want the 9ROUTERX_ fallback to answer", got)
	}

	t.Setenv("ZROUTERX_URL", "https://new.example")
	if got := Getenv("ZROUTERX_URL"); got != "https://new.example" {
		t.Errorf("Getenv = %q, want the current name to win", got)
	}
}

// TestGetenvEmptyNameSkipped covers the conditional list building: an empty
// slot must be skipped, not returned as a found-but-empty value.
func TestGetenvEmptyNameSkipped(t *testing.T) {
	t.Setenv("ZROUTERX_PEER_TOKEN", "")
	t.Setenv("9ROUTERX_PEER_TOKEN", "")
	t.Setenv("NINEROUTER_PEER_TOKEN", "tok")
	if got := Getenv("ZROUTERX_PEER_TOKEN", "", "NINEROUTER_PEER_TOKEN"); got != "tok" {
		t.Errorf("Getenv = %q, want legacy value through the empty slot", got)
	}
}

// TestGetenvNoWarningWhenCurrentSet: the deprecation warning exists to move
// operators off the old name; it must stay silent while the new name answers.
func TestGetenvNoWarningWhenCurrentSet(t *testing.T) {
	loggedMu.Lock()
	logged = map[string]bool{}
	loggedMu.Unlock()

	t.Setenv("ZROUTERX_ROUTE_HEADERS", "1")
	t.Setenv("NINEROUTER_ROUTE_HEADERS", "0")
	_ = Getenv("ZROUTERX_ROUTE_HEADERS", "NINEROUTER_ROUTE_HEADERS")

	loggedMu.Lock()
	_, warned := logged["ZROUTERX_ROUTE_HEADERS\x00NINEROUTER_ROUTE_HEADERS"]
	loggedMu.Unlock()
	if warned {
		t.Error("deprecation warning fired while the current name was set")
	}
}

func TestGetPositiveIntCompatibility(t *testing.T) {
	const current = "ZROUTERX_SEAT_ATTEMPT_BUDGET_MS"
	const prefork = "9ROUTERX_SEAT_ATTEMPT_BUDGET_MS"
	const legacy = "NINEROUTER_SEAT_ATTEMPT_BUDGET_MS"
	tests := []struct {
		name string
		env  [4]string
		want int
		warn string
	}{
		{name: "unset"},
		{name: "generic wins without warning", env: [4]string{"100", "200", "300", "400"}, want: 100},
		{name: "canonical wins without warning", env: [4]string{"", "200", "300", "400"}, want: 200},
		{name: "prefork selected", env: [4]string{"", "", "300", "400"}, want: 300, warn: prefork},
		{name: "older selected", env: [4]string{"", "", "", "400"}, want: 400, warn: legacy},
		{name: "invalid prefork skipped", env: [4]string{"", "0", "bad", "400"}, want: 400, warn: legacy},
		{name: "all invalid stay silent", env: [4]string{"bad", "0", "-1", "bad"}},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			for i, key := range []string{"SEAT_ATTEMPT_BUDGET_MS", current, prefork, legacy} {
				t.Setenv(key, tt.env[i])
			}
			loggedMu.Lock()
			logged = map[string]bool{}
			loggedMu.Unlock()
			for range 2 {
				got, ok := GetPositiveInt("SEAT_ATTEMPT_BUDGET_MS", current, legacy)
				if got != tt.want || ok != (tt.want > 0) {
					t.Errorf("GetPositiveInt() = %d, %v, want %d, %v", got, ok, tt.want, tt.want > 0)
				}
			}
			loggedMu.Lock()
			defer loggedMu.Unlock()
			wantWarnings := 0
			if tt.warn != "" {
				wantWarnings = 1
				if !logged["ZEROROUTE_SEAT_ATTEMPT_BUDGET_MS\x00"+tt.warn] {
					t.Errorf("selected legacy %s did not warn about %s", tt.warn, current)
				}
			}
			if len(logged) != wantWarnings {
				t.Errorf("warning count = %d, want %d", len(logged), wantWarnings)
			}
		})
	}
}

func TestZeroRouteAliases(t *testing.T) {
	t.Setenv("9ROUTERX_EXAMPLE", "1")
	t.Setenv("ZROUTERX_EXAMPLE", "2")
	for _, value := range []string{"3", ""} {
		t.Setenv("ZEROROUTE_EXAMPLE", value)
		want := value
		if want == "" {
			want = "2"
		}
		for _, key := range []string{"ZEROROUTE_EXAMPLE", "ZROUTERX_EXAMPLE"} {
			if got := Getenv(key); got != want || IsDeprecatedSet(key) {
				t.Fatalf("%s = %q, want %q", key, got, want)
			}
		}
	}
}

// TestIsDeprecatedSet pins the doctor-check shape: true only for the exact
// "new unset, old set" combination.
func TestIsDeprecatedSet(t *testing.T) {
	tests := []struct {
		name    string
		current string
		prefork string
		legacy  string
		want    bool
	}{
		{name: "unset stays current"},
		{name: "canonical wins", current: "1", prefork: "1", legacy: "1"},
		{name: "prefork detected", prefork: "1", want: true},
		{name: "legacy detected", legacy: "1", want: true},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Setenv("ZROUTERX_HEADROOM_LIVE", tt.current)
			t.Setenv("9ROUTERX_HEADROOM_LIVE", tt.prefork)
			t.Setenv("NINEROUTER_HEADROOM_LIVE", tt.legacy)
			if got := IsDeprecatedSet("ZROUTERX_HEADROOM_LIVE", "NINEROUTER_HEADROOM_LIVE"); got != tt.want {
				t.Errorf("IsDeprecatedSet() = %v, want %v", got, tt.want)
			}
		})
	}
}
