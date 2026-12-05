// 9RouterX — this file is part of a port maintained by https://github.com/yanstd888/ — https://t.me/aiclub_id
// ZRouterX — fork of 9RouterX by yanstd888 (https://github.com/yanstd888/9routerx), maintained by zaiyin (https://github.com/zaiyin/zrouterx)
package opencodedaemon

import (
	"context"
	"fmt"
	"net/http"
	"net/http/httptest"
	"net/url"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"sync"
	"testing"
	"time"
)

// fakeProcess is a stand-in for a spawned `opencode serve`: Wait blocks
// until the test kills it, Terminate records the signal and exits.
type fakeProcess struct {
	pid     int
	done    chan struct{}
	mu      sync.Mutex
	signals []string
}

func newFakeProcess(pid int) *fakeProcess {
	return &fakeProcess{pid: pid, done: make(chan struct{})}
}

func (f *fakeProcess) Pid() int { return f.pid }

func (f *fakeProcess) Wait() error {
	<-f.done
	return nil
}

func (f *fakeProcess) Terminate() error {
	f.mu.Lock()
	f.signals = append(f.signals, "TERM")
	f.mu.Unlock()
	select {
	case <-f.done:
	default:
		close(f.done)
	}
	return nil
}

// kill simulates the process dying on its own (crash / operator kill).
func (f *fakeProcess) kill() {
	select {
	case <-f.done:
	default:
		close(f.done)
	}
}

func (f *fakeProcess) signalsSeen() []string {
	f.mu.Lock()
	defer f.mu.Unlock()
	return append([]string(nil), f.signals...)
}

// fakeHealth is an httptest server answering /global/health with a
// toggleable healthy flag.
type fakeHealth struct {
	server  *httptest.Server
	mu      sync.Mutex
	healthy bool
	version string
}

func newFakeHealth(t *testing.T) *fakeHealth {
	t.Helper()
	fh := &fakeHealth{version: "1.2.3"}
	mux := http.NewServeMux()
	mux.HandleFunc("/global/health", func(w http.ResponseWriter, r *http.Request) {
		fh.mu.Lock()
		healthy, version := fh.healthy, fh.version
		fh.mu.Unlock()
		fmt.Fprintf(w, `{"healthy":%t,"version":%q}`, healthy, version)
	})
	fh.server = httptest.NewServer(mux)
	t.Cleanup(fh.server.Close)
	return fh
}

func (f *fakeHealth) setHealthy(healthy bool) {
	f.mu.Lock()
	f.healthy = healthy
	f.mu.Unlock()
}

func (f *fakeHealth) port(t *testing.T) int {
	t.Helper()
	u, err := url.Parse(f.server.URL)
	if err != nil {
		t.Fatalf("parse fake health URL: %v", err)
	}
	p, err := strconv.Atoi(u.Port())
	if err != nil {
		t.Fatalf("parse fake health port: %v", err)
	}
	return p
}

type fakeStarter struct {
	mu       sync.Mutex
	calls    int
	binaries []string
	argSets  [][]string
	dirs     []string
	envSets  [][]string
	onStart  func()
	last     *fakeProcess
}

func (s *fakeStarter) start(_ context.Context, binary string, args []string, dir string, env []string) (Process, error) {
	s.mu.Lock()
	s.calls++
	s.binaries = append(s.binaries, binary)
	s.argSets = append(s.argSets, append([]string(nil), args...))
	s.dirs = append(s.dirs, dir)
	s.envSets = append(s.envSets, append([]string(nil), env...))
	hook := s.onStart
	pid := 1000 + s.calls
	s.mu.Unlock()
	if hook != nil {
		hook()
	}
	proc := newFakeProcess(pid)
	s.mu.Lock()
	s.last = proc
	s.mu.Unlock()
	return proc, nil
}

func (s *fakeStarter) callCount() int {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.calls
}

func newTestManager(t *testing.T, health *fakeHealth) (*Manager, *fakeStarter) {
	t.Helper()
	starter := &fakeStarter{}
	m := NewManager()
	m.cfg = Config{Enabled: true, Port: health.port(t)}
	m.Starter = starter.start
	m.FindBinary = func() (string, error) { return "/usr/bin/opencode", nil }
	m.DataDir = t.TempDir
	t.Cleanup(m.Shutdown)
	return m, starter
}

func waitFor(t *testing.T, what string, cond func() bool) {
	t.Helper()
	deadline := time.Now().Add(5 * time.Second)
	for time.Now().Before(deadline) {
		if cond() {
			return
		}
		time.Sleep(10 * time.Millisecond)
	}
	t.Fatalf("timed out waiting for %s", what)
}

func TestDaemonEnsureAdoptsHealthyServer(t *testing.T) {
	health := newFakeHealth(t)
	health.setHealthy(true)
	m, starter := newTestManager(t, health)

	got, err := m.Ensure(context.Background())
	if err != nil {
		t.Fatalf("Ensure: %v", err)
	}
	if got != health.server.URL {
		t.Fatalf("URL = %q, want %q", got, health.server.URL)
	}
	if starter.callCount() != 0 {
		t.Fatalf("spawned %d processes, want 0 (healthy server adopted)", starter.callCount())
	}
	st := m.Status()
	if !st.Running || st.Managed {
		t.Fatalf("status = %+v, want running adopted (managed=false)", st)
	}
	if st.Version != "1.2.3" || st.PID != 0 {
		t.Fatalf("status = %+v, want version 1.2.3 and no pid for adopted server", st)
	}
	if m.BaseURL() != health.server.URL {
		t.Fatalf("BaseURL = %q", m.BaseURL())
	}
}

func TestDaemonEnsureSpawnsWhenUnhealthy(t *testing.T) {
	health := newFakeHealth(t)
	m, starter := newTestManager(t, health)
	// The server comes up as a side effect of the spawn, like a real one.
	starter.onStart = func() { health.setHealthy(true) }

	got, err := m.Ensure(context.Background())
	if err != nil {
		t.Fatalf("Ensure: %v", err)
	}
	if got != health.server.URL {
		t.Fatalf("URL = %q, want %q", got, health.server.URL)
	}
	if starter.callCount() != 1 {
		t.Fatalf("spawn calls = %d, want 1", starter.callCount())
	}
	starter.mu.Lock()
	args, dirs, envs := starter.argSets[0], starter.dirs[0], starter.envSets[0]
	binary := starter.binaries[0]
	starter.mu.Unlock()
	if want := []string{"serve", "--port", strconv.Itoa(health.port(t)), "--hostname", "127.0.0.1"}; fmt.Sprint(args) != fmt.Sprint(want) {
		t.Fatalf("args = %v, want %v", args, want)
	}
	if !strings.HasPrefix(dirs, filepath.Join(os.TempDir(), "")) && !strings.Contains(dirs, "opencode-daemon") {
		t.Fatalf("workspace dir = %q, want under DATA_DIR/opencode-daemon", dirs)
	}
	for _, want := range []string{
		"OPENCODE_DISABLE_AUTOUPDATE=true",
		"OPENCODE_DISABLE_LSP_DOWNLOAD=true",
		"OPENCODE_DISABLE_MODELS_FETCH=true",
	} {
		found := false
		for _, e := range envs {
			if e == want {
				found = true
			}
		}
		if !found {
			t.Fatalf("spawn env missing %q: %v", want, envs)
		}
	}
	if binary == "" {
		t.Fatalf("binary is empty")
	}
	st := m.Status()
	if !st.Running || !st.Managed || st.PID == 0 {
		t.Fatalf("status = %+v, want running managed with pid", st)
	}
	if st.Version != "1.2.3" {
		t.Fatalf("version = %q, want 1.2.3 from health", st.Version)
	}
}

func TestDaemonEnsureSingleflight(t *testing.T) {
	health := newFakeHealth(t)
	m, starter := newTestManager(t, health)
	starter.onStart = func() {
		health.setHealthy(true)
		time.Sleep(100 * time.Millisecond)
	}
	var wg sync.WaitGroup
	errs := make([]error, 2)
	for i := 0; i < 2; i++ {
		wg.Add(1)
		go func(i int) {
			defer wg.Done()
			_, errs[i] = m.Ensure(context.Background())
		}(i)
	}
	wg.Wait()
	for _, err := range errs {
		if err != nil {
			t.Fatalf("Ensure: %v", err)
		}
	}
	if starter.callCount() != 1 {
		t.Fatalf("spawn calls = %d, want 1 (concurrent Ensures share one spawn)", starter.callCount())
	}
}

func TestDaemonStopKillsSpawnedProcess(t *testing.T) {
	health := newFakeHealth(t)
	m, starter := newTestManager(t, health)
	starter.onStart = func() { health.setHealthy(true) }
	if _, err := m.Ensure(context.Background()); err != nil {
		t.Fatalf("Ensure: %v", err)
	}
	proc := starter.last
	m.Stop()
	if got := proc.signalsSeen(); len(got) != 1 || got[0] != "TERM" {
		t.Fatalf("signals = %v, want [TERM]", got)
	}
	if m.BaseURL() != "" {
		t.Fatalf("BaseURL = %q after Stop, want empty", m.BaseURL())
	}
	if m.IsEnabled() {
		t.Fatalf("Stop must clear the enable flag")
	}
}

func TestDaemonStopDetachesAdoptedServer(t *testing.T) {
	health := newFakeHealth(t)
	health.setHealthy(true)
	m, starter := newTestManager(t, health)
	if _, err := m.Ensure(context.Background()); err != nil {
		t.Fatalf("Ensure: %v", err)
	}
	m.Stop() // must not kill a server it did not spawn
	if starter.callCount() != 0 {
		t.Fatalf("spawn calls = %d, want 0", starter.callCount())
	}
	if m.BaseURL() != "" {
		t.Fatalf("BaseURL = %q after Stop, want empty", m.BaseURL())
	}
}

func TestDaemonRestartAfterDeath(t *testing.T) {
	health := newFakeHealth(t)
	m, starter := newTestManager(t, health)
	starter.onStart = func() { health.setHealthy(true) }
	if _, err := m.Ensure(context.Background()); err != nil {
		t.Fatalf("Ensure: %v", err)
	}
	first := starter.last
	first.kill() // the daemon crashes out from under the manager
	waitFor(t, "manager to notice the exit", func() bool { return m.BaseURL() == "" })

	// The port is dark again, so the next Ensure must spawn, not adopt.
	health.setHealthy(false)
	if _, err := m.Ensure(context.Background()); err != nil {
		t.Fatalf("Ensure after death: %v", err)
	}
	if starter.callCount() != 2 {
		t.Fatalf("spawn calls = %d, want 2 (respawn after death)", starter.callCount())
	}
	if m.BaseURL() == "" {
		t.Fatalf("BaseURL empty after respawn")
	}
}

func TestDaemonSpawnTimeoutKillsProcess(t *testing.T) {
	health := newFakeHealth(t) // stays unhealthy: the server never comes up
	m, starter := newTestManager(t, health)
	// Speed the test up: shrink the poll loop via a short context.
	ctx, cancel := context.WithTimeout(context.Background(), 300*time.Millisecond)
	defer cancel()
	if _, err := m.Ensure(ctx); err == nil {
		t.Fatalf("Ensure succeeded against a server that never becomes healthy")
	}
	if starter.callCount() != 1 {
		t.Fatalf("spawn calls = %d, want 1", starter.callCount())
	}
	if got := starter.last.signalsSeen(); len(got) == 0 {
		t.Fatalf("failed spawn left the process running (no TERM sent)")
	}
	if m.BaseURL() != "" {
		t.Fatalf("BaseURL = %q after failed spawn, want empty", m.BaseURL())
	}
}

func TestFindBinary(t *testing.T) {
	t.Run("OPENCODE_BIN wins when the file exists", func(t *testing.T) {
		dir := t.TempDir()
		bin := filepath.Join(dir, "opencode")
		if err := os.WriteFile(bin, []byte("#!/bin/sh\necho 1.2.3\n"), 0o755); err != nil {
			t.Fatalf("write fake binary: %v", err)
		}
		t.Setenv("OPENCODE_BIN", bin)
		got, err := FindBinary(nil)
		if err != nil || got != bin {
			t.Fatalf("FindBinary = %q, %v", got, err)
		}
	})
	t.Run("OPENCODE_BIN pointing nowhere is an error, not a silent fallback", func(t *testing.T) {
		t.Setenv("OPENCODE_BIN", filepath.Join(t.TempDir(), "missing-opencode"))
		if _, err := FindBinary(nil); err == nil {
			t.Fatalf("FindBinary succeeded with a missing OPENCODE_BIN")
		}
	})
	t.Run("PATH probe finds the binary", func(t *testing.T) {
		dir := t.TempDir()
		bin := filepath.Join(dir, "opencode")
		if err := os.WriteFile(bin, []byte("#!/bin/sh\n"), 0o755); err != nil {
			t.Fatalf("write fake binary: %v", err)
		}
		t.Setenv("PATH", dir+string(os.PathListSeparator)+os.Getenv("PATH"))
		got, err := FindBinary(nil)
		if err != nil || got != bin {
			t.Fatalf("FindBinary = %q, %v", got, err)
		}
	})
	t.Run("semver ranking prefers the highest version", func(t *testing.T) {
		versions := map[string]string{
			"/usr/local/bin/opencode": "1.0.0",
			"/usr/bin/opencode":       "2.3.1",
		}
		_ = versions
		if got := compareSemver(parseSemver("opencode version 1.10.2"), parseSemver("1.9.9")); got <= 0 {
			t.Fatalf("1.10.2 did not rank above 1.9.9")
		}
		if got := parseSemver("v2.3.1"); got != [3]int{2, 3, 1} {
			t.Fatalf("parseSemver(v2.3.1) = %v", got)
		}
		if got := parseSemver("garbage"); got != [3]int{0, 0, 0} {
			t.Fatalf("parseSemver(garbage) = %v, want zeros", got)
		}
	})
}

func TestDaemonPort(t *testing.T) {
	t.Setenv("OPENCODE_DAEMON_PORT", "9999")
	if got := DaemonPort(0); got != 9999 {
		t.Fatalf("DaemonPort(0) = %d, want 9999 from env", got)
	}
	if got := DaemonPort(8123); got != 8123 {
		t.Fatalf("DaemonPort(8123) = %d, want explicit 8123", got)
	}
	if got := DaemonPort(70000); got != 9999 {
		t.Fatalf("DaemonPort(70000) = %d, want env fallback for out-of-range", got)
	}
	t.Setenv("OPENCODE_DAEMON_PORT", "")
	if got := DaemonPort(0); got != DefaultPort {
		t.Fatalf("DaemonPort(0) = %d, want default %d", got, DefaultPort)
	}
}
