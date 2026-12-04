//go:build integration

// 9RouterX — source port and modifications by https://github.com/yanstd888/ — https://t.me/aiclub_id
// ZRouterX — fork of 9RouterX by yanstd888 (https://github.com/yanstd888/9routerx), maintained by zaiyin (https://github.com/zaiyin/zrouterx)
package integration

import (
	"net/http"
	"strings"
	"testing"
	"time"

	"zrouterx/proxy/internal/db"
)

// The dashboard's Test button pings a model through the endpoint its kind
// serves. That is the whole fix: a System One model was probed on
// /v1/chat/completions, upstream answered 500, and the button reported a broken
// model while the Run button beside it — posting to /v1/systemone — worked.
// These cases pin the lane per kind, against the production router.

// systemoneReply is a well-formed System One answer: the probe only passes when
// `answers` is a non-empty object.
const systemoneReply = `{"model":"jev-1.13","answers":{"probe":{"type":"noul","noul":0.91}}}`

// TestModelTestSystemoneProbeSkipsTheChatLane pins the reported bug: with a
// System One kind the probe must reach the provider's systemone endpoint, and
// the verdict comes from the answers it carries.
func TestModelTestSystemoneProbeSkipsTheChatLane(t *testing.T) {
	env := newEnv(t)
	up := env.NewUpstream(t, JSONResponder(http.StatusOK, systemoneReply))
	addZenConnection(t, env, up)

	res := env.Post(t, "/api/models/test", map[string]string{
		"model": "ocz/jev-1.13",
		"kind":  "systemone",
	})
	if res.Status != http.StatusOK {
		t.Fatalf("status = %d, body %s", res.Status, truncate(res.Body))
	}

	var verdict struct {
		OK        bool   `json:"ok"`
		Error     string `json:"error"`
		LatencyMs int64  `json:"latencyMs"`
	}
	res.Decode(t, &verdict)
	if !verdict.OK {
		t.Fatalf("systemone probe failed: %s", verdict.Error)
	}

	last := up.Last(t)
	if last.Path != "/zen/v1/systemone" {
		t.Errorf("upstream path = %q, want /zen/v1/systemone", last.Path)
	}
	if last.Model(t) != "jev-1.13" {
		t.Errorf("upstream model = %q, want jev-1.13", last.Model(t))
	}
}

// TestModelTestSystemoneProbeReportsUpstreamChatFailure pins that a model the
// chat lane cannot serve is reported as a failure of THAT lane — never as a
// silent pass — so the verdict stays honest when the wrong endpoint is reached.
func TestModelTestSystemoneProbeReportsUpstreamChatFailure(t *testing.T) {
	env := newEnv(t)
	up := env.NewUpstream(t, JSONResponder(http.StatusInternalServerError,
		`{"type":"error","error":{"type":"error","message":"Internal server error"}}`))
	addZenConnection(t, env, up)

	res := env.Post(t, "/api/models/test", map[string]string{
		"model": "ocz/jev-1.13",
		"kind":  "systemone",
	})

	var verdict struct {
		OK     bool   `json:"ok"`
		Status int    `json:"status"`
		Error  string `json:"error"`
	}
	res.Decode(t, &verdict)
	if verdict.OK {
		t.Fatal("probe reported ok for an upstream 500")
	}
	if verdict.Status != http.StatusInternalServerError {
		t.Errorf("status = %d, want 500", verdict.Status)
	}
	if !strings.Contains(verdict.Error, "Internal server error") {
		t.Errorf("error = %q, want the upstream message", verdict.Error)
	}
}

// TestModelTestDefaultsToTheChatLane keeps the LLM probe on the lane it always
// used: the dashboard's provider page passes no kind, and that page's models are
// chat models.
func TestModelTestDefaultsToTheChatLane(t *testing.T) {
	env, up := newProviderEnv(t)

	res := env.Post(t, "/api/models/test", map[string]string{"model": "ds/deepseek-chat"})
	if res.Status != http.StatusOK {
		t.Fatalf("status = %d, body %s", res.Status, truncate(res.Body))
	}

	var verdict struct {
		OK    bool   `json:"ok"`
		Error string `json:"error"`
	}
	res.Decode(t, &verdict)
	if !verdict.OK {
		t.Fatalf("chat probe failed: %s", verdict.Error)
	}

	last := up.Last(t)
	if !strings.HasSuffix(last.Path, "/chat/completions") {
		t.Errorf("upstream path = %q, want the chat completions lane", last.Path)
	}
	if !strings.Contains(string(last.Body), `"max_tokens":1024`) {
		t.Errorf("probe body = %s, want the 1024-token reasoning budget", string(last.Body))
	}
}

// TestModelTestRejectsAnUnknownKind pins the contract the other media kinds rely
// on: an endpoint with no probe behind it is refused, not silently answered by
// the chat lane that would report a false failure.
func TestModelTestRejectsAnUnknownKind(t *testing.T) {
	env := newEnv(t)

	res := env.Post(t, "/api/models/test", map[string]string{
		"model": "ocz/jev-1.13",
		"kind":  "imageToText",
	})
	if res.Status != http.StatusBadRequest {
		t.Fatalf("status = %d, want 400: %s", res.Status, truncate(res.Body))
	}
}

// TestModelTestReachesUpstreamEvenWhenConnectionIsPreCooled asserts that
// calling /api/models/test can still probe a pre-cooled connection so operators
// can verify whether an upstream model has recovered.
func TestModelTestReachesUpstreamEvenWhenConnectionIsPreCooled(t *testing.T) {
	env, up := newProviderEnv(t)

	// Pre-cool the connection
	until := time.Now().UTC().Add(10 * time.Minute)
	if err := env.Repo.LockConnectionRateLimit("conn-deepseek", until, 1, http.StatusTooManyRequests, "rate limited"); err != nil {
		t.Fatalf("pre-cooling connection: %v", err)
	}

	res := env.Post(t, "/api/models/test", map[string]string{"model": "ds/deepseek-chat"})
	if res.Status != http.StatusOK {
		t.Fatalf("status = %d, body %s", res.Status, truncate(res.Body))
	}

	var verdict struct {
		OK bool `json:"ok"`
	}
	res.Decode(t, &verdict)
	if !verdict.OK {
		t.Fatal("probe should reach upstream even when connection is pre-cooled")
	}

	if up.Count() != 1 {
		t.Errorf("upstream count = %d, want 1", up.Count())
	}
}

// TestModelTestFailingProbeDoesNotMutateCooldownState ensures that a failing
// test probe is read-only w.r.t. production cooldowns and strike counters.
func TestModelTestFailingProbeDoesNotMutateCooldownState(t *testing.T) {
	env := newEnv(t)
	up := env.NewUpstream(t, JSONResponder(http.StatusTooManyRequests, `{"error":{"message":"Rate limit exceeded"}}`))
	env.AddConnection(t, "conn-fail", "deepseek", "DeepSeek Test", up, "sk-test")

	res := env.Post(t, "/api/models/test", map[string]string{"model": "ds/deepseek-chat"})
	if res.Status != http.StatusOK {
		t.Fatalf("status = %d, body %s", res.Status, truncate(res.Body))
	}

	var verdict struct {
		OK bool `json:"ok"`
	}
	res.Decode(t, &verdict)
	if verdict.OK {
		t.Fatal("expected probe to fail on upstream 429")
	}

	// Verify DB cooldown state is untouched
	conn, err := env.Repo.GetProviderConnectionByID("conn-fail")
	if err != nil {
		t.Fatalf("get connection: %v", err)
	}
	if until, ok := db.ConnectionCooldownUntil(conn.Data); ok {
		t.Errorf("rateLimitedUntil should not be set by probe, got: %v", until)
	}
	if locked, _ := env.Repo.IsConnectionModelLocked("conn-fail", "deepseek-chat"); locked {
		t.Error("modelLock should not be set by probe")
	}
	if level := env.Repo.GetConnectionBackoffLevel("conn-fail"); level != 0 {
		t.Errorf("backoffLevel = %d, want 0", level)
	}
}

// TestModelTestPassingProbeClearsProductionCooldownState pins L-1a.
//
// REVISION (owner task 2026-12-02): this test previously asserted the OPPOSITE
// — that a passing probe does NOT clear rateLimitedUntil or reset backoffLevel.
// That pinned the exact bug L-1 fixes: the probe reached the provider for real
// and proved the lock stale, but the dashboard still showed the account parked,
// so a green "Test model" badge coexisted with user traffic being rejected on
// the same lock. The success path now clears the lock (clearLocksOnSuccess),
// which is what the operator asked for. Probe writes stay gated: no usage row
// is recorded (TestModelTestProbeRecordsNoUsage covers that).
func TestModelTestPassingProbeClearsProductionCooldownState(t *testing.T) {
	env, _ := newProviderEnv(t)

	// Pre-cool connection with specific backoffLevel
	until := time.Now().UTC().Add(time.Hour)
	if err := env.Repo.LockConnectionRateLimit("conn-deepseek", until, 3, http.StatusTooManyRequests, "quota exhausted"); err != nil {
		t.Fatalf("lock connection: %v", err)
	}

	res := env.Post(t, "/api/models/test", map[string]string{"model": "ds/deepseek-chat"})
	if res.Status != http.StatusOK {
		t.Fatalf("status = %d, body %s", res.Status, truncate(res.Body))
	}

	var verdict struct {
		OK bool `json:"ok"`
	}
	res.Decode(t, &verdict)
	if !verdict.OK {
		t.Fatal("expected probe to pass")
	}

	// Verify cooldown and backoff WERE cleared by probe success (L-1a)
	conn, err := env.Repo.GetProviderConnectionByID("conn-deepseek")
	if err != nil {
		t.Fatalf("get connection: %v", err)
	}
	if _, ok := db.ConnectionCooldownUntil(conn.Data); ok {
		t.Error("a passing probe should clear production rateLimitedUntil; a green badge with a parked account is the L-1 bug")
	}
	if level := env.Repo.GetConnectionBackoffLevel("conn-deepseek"); level != 0 {
		t.Errorf("backoffLevel = %d, want 0 (probe proved the account usable)", level)
	}
}

// TestModelTest410DoesNotRecordDeprecationOr24HourLock asserts that a 410 probe
// failure does not record a permanent model deprecation or write a 24h model lock.
func TestModelTest410DoesNotRecordDeprecationOr24HourLock(t *testing.T) {
	env := newEnv(t)
	up := env.NewUpstream(t, JSONResponder(http.StatusGone, `{"error":{"type":"ModelDeprecated","message":"model retired"}}`))
	env.AddConnection(t, "conn-410", "deepseek", "DeepSeek 410", up, "sk-410")

	res := env.Post(t, "/api/models/test", map[string]string{"model": "ds/deepseek-chat"})
	if res.Status != http.StatusOK {
		t.Fatalf("status = %d, body %s", res.Status, truncate(res.Body))
	}

	var verdict struct {
		OK     bool `json:"ok"`
		Status int  `json:"status"`
	}
	res.Decode(t, &verdict)
	if verdict.OK || verdict.Status != http.StatusGone {
		t.Errorf("verdict = %+v, want status 410 and not OK", verdict)
	}

	// Verify no modelLock written on conn-410
	if locked, _ := env.Repo.IsConnectionModelLocked("conn-410", "deepseek-chat"); locked {
		t.Error("probe 410 should not write modelLock")
	}

	// Verify no deprecation row in db
	deps, err := env.Repo.ListModelDeprecations("deepseek")
	if err != nil {
		t.Fatalf("get deprecations: %v", err)
	}
	if len(deps) > 0 {
		t.Errorf("expected 0 deprecation rows, got %d", len(deps))
	}
}
