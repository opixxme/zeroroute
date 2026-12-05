// 9RouterX — this file is part of a port maintained by https://github.com/yanstd888/ — https://t.me/aiclub_id
// ZRouterX — fork of 9RouterX by yanstd888 (https://github.com/yanstd888/9routerx), maintained by zaiyin (https://github.com/zaiyin/zrouterx)
package dashboard

import (
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"net/url"
	"strconv"
	"strings"
	"sync"
	"testing"

	"github.com/go-chi/chi/v5"
	"zrouterx/proxy/internal/db"
	"zrouterx/proxy/internal/opencodedaemon"
)

// opencodeDaemonFixture boots a handler with a settings table and swaps
// the process-wide daemon for one whose starter is fake and whose health
// endpoint is an httptest server, so no test ever spawns a real binary.
func opencodeDaemonFixture(t *testing.T) (chi.Router, *opencodedaemon.Manager, *opencodeDaemonTestHealth, *db.Repo, func()) {
	t.Helper()
	repo, cleanup := setupTestDB(t)
	health := newOpencodeDaemonTestHealth(t)
	mgr := opencodedaemon.NewManager()
	mgr.UpdateConfig(opencodedaemon.Config{Enabled: false, Port: health.port(t)})
	mgr.Starter = (&opencodeDaemonTestStarter{onStart: func() { health.setHealthy(true) }}).start
	mgr.FindBinary = func() (string, error) { return "/usr/bin/opencode", nil }
	mgr.DataDir = t.TempDir
	previous := opencodedaemon.SetDefault(mgr)
	h := NewDashboardHandler(repo)
	router := chi.NewRouter()
	RegisterRoutes(router, h)
	return router, mgr, health, repo, func() {
		mgr.Shutdown()
		opencodedaemon.SetDefault(previous)
		cleanup()
	}
}

type opencodeDaemonTestHealth struct {
	server  *httptest.Server
	mu      sync.Mutex
	healthy bool
}

func newOpencodeDaemonTestHealth(t *testing.T) *opencodeDaemonTestHealth {
	t.Helper()
	h := &opencodeDaemonTestHealth{}
	mux := http.NewServeMux()
	mux.HandleFunc("/global/health", func(w http.ResponseWriter, r *http.Request) {
		h.mu.Lock()
		healthy := h.healthy
		h.mu.Unlock()
		fmt.Fprintf(w, `{"healthy":%t,"version":"1.2.3"}`, healthy)
	})
	h.server = httptest.NewServer(mux)
	t.Cleanup(h.server.Close)
	return h
}

func (h *opencodeDaemonTestHealth) setHealthy(healthy bool) {
	h.mu.Lock()
	h.healthy = healthy
	h.mu.Unlock()
}

func (h *opencodeDaemonTestHealth) port(t *testing.T) int {
	t.Helper()
	u, err := url.Parse(h.server.URL)
	if err != nil {
		t.Fatalf("parse health URL: %v", err)
	}
	p, err := strconv.Atoi(u.Port())
	if err != nil {
		t.Fatalf("parse health port: %v", err)
	}
	return p
}

type opencodeDaemonTestStarter struct {
	mu      sync.Mutex
	calls   int
	onStart func()
	last    *opencodeDaemonTestProcess
}

type opencodeDaemonTestProcess struct {
	done chan struct{}
}

func (p *opencodeDaemonTestProcess) Pid() int { return 4242 }
func (p *opencodeDaemonTestProcess) Wait() error {
	<-p.done
	return nil
}
func (p *opencodeDaemonTestProcess) Terminate() error {
	select {
	case <-p.done:
	default:
		close(p.done)
	}
	return nil
}

func (s *opencodeDaemonTestStarter) start(_ context.Context, _ string, _ []string, _ string, _ []string) (opencodedaemon.Process, error) {
	s.mu.Lock()
	s.calls++
	hook := s.onStart
	s.mu.Unlock()
	if hook != nil {
		hook()
	}
	proc := &opencodeDaemonTestProcess{done: make(chan struct{})}
	s.mu.Lock()
	s.last = proc
	s.mu.Unlock()
	return proc, nil
}

func postOpencodeDaemon(t *testing.T, router chi.Router, body string) (int, map[string]any) {
	t.Helper()
	req := httptest.NewRequest(http.MethodPost, "/api/opencode-daemon", strings.NewReader(body))
	rec := httptest.NewRecorder()
	router.ServeHTTP(rec, req)
	var out map[string]any
	_ = json.Unmarshal(rec.Body.Bytes(), &out)
	return rec.Code, out
}

func TestOpencodeDaemonEndpoints(t *testing.T) {
	router, mgr, health, repo, cleanup := opencodeDaemonFixture(t)
	defer cleanup()

	// GET before anything: off by default, not running.
	req := httptest.NewRequest(http.MethodGet, "/api/opencode-daemon", nil)
	rec := httptest.NewRecorder()
	router.ServeHTTP(rec, req)
	if rec.Code != http.StatusOK {
		t.Fatalf("GET status = %d: %s", rec.Code, rec.Body.String())
	}
	var status map[string]any
	if err := json.Unmarshal(rec.Body.Bytes(), &status); err != nil {
		t.Fatalf("decode status: %v", err)
	}
	if status["enabled"] != false || status["running"] != false {
		t.Fatalf("initial status = %v, want disabled + stopped", status)
	}

	// Start spawns (health flips on spawn) and persists enabled=true.
	// The port is passed explicitly: the handler loads the persisted
	// config, and the test's fake health server listens on a random port.
	code, out := postOpencodeDaemon(t, router, fmt.Sprintf(`{"action":"start","port":%d}`, health.port(t)))
	if code != http.StatusOK {
		t.Fatalf("start status = %d: %v", code, out)
	}
	if out["running"] != true || out["enabled"] != true {
		t.Fatalf("start response = %v, want running + enabled", out)
	}
	if out["pid"] == nil || out["pid"] == float64(0) {
		t.Fatalf("start response has no pid: %v", out)
	}
	if mgr.BaseURL() == "" {
		t.Fatalf("manager BaseURL empty after start")
	}
	if saved := loadOpencodeDaemonConfig(repo); saved.Enabled != true {
		t.Fatalf("saved config enabled = %v, want true", saved.Enabled)
	}

	// Stop terminates and persists enabled=false.
	code, out = postOpencodeDaemon(t, router, `{"action":"stop"}`)
	if code != http.StatusOK {
		t.Fatalf("stop status = %d: %v", code, out)
	}
	if out["running"] != false || out["enabled"] != false {
		t.Fatalf("stop response = %v, want stopped + disabled", out)
	}
	if mgr.BaseURL() != "" {
		t.Fatalf("manager BaseURL = %q after stop", mgr.BaseURL())
	}

	// Restart after a crash: the server comes back.
	health.setHealthy(false)
	code, out = postOpencodeDaemon(t, router, `{"action":"restart"}`)
	if code != http.StatusOK {
		t.Fatalf("restart status = %d: %v", code, out)
	}
	if out["running"] != true {
		t.Fatalf("restart response = %v, want running", out)
	}

	// Bad action is a 400.
	code, _ = postOpencodeDaemon(t, router, `{"action":"explode"}`)
	if code != http.StatusBadRequest {
		t.Fatalf("bad action status = %d, want 400", code)
	}
}
