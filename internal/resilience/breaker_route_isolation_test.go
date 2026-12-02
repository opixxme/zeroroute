package resilience

import "testing"

func TestBreakerSeparatesEgressRoutes(t *testing.T) {
	ResetAllBreakers()
	ResetSemaphores()
	t.Cleanup(func() { ResetAllBreakers(); ResetSemaphores() })
	c := NewController(BreakerOptions{FailureThreshold: 2, ResetTimeout: 60_000_000_000}, SemaphoreOptions{})
	provider := "route-isolation-provider"
	c.ReportFailure(provider, "acct", "direct", nil, 503)
	c.ReportFailure(provider, "acct", "direct", nil, 503)
	if d := c.Admit(provider, "acct", "direct"); d.Allowed {
		t.Fatal("open direct breaker admitted traffic")
	}
	if d := c.Admit(provider, "acct", "pool-1"); !d.Allowed {
		t.Fatalf("relay failures must not block the direct route (reason=%s retryAfter=%v)", d.Reason, d.RetryAfter)
	}
	c.ReportFailure(provider, "acct", "pool-1", nil, 503)
	if d := c.Admit(provider, "acct", "direct"); d.Allowed {
		t.Fatal("an open relay breaker must not close the direct breaker")
	}
}
