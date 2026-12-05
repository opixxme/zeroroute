// 9RouterX — this file is part of a port maintained by https://github.com/yanstd888/ — https://t.me/aiclub_id
// ZRouterX — fork of 9RouterX by yanstd888 (https://github.com/yanstd888/9routerx), maintained by zaiyin (https://github.com/zaiyin/zrouterx)
package providers

import (
	"testing"
)

// CodeBuddy Intl refuses a request with HTTP 400 "request illegal" or
// "conversation id missing". Those are account/IP blocks, so the connection
// must back off instead of falling into the request-scoped 4xx path
// (upstream 3b137aa6, #5024).
func TestClassifyErrorForProvider_CodebuddyIntlBlocks(t *testing.T) {
	for _, msg := range []string{"11128:request illegal", "conversation id missing"} {
		cls := ClassifyErrorForProvider(400, msg, 0, "codebuddy-intl")
		if !cls.ShouldFallback || cls.CooldownMs != BackoffConfig.BaseMs || cls.NewBackoffLevel != 1 {
			t.Errorf("block %q classified %+v, want backoff at base level 1", msg, cls)
		}
	}
}

func TestClassifyErrorForProvider_CodebuddyExponentialCeiling(t *testing.T) {
	for level, want := range map[int]int{0: BackoffConfig.BaseMs, 1: BackoffConfig.BaseMs * 2, 2: BackoffConfig.BaseMs * 4} {
		if got := ClassifyErrorForProvider(400, "request illegal", level, "codebuddy-intl").CooldownMs; got != want {
			t.Errorf("level %d cooldown = %d, want %d", level, got, want)
		}
	}
	cls := ClassifyErrorForProvider(400, "request illegal", BackoffConfig.MaxLevel, "codebuddy-intl")
	if !cls.ShouldFallback || cls.CooldownMs != BackoffConfig.MaxMs || cls.NewBackoffLevel != BackoffConfig.MaxLevel {
		t.Errorf("capped level classified %+v", cls)
	}
}

// The same texts stay request-scoped everywhere else: no cooldown, no
// fallback, and the backoff level does not move.
func TestClassifyErrorForProvider_OtherProvidersStayRequestScoped(t *testing.T) {
	for _, provider := range []string{"openai", "codebuddy-cn", ""} {
		cls := ClassifyErrorForProvider(400, "request illegal", 0, provider)
		if cls.ShouldFallback || cls.CooldownMs != 0 {
			t.Errorf("provider %q classified %+v, want request-scoped", provider, cls)
		}
	}
	// The legacy signature has no provider context, so the scoped rules
	// cannot fire there either.
	if cls := ClassifyError(400, "request illegal", 0); cls.ShouldFallback {
		t.Errorf("provider-agnostic classify fell back: %+v", cls)
	}
}

// Not every 11128 code is a block: a malformed request is the caller's bug.
// The body-shape variant must stay request-scoped at ANY status — the gate
// variant arrives as 400, but a 403 carrying "first message is not system
// prompt" is the same body-shape problem, and without the NoFallback rule
// the 403 status rule would park the account for it (9capn
// codebuddy-intl.js parseError).
func TestClassifyErrorForProvider_MalformedCodebuddyRequest(t *testing.T) {
	for _, status := range []int{400, 403} {
		cls := ClassifyErrorForProvider(status, "11128 first message is not system prompt", 0, "codebuddy-intl")
		if cls.ShouldFallback || cls.CooldownMs != 0 {
			t.Errorf("status %d malformed request classified %+v, want request-scoped", status, cls)
		}
	}
	// The gate variant keeps its backoff at either status.
	for _, status := range []int{400, 403} {
		cls := ClassifyErrorForProvider(status, "11128 conversation id missing", 0, "codebuddy-intl")
		if !cls.ShouldFallback || cls.NewBackoffLevel != 1 {
			t.Errorf("status %d gate variant classified %+v, want backoff level 1", status, cls)
		}
	}
}

// The combo member id may arrive as the cbai alias; rules still match.
func TestClassifyErrorForProvider_CbaiAliasResolves(t *testing.T) {
	cls := ClassifyErrorForProvider(400, "request illegal", 0, "cbai")
	if !cls.ShouldFallback || cls.CooldownMs != BackoffConfig.BaseMs || cls.NewBackoffLevel != 1 {
		t.Errorf("cbai alias classified %+v", cls)
	}
}

func TestClassifyError_CodebuddyCodes(t *testing.T) {
	cls1 := ClassifyError(400, "11158: model_not_in_plan", 0)
	if !cls1.ShouldFallback {
		t.Error("expected fallback for 11158")
	}
	cls2 := ClassifyError(400, "14018: credits exhausted", 0)
	if !cls2.ShouldFallback || cls2.CooldownMs != cooldownLong {
		t.Errorf("14018 classified %+v, want cooldownLong", cls2)
	}
	cls3 := ClassifyError(400, "11140: account has been restricted due to unusual activity", 0)
	if !cls3.ShouldFallback || cls3.CooldownMs != cooldownAddressRefused {
		t.Errorf("11140 classified %+v, want cooldownAddressRefused", cls3)
	}
}
