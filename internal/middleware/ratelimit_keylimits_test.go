// 9RouterX — derived from the work of https://github.com/yanstd888/ — port and modifications by the maintainers — https://t.me/aiclub_id
// ZRouterX — fork of 9RouterX by yanstd888 (https://github.com/yanstd888/9routerx), maintained by zaiyin (https://github.com/zaiyin/zrouterx)
package middleware

import (
	"context"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"
)

// Key Limits (requests/hour, requests/day): the per-key caps the reselling
// feature adds on top of the RPM/TPM/concurrency limits that already
// existed. Windows are in-memory sliding windows, like RPM; a restart
// resets them.
func TestCheckHourDay_AdmitsUpToCapThenRefusesNamed(t *testing.T) {
	rl := NewRateLimiter(time.Minute)

	// RPH = 2: two admissions, then a named refusal with a Retry-After
	// inside the hour.
	for i := 0; i < 2; i++ {
		if ok, _, scope := rl.CheckHourDay("k1", 2, 0); !ok {
			t.Fatalf("admission %d refused (scope %q), want admitted", i+1, scope)
		}
	}
	ok, retryAfter, scope := rl.CheckHourDay("k1", 2, 0)
	if ok {
		t.Fatalf("third admission admitted, want refused")
	}
	if scope != "rph" {
		t.Errorf("refusal scope = %q, want %q", scope, "rph")
	}
	if retryAfter < 1 || retryAfter > 3600 {
		t.Errorf("rph retryAfter = %d, want within (0, 3600]", retryAfter)
	}
	// A refused request consumed nothing: the snapshot still counts 2.
	if got := rl.UsageSnapshot("k1").RequestsHour; got != 2 {
		t.Errorf("RequestsHour after refusal = %d, want 2", got)
	}
}

func TestCheckHourDay_DayCapRefusesNamed(t *testing.T) {
	rl := NewRateLimiter(time.Minute)
	if ok, _, _ := rl.CheckHourDay("k2", 0, 1); !ok {
		t.Fatal("first admission refused, want admitted")
	}
	ok, retryAfter, scope := rl.CheckHourDay("k2", 0, 1)
	if ok {
		t.Fatal("second admission admitted, want refused")
	}
	if scope != "rpd" {
		t.Errorf("refusal scope = %q, want %q", scope, "rpd")
	}
	// A day window resets a day out, not a minute out.
	if retryAfter <= 3600 {
		t.Errorf("rpd retryAfter = %d, want > 3600", retryAfter)
	}
}

func TestCheckHourDay_UnlimitedPassesThrough(t *testing.T) {
	rl := NewRateLimiter(time.Minute)
	for i := 0; i < 5; i++ {
		if ok, _, scope := rl.CheckHourDay("k3", 0, 0); !ok {
			t.Fatalf("unlimited admission %d refused (scope %q)", i+1, scope)
		}
	}
}

func TestRefundHourDay_GivesBackOneAdmission(t *testing.T) {
	rl := NewRateLimiter(time.Minute)
	for i := 0; i < 2; i++ {
		if ok, _, _ := rl.CheckHourDay("k4", 2, 2); !ok {
			t.Fatalf("admission %d refused, want admitted", i+1)
		}
	}
	if ok, _, _ := rl.CheckHourDay("k4", 2, 2); ok {
		t.Fatal("third admission admitted before refund, want refused")
	}
	rl.RefundHourDay("k4")
	if ok, _, scope := rl.CheckHourDay("k4", 2, 2); !ok {
		t.Fatalf("admission after refund refused (scope %q), want admitted", scope)
	}
	if got := rl.UsageSnapshot("k4").RequestsDay; got != 2 {
		t.Errorf("RequestsDay after refund+readmit = %d, want 2", got)
	}
}

func TestUsageSnapshot_CountsWindowsAndInFlight(t *testing.T) {
	rl := NewRateLimiter(time.Minute)
	// Hour/day stamps come from CheckHourDay; the minute count comes from
	// the RPM window, which CheckHourDay deliberately does not touch.
	if ok, _, _ := rl.CheckHourDay("k5", 10, 10); !ok {
		t.Fatal("hour/day admission refused, want admitted")
	}
	if _, ok := rl.Acquire(context.Background(), "k5", 10, 1, 0); !ok {
		t.Fatal("RPM/concurrency admission refused, want admitted")
	}
	snap := rl.UsageSnapshot("k5")
	if snap.RequestsMinute != 1 {
		t.Errorf("RequestsMinute = %d, want 1", snap.RequestsMinute)
	}
	if snap.RequestsHour != 1 {
		t.Errorf("RequestsHour = %d, want 1", snap.RequestsHour)
	}
	if snap.RequestsDay != 1 {
		t.Errorf("RequestsDay = %d, want 1", snap.RequestsDay)
	}
	if snap.InFlight != 1 {
		t.Errorf("InFlight = %d, want 1", snap.InFlight)
	}
	rl.ReleaseConcurrency("k5")
	if got := rl.UsageSnapshot("k5").InFlight; got != 0 {
		t.Errorf("InFlight after release = %d, want 0", got)
	}
	// An untouched key reads all zeros, never a fabricated number.
	if got := rl.UsageSnapshot("nobody"); got != (KeyRateUsage{}) {
		t.Errorf("UsageSnapshot(unknown) = %+v, want zero", got)
	}
}

func TestUsageSnapshot_TokensMinuteTracksTPMCharge(t *testing.T) {
	rl := NewRateLimiter(time.Minute)
	if allowed, _, _ := rl.checkTPMOnly("k6", 1000, 50); !allowed {
		t.Fatal("TPM charge refused, want admitted")
	}
	if got := rl.UsageSnapshot("k6").TokensMinute; got != 50 {
		t.Errorf("TokensMinute = %d, want 50", got)
	}
	// A refunded charge leaves the minute count with it.
	rl.RefundTPM("k6", 1000, 50)
	if got := rl.UsageSnapshot("k6").TokensMinute; got != 0 {
		t.Errorf("TokensMinute after refund = %d, want 0", got)
	}
	// A provider-scope charge is not a client's tokens.
	if allowed, _, _ := rl.checkTPMOnly(ProviderScopeKey("node-1"), 1000, 50); !allowed {
		t.Fatal("provider TPM charge refused, want admitted")
	}
	if got := rl.UsageSnapshot(ProviderScopeKey("node-1")).TokensMinute; got != 0 {
		t.Errorf("provider TokensMinute = %d, want 0", got)
	}
}

// The 429 names the limit that tripped and carries a Retry-After, so a
// client can back off against the right window instead of guessing.
func TestRejectRateLimited_NamesLimitAndRetryAfter(t *testing.T) {
	rec := httptest.NewRecorder()
	rejectRateLimited(rec, "k7", Limits{RPM: 60, RPH: 2, RPD: 10}, 3599, "rph")
	if rec.Code != http.StatusTooManyRequests {
		t.Fatalf("status = %d, want 429", rec.Code)
	}
	if got := rec.Header().Get("Retry-After"); got != "3599" {
		t.Errorf("Retry-After = %q, want %q", got, "3599")
	}
	if got := rec.Header().Get("X-RateLimit-Scope"); got != "rph" {
		t.Errorf("X-RateLimit-Scope = %q, want %q", got, "rph")
	}
	if got := rec.Header().Get("X-RateLimit-Limit-RPH"); got != "2" {
		t.Errorf("X-RateLimit-Limit-RPH = %q, want %q", got, "2")
	}
	if !strings.Contains(rec.Body.String(), "requests/hour") {
		t.Errorf("body = %q, want it to name requests/hour", rec.Body.String())
	}

	rec = httptest.NewRecorder()
	rejectRateLimited(rec, "k7", Limits{RPM: 60, RPD: 10}, 80000, "rpd")
	if !strings.Contains(rec.Body.String(), "requests/day") {
		t.Errorf("body = %q, want it to name requests/day", rec.Body.String())
	}
	if got := rec.Header().Get("X-RateLimit-Limit-RPD"); got != "10" {
		t.Errorf("X-RateLimit-Limit-RPD = %q, want %q", got, "10")
	}
}
