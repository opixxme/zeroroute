// 9RouterX — source port and modifications by https://github.com/yanstd888/ — https://t.me/aiclub_id
// ZRouterX — fork of 9RouterX by yanstd888 (https://github.com/yanstd888/9routerx), maintained by zaiyin (https://github.com/zaiyin/zrouterx)
package chat

import (
	"context"
	"errors"
	"fmt"
	"io"
	"net/http"
	"strings"
	"sync"
	"testing"
	"time"

	json "encoding/json/v2"

	"zrouterx/proxy/internal/warpegress"
)

// warpTestRunner records docker calls and answers them from canned values.
// Any call is a test failure signal when the test expects docker untouched:
// the test asserts on calls instead of panicking, so the failure names the
// command that should never have run.
type warpTestRunner struct {
	mu sync.Mutex

	calls      []string
	inspectOut string
	runErr     error
}

func (f *warpTestRunner) Run(ctx context.Context, name string, args ...string) (string, error) {
	f.mu.Lock()
	f.calls = append(f.calls, name+" "+strings.Join(args, " "))
	f.mu.Unlock()
	if len(args) == 0 {
		return "", fmt.Errorf("no args")
	}
	switch args[0] {
	case "inspect":
		return f.inspectOut, nil
	case "version":
		return "28.0.0", nil
	case "rm":
		return "", nil
	case "run":
		return "", f.runErr
	default:
		return "", fmt.Errorf("unexpected docker subcommand %q", args[0])
	}
}

func (f *warpTestRunner) countCalls(prefix string) int {
	f.mu.Lock()
	defer f.mu.Unlock()
	n := 0
	for _, c := range f.calls {
		if strings.HasPrefix(c, prefix) {
			n++
		}
	}
	return n
}

// warpTestTransport answers the trace probe with a canned body, no network.
type warpTestTransport struct {
	body string
}

func (f warpTestTransport) RoundTrip(req *http.Request) (*http.Response, error) {
	return &http.Response{
		StatusCode: http.StatusOK,
		Body:       io.NopCloser(strings.NewReader(f.body)),
		Header:     make(http.Header),
	}, nil
}

// warpTestManager builds a fake-backed manager and installs it as the
// process-wide Default for the test, restoring the original afterwards.
func warpTestManager(t *testing.T, probeBody string, wait time.Duration, runErr error) *warpTestRunner {
	t.Helper()
	runner := &warpTestRunner{inspectOut: "true\n", runErr: runErr}
	cfg := warpegress.Config{
		Container: "warp-socks", Port: 9091, Image: "img",
		MinRotateInterval: time.Minute, RotateWait: wait, ProbeTimeout: time.Second,
	}
	mgr := warpegress.NewManager(cfg, runner).WithTransport(warpTestTransport{body: probeBody})
	orig := warpegress.Default
	warpegress.SetDefault(mgr)
	t.Cleanup(func() { warpegress.SetDefault(orig) })
	return runner
}

func warpTestHandler(t *testing.T, mode string) *ChatHandler {
	t.Helper()
	repo := newTestRepo(t)
	if mode != "" {
		if err := repo.UpdateSettingsRaw(map[string]any{"opencodeEgressMode": mode}); err != nil {
			t.Fatalf("UpdateSettingsRaw: %v", err)
		}
	}
	return NewChatHandler(repo)
}

func TestApplyWarpEgress_ModeNoneTouchesNothing(t *testing.T) {
	runner := warpTestManager(t, "ip=203.0.113.7\nwarp=on\n", 10*time.Second, nil)
	h := warpTestHandler(t, "none")
	connData := &ConnectionData{ProxyPoolID: "pool-1"}

	h.applyWarpEgress("opencode", connData)

	if connData.ProxyPoolID != "pool-1" {
		t.Errorf("ProxyPoolID = %q, want pool-1 (unchanged in mode none)", connData.ProxyPoolID)
	}
	if connData.ConnectionProxyURL != "" || connData.ConnectionProxyEnabled || connData.StrictProxy {
		t.Errorf("connData gained a proxy in mode none: %+v", connData)
	}
	if n := runner.countCalls("docker"); n != 0 {
		t.Errorf("docker called %d times in mode none, want 0: %v", n, runner.calls)
	}
}

func TestApplyWarpEgress_ModeWarpPointsAtWarp(t *testing.T) {
	h := warpTestHandler(t, "warp")
	connData := &ConnectionData{ProxyPoolID: "pool-1"}

	h.applyWarpEgress("opencode", connData)

	if connData.ProxyPoolID != "" {
		t.Errorf("ProxyPoolID = %q, want empty (warp replaces pool selection)", connData.ProxyPoolID)
	}
	if !connData.ConnectionProxyEnabled || connData.ConnectionProxyURL != "http://127.0.0.1:9091" {
		t.Errorf("proxy = enabled=%v url=%q, want enabled with http://127.0.0.1:9091",
			connData.ConnectionProxyEnabled, connData.ConnectionProxyURL)
	}
	if !connData.StrictProxy {
		t.Error("StrictProxy = false, want true: a warp request must never escape direct")
	}
}

func TestApplyWarpEgress_OnlyOpencode(t *testing.T) {
	h := warpTestHandler(t, "warp")
	for _, provider := range []string{"opencode-zen", "opencode-go", "claude", "gemini-web"} {
		connData := &ConnectionData{ProxyPoolID: "pool-1"}
		h.applyWarpEgress(provider, connData)
		if connData.ProxyPoolID != "pool-1" || connData.ConnectionProxyURL != "" {
			t.Errorf("provider %s: connData changed to %+v, want untouched", provider, connData)
		}
	}
}

func TestApplyWarpEgress_ExplicitConnectionProxyKept(t *testing.T) {
	h := warpTestHandler(t, "warp")
	connData := &ConnectionData{ProxyPoolID: "pool-1", ConnectionProxyURL: "http://127.0.0.1:8888"}
	h.applyWarpEgress("opencode", connData)
	if connData.ProxyPoolID != "pool-1" || connData.ConnectionProxyURL != "http://127.0.0.1:8888" {
		t.Errorf("explicit per-connection proxy was overridden: %+v", connData)
	}
}

func TestApplyWarpEgress_NilHandlerAndNilRepoAreOff(t *testing.T) {
	var h *ChatHandler
	h.applyWarpEgress("opencode", &ConnectionData{ProxyPoolID: "pool-1"})
	if h.warpEgressEnabled() {
		t.Error("nil handler reports warp enabled")
	}
	plain := NewChatHandler(nil)
	if plain.warpEgressEnabled() {
		t.Error("nil repo reports warp enabled")
	}
}

func freeTierRefusal() *upstreamError {
	return &upstreamError{
		StatusCode: http.StatusForbidden,
		Body:       []byte(`{"error":{"type":"FreeTierError","message":"OpenCode's free tier can only be used from within OpenCode."}}`),
	}
}

func decodeWarpError(t *testing.T, err error) (*upstreamError, map[string]any) {
	t.Helper()
	var ue *upstreamError
	if !errors.As(err, &ue) {
		t.Fatalf("error is not an *upstreamError: %T %v", err, err)
	}
	var body map[string]any
	if err := json.Unmarshal(ue.Body, &body); err != nil {
		t.Fatalf("error body is not JSON: %v", err)
	}
	return ue, body
}

func TestWarpAwareOpencodeClosureError_ModeNoneClassifiesWithoutDocker(t *testing.T) {
	runner := warpTestManager(t, "ip=203.0.113.7\nwarp=on\n", 10*time.Second, nil)
	h := warpTestHandler(t, "none")

	err := h.warpAwareOpencodeClosureError(context.Background(), "opencode", "jev-1.13-free", freeTierRefusal())

	ue, body := decodeWarpError(t, err)
	if ue.StatusCode != http.StatusServiceUnavailable {
		t.Errorf("status = %d, want 503", ue.StatusCode)
	}
	errObj, _ := body["error"].(map[string]any)
	if errObj["type"] != "free_tier_unavailable" {
		t.Errorf("type = %v, want free_tier_unavailable", errObj["type"])
	}
	if ue.Header.Get("Retry-After") != "30" {
		t.Errorf("Retry-After = %q, want 30", ue.Header.Get("Retry-After"))
	}
	if n := runner.countCalls("docker"); n != 0 {
		t.Errorf("docker called %d times in mode none, want 0", n)
	}
}

func TestWarpAwareOpencodeClosureError_ModeWarpRotates(t *testing.T) {
	runner := warpTestManager(t, "ip=203.0.113.7\nwarp=on\n", 10*time.Second, nil)
	h := warpTestHandler(t, "warp")

	err := h.warpAwareOpencodeClosureError(context.Background(), "opencode", "jev-1.13-free", freeTierRefusal())

	ue, body := decodeWarpError(t, err)
	if ue.StatusCode != http.StatusServiceUnavailable {
		t.Errorf("status = %d, want 503", ue.StatusCode)
	}
	errObj, _ := body["error"].(map[string]any)
	if errObj["type"] != "rotation_in_progress" {
		t.Errorf("type = %v, want rotation_in_progress", errObj["type"])
	}
	if errObj["errorCode"] != "ROTATION_IN_PROGRESS" {
		t.Errorf("errorCode = %v, want ROTATION_IN_PROGRESS", errObj["errorCode"])
	}
	if ue.Header.Get("Retry-After") != "2" {
		t.Errorf("Retry-After = %q, want 2 after a fresh rotation", ue.Header.Get("Retry-After"))
	}
	if n := runner.countCalls("docker run"); n != 1 {
		t.Errorf("docker run called %d times, want 1", n)
	}
}

func TestWarpAwareOpencodeClosureError_ModeWarpRotationFailureWaitsLong(t *testing.T) {
	runner := warpTestManager(t, "ip=203.0.113.7\nwarp=off\n", 2500*time.Millisecond, nil)
	h := warpTestHandler(t, "warp")

	err := h.warpAwareOpencodeClosureError(context.Background(), "opencode", "jev-1.13-free", freeTierRefusal())

	ue, body := decodeWarpError(t, err)
	if ue.StatusCode != http.StatusServiceUnavailable {
		t.Errorf("status = %d, want 503", ue.StatusCode)
	}
	errObj, _ := body["error"].(map[string]any)
	if errObj["type"] != "rotation_in_progress" {
		t.Errorf("type = %v, want rotation_in_progress", errObj["type"])
	}
	if ue.Header.Get("Retry-After") != "60" {
		t.Errorf("Retry-After = %q, want 60 when rotation fails", ue.Header.Get("Retry-After"))
	}
	if n := runner.countCalls("docker run"); n != 1 {
		t.Errorf("docker run called %d times, want 1", n)
	}
}

func TestWarpAwareOpencodeClosureError_NonRefusalUntouched(t *testing.T) {
	runner := warpTestManager(t, "ip=203.0.113.7\nwarp=on\n", 10*time.Second, nil)
	h := warpTestHandler(t, "warp")
	orig := &upstreamError{
		StatusCode: http.StatusUnauthorized,
		Body:       []byte(`{"error":{"type":"auth","message":"bad key"}}`),
	}

	err := h.warpAwareOpencodeClosureError(context.Background(), "opencode", "jev-1.13-free", orig)

	if !errors.Is(err, orig) {
		t.Errorf("non-refusal error was rewritten: %v", err)
	}
	if n := runner.countCalls("docker"); n != 0 {
		t.Errorf("docker called %d times for a non-refusal, want 0", n)
	}
}

func TestWarpRotationRetryAfter(t *testing.T) {
	tests := []struct {
		name     string
		rotation warpegress.RotateResult
		rotErr   error
		want     int
	}{
		{name: "fresh rotation waits 2s", rotation: warpegress.RotateResult{OK: true, IP: "203.0.113.7"}, want: 2},
		{name: "reused rotation waits out the cooldown", rotation: warpegress.RotateResult{OK: true, Reused: true, RetryAfter: 42 * time.Second}, want: 42},
		{name: "reused rotation rounds up", rotation: warpegress.RotateResult{OK: true, Reused: true, RetryAfter: 1500 * time.Millisecond}, want: 2},
		{name: "failed rotation waits 60s", rotation: warpegress.RotateResult{OK: false}, want: 60},
		{name: "rotation error waits 60s", rotation: warpegress.RotateResult{}, rotErr: fmt.Errorf("docker missing"), want: 60},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			if got := warpRotationRetryAfter(tt.rotation, tt.rotErr); got != tt.want {
				t.Errorf("warpRotationRetryAfter() = %d, want %d", got, tt.want)
			}
		})
	}
}
