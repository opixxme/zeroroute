// 9RouterX — source port and modifications by https://github.com/yanstd888/ — https://t.me/aiclub_id
// ZRouterX — fork of 9RouterX by yanstd888 (https://github.com/yanstd888/9routerx), maintained by zaiyin (https://github.com/zaiyin/zrouterx)
package dashboard

import (
	"context"
	"fmt"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync"
	"testing"
	"time"

	"zrouterx/proxy/internal/warpegress"
)

// warpDashboardRunner is the docker fake for the warp dashboard tests: no
// real docker binary is ever executed.
type warpDashboardRunner struct {
	mu sync.Mutex

	calls      []string
	inspectOut string
	runErr     error
}

func (f *warpDashboardRunner) Run(ctx context.Context, name string, args ...string) (string, error) {
	_ = ctx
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

func (f *warpDashboardRunner) countCalls(prefix string) int {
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

// warpDashboardTransport answers the trace probe with a canned body.
type warpDashboardTransport struct {
	body string
}

func (f warpDashboardTransport) RoundTrip(req *http.Request) (*http.Response, error) {
	return &http.Response{
		StatusCode: http.StatusOK,
		Body:       io.NopCloser(strings.NewReader(f.body)),
		Header:     make(http.Header),
	}, nil
}

// installWarpDashboardManager swaps the process-wide manager for a fake
// one and restores the original afterwards.
func installWarpDashboardManager(t *testing.T, probeBody string, wait time.Duration) *warpDashboardRunner {
	t.Helper()
	runner := &warpDashboardRunner{inspectOut: "true\n"}
	cfg := warpegress.Config{
		Container: "warp-socks", Port: 9091, Image: "img",
		MinRotateInterval: time.Minute, RotateWait: wait, ProbeTimeout: time.Second,
	}
	mgr := warpegress.NewManager(cfg, runner).WithTransport(warpDashboardTransport{body: probeBody})
	orig := warpegress.Default
	warpegress.SetDefault(mgr)
	t.Cleanup(func() { warpegress.SetDefault(orig) })
	return runner
}

func TestHandleWarpEgressEndpoints(t *testing.T) {
	repo, cleanup := setupTestDB(t)
	defer cleanup()
	h := NewDashboardHandler(repo)
	runner := installWarpDashboardManager(t, "ip=203.0.113.7\nwarp=on\n", 10*time.Second)

	post := func(handler func(http.ResponseWriter, *http.Request), path, body string) *httptest.ResponseRecorder {
		req := httptest.NewRequest(http.MethodPost, path, strings.NewReader(body))
		rec := httptest.NewRecorder()
		handler(rec, req)
		return rec
	}

	// Default mode is none.
	req := httptest.NewRequest(http.MethodGet, "/api/proxy-pools/warp", nil)
	rec := httptest.NewRecorder()
	h.HandleGetWarpEgress(rec, req)
	if rec.Code != http.StatusOK {
		t.Fatalf("GET warp status = %d, want 200", rec.Code)
	}
	if body := rec.Body.String(); !strings.Contains(body, `"mode":"none"`) {
		t.Errorf("GET warp body = %s, want mode none by default", body)
	}
	if body := rec.Body.String(); !strings.Contains(body, `"running":true`) {
		t.Errorf("GET warp body = %s, want running true with the fake container up", body)
	}

	// Unknown mode is a 400 and must not arm anything.
	if rec := post(h.HandleSetWarpEgressMode, "/api/proxy-pools/warp/mode", `{"mode":"socks"}`); rec.Code != http.StatusBadRequest {
		t.Errorf("POST mode socks = %d, want 400", rec.Code)
	}
	// Empty body is a 400.
	if rec := post(h.HandleSetWarpEgressMode, "/api/proxy-pools/warp/mode", ``); rec.Code != http.StatusBadRequest {
		t.Errorf("POST mode empty body = %d, want 400", rec.Code)
	}

	// Arm warp, then read it back through the status endpoint.
	if rec := post(h.HandleSetWarpEgressMode, "/api/proxy-pools/warp/mode", `{"mode":"warp"}`); rec.Code != http.StatusOK {
		t.Fatalf("POST mode warp = %d, want 200", rec.Code)
	} else if body := rec.Body.String(); !strings.Contains(body, `"mode":"warp"`) {
		t.Errorf("POST mode warp body = %s, want mode warp", body)
	}
	req = httptest.NewRequest(http.MethodGet, "/api/proxy-pools/warp", nil)
	rec = httptest.NewRecorder()
	h.HandleGetWarpEgress(rec, req)
	if body := rec.Body.String(); !strings.Contains(body, `"mode":"warp"`) {
		t.Errorf("GET warp body after set = %s, want mode warp", body)
	}

	// Manual rotate recreates the container once and reports the new IP.
	if rec := post(h.HandleRotateWarpEgress, "/api/proxy-pools/warp/rotate", ``); rec.Code != http.StatusOK {
		t.Fatalf("POST rotate = %d, want 200", rec.Code)
	} else if body := rec.Body.String(); !strings.Contains(body, `"ok":true`) || !strings.Contains(body, `"ip":"203.0.113.7"`) {
		t.Errorf("POST rotate body = %s, want ok true with the probed ip", body)
	}
	if n := runner.countCalls("docker run"); n != 1 {
		t.Errorf("docker run called %d times, want 1", n)
	}

	// Back to none.
	if rec := post(h.HandleSetWarpEgressMode, "/api/proxy-pools/warp/mode", `{"mode":"none"}`); rec.Code != http.StatusOK {
		t.Fatalf("POST mode none = %d, want 200", rec.Code)
	}
}

func TestHandleRotateWarpEgress_UnhealthyContainerReportsNotOK(t *testing.T) {
	repo, cleanup := setupTestDB(t)
	defer cleanup()
	h := NewDashboardHandler(repo)
	installWarpDashboardManager(t, "ip=203.0.113.7\nwarp=off\n", 2500*time.Millisecond)

	req := httptest.NewRequest(http.MethodPost, "/api/proxy-pools/warp/rotate", nil)
	rec := httptest.NewRecorder()
	h.HandleRotateWarpEgress(rec, req)
	if rec.Code != http.StatusOK {
		t.Fatalf("POST rotate = %d, want 200 with ok=false in the body", rec.Code)
	}
	if body := rec.Body.String(); !strings.Contains(body, `"ok":false`) {
		t.Errorf("POST rotate body = %s, want ok false when the probe never turns healthy", body)
	}
}
