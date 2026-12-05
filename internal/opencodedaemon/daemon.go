// 9RouterX — this file is part of a port maintained by https://github.com/yanstd888/ — https://t.me/aiclub_id
// ZRouterX — fork of 9RouterX by yanstd888 (https://github.com/yanstd888/9routerx), maintained by zaiyin (https://github.com/zaiyin/zrouterx)
// Package opencodedaemon manages one long-lived `opencode serve` process
// (the serenhope singleton daemon) for the opencode-server lane. The lane
// itself stays keyless and works against any server URL; the daemon only
// fills the "no URL configured" slot with a server the gateway owns, so a
// dead or disabled daemon changes nothing for operators who run their own.
package opencodedaemon

import (
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"strconv"
	"strings"
	"sync"
	"syscall"
	"time"

	"zrouterx/proxy/internal/config"
)

// DefaultPort is the daemon port from the reference (OPENCODE_DAEMON_PORT,
// default 8772). It deliberately differs from the lane's 4096 default so a
// managed daemon never collides with a server the operator already runs.
const DefaultPort = 8772

// HealthTimeout bounds the /global/health probe, matching the reference's
// 800ms budget.
const HealthTimeout = 800 * time.Millisecond

// spawnPollInterval / spawnPollAttempts bound the post-spawn health wait
// (200ms x 25, ~5s) exactly like the reference.
const (
	spawnPollInterval = 200 * time.Millisecond
	spawnPollAttempts = 25
)

// watchdogInterval re-checks a managed-but-enabled daemon that died.
const watchdogInterval = 30 * time.Second

// stopGrace is how long Stop waits after SIGTERM before SIGKILL.
const stopGrace = 2 * time.Second

// Config is the persisted daemon configuration. Only this is stored in
// settings; the running state is in-memory and off across restarts unless
// Enabled was left on (boot re-starts it then).
type Config struct {
	Enabled bool `json:"enabled"`
	Port    int  `json:"port"`
}

// DaemonPort resolves the configured port: explicit config first, then the
// OPENCODE_DAEMON_PORT environment override, then the 8772 default.
func DaemonPort(cfgPort int) int {
	if cfgPort > 0 && cfgPort <= 65535 {
		return cfgPort
	}
	if v := strings.TrimSpace(os.Getenv("OPENCODE_DAEMON_PORT")); v != "" {
		if p, err := strconv.Atoi(v); err == nil && p > 0 && p <= 65535 {
			return p
		}
	}
	return DefaultPort
}

// DefaultConfig is the off-by-default configuration.
func DefaultConfig() Config {
	return Config{Enabled: false, Port: DaemonPort(0)}
}

// Normalized fills the port default and clamps it to the valid range.
func (c Config) Normalized() Config {
	c.Port = DaemonPort(c.Port)
	return c
}

// URL is the daemon's loopback base URL for the configured port.
func (c Config) URL() string {
	return fmt.Sprintf("http://127.0.0.1:%d", c.Port)
}

// Status is the daemon snapshot the dashboard renders.
type Status struct {
	Enabled       bool   `json:"enabled"`
	Running       bool   `json:"running"`
	Managed       bool   `json:"managed"` // false when an existing server was adopted, not spawned
	PID           int    `json:"pid"`
	Port          int    `json:"port"`
	URL           string `json:"url"`
	Binary        string `json:"binary"`
	Version       string `json:"version"`
	StartedAt     string `json:"startedAt,omitempty"`
	UptimeSeconds int64  `json:"uptimeSeconds"`
	LastError     string `json:"lastError,omitempty"`
}

// Process is one spawned daemon process. The interface exists so tests can
// drive the manager without a real opencode binary.
type Process interface {
	Pid() int
	Wait() error
	// Terminate stops the whole process group: SIGTERM, a short grace
	// period, then SIGKILL — the reference's terminateCliProcess.
	Terminate() error
}

// Starter spawns the daemon. The default starter runs
// `opencode serve --port <port> --hostname 127.0.0.1` in the workspace.
type Starter func(ctx context.Context, binary string, args []string, dir string, env []string) (Process, error)

// HealthChecker probes /global/health and reports the version it carries.
type HealthChecker func(ctx context.Context, url string) (healthy bool, version string)

// Manager owns the singleton daemon process.
type Manager struct {
	mu  sync.Mutex
	cfg Config

	proc      Process // non-nil only for a process this manager spawned
	procDone  chan struct{}
	adopted   bool // a healthy server already on the port was adopted, not spawned
	version   string
	startedAt time.Time
	lastErr   string
	starting  chan struct{} // closed when a spawn attempt finishes (singleflight)

	// Cached binary resolution (60s TTL, like the reference).
	lastBinary   string
	lastBinaryAt time.Time

	// Seams for tests. Defaults are the production implementations.
	Starter       Starter
	HealthCheck   HealthChecker
	BinaryVersion func(binary string) string
	FindBinary    func() (string, error)
	DataDir       func() string

	watchdogOnce sync.Once
	watchdogStop chan struct{}
}

// Default is the process-wide daemon manager.
var Default = NewManager()

// SetDefault swaps the process-wide manager and returns the previous one.
// Tests use it to point the dashboard at a manager whose starter and
// health check are fakes; callers must restore the previous manager.
func SetDefault(m *Manager) *Manager {
	prev := Default
	Default = m
	return prev
}

// NewManager builds a manager with the production starter and health check.
func NewManager() *Manager {
	return &Manager{
		cfg:           DefaultConfig(),
		Starter:       defaultStarter,
		HealthCheck:   defaultHealthCheck,
		BinaryVersion: defaultBinaryVersion,
		FindBinary:    func() (string, error) { return FindBinary(defaultBinaryVersion) },
		DataDir:       config.ResolveDataDir,
		watchdogStop:  make(chan struct{}),
	}
}

// UpdateConfig stores the operator's config without starting or stopping
// anything. The dashboard uses it to sync the manager before a start or
// restart that was requested with a new port.
func (m *Manager) UpdateConfig(cfg Config) {
	m.mu.Lock()
	m.cfg = cfg.Normalized()
	m.mu.Unlock()
}

// Configure stores the operator's config. Enabling starts the watchdog so
// a daemon that dies later is respawned; disabling stops a running daemon.
func (m *Manager) Configure(ctx context.Context, cfg Config) error {
	cfg = cfg.Normalized()
	m.mu.Lock()
	m.cfg = cfg
	enabled := cfg.Enabled
	m.mu.Unlock()
	if !enabled {
		m.Stop()
		return nil
	}
	m.startWatchdog()
	_, err := m.Ensure(ctx)
	return err
}

// IsEnabled reports the persisted enable flag.
func (m *Manager) IsEnabled() bool {
	m.mu.Lock()
	defer m.mu.Unlock()
	return m.cfg.Enabled
}

// Port reports the configured port.
func (m *Manager) Port() int {
	m.mu.Lock()
	defer m.mu.Unlock()
	return m.cfg.Port
}

// ConfigSnapshot returns the stored config.
func (m *Manager) ConfigSnapshot() Config {
	m.mu.Lock()
	defer m.mu.Unlock()
	return m.cfg.Normalized()
}

// Status snapshots the daemon for the dashboard. It never dials the
// server: liveness of a spawned process comes from its Wait goroutine,
// liveness of an adopted server from the watchdog's re-check.
func (m *Manager) Status() Status {
	m.mu.Lock()
	defer m.mu.Unlock()
	return m.statusLocked()
}

func (m *Manager) statusLocked() Status {
	st := Status{
		Enabled: m.cfg.Enabled,
		Port:    m.cfg.Port,
		URL:     m.cfg.URL(),
		Binary:  m.lastBinary,
		Version: m.version,
	}
	if m.proc != nil {
		st.Running = true
		st.Managed = true
		st.PID = m.proc.Pid()
	} else if m.adopted {
		st.Running = true
		st.Managed = false
	}
	if st.Running && !m.startedAt.IsZero() {
		st.StartedAt = m.startedAt.UTC().Format(time.RFC3339)
		st.UptimeSeconds = int64(time.Since(m.startedAt).Seconds())
	}
	st.LastError = m.lastErr
	return st
}

// BaseURL returns the daemon URL when the daemon is up, or "" when it is
// not. The executor calls this on the hot path, so it must stay cheap: no
// HTTP, only the tracked process / adoption state.
func (m *Manager) BaseURL() string {
	m.mu.Lock()
	defer m.mu.Unlock()
	if m.proc == nil && !m.adopted {
		return ""
	}
	return m.cfg.URL()
}

// Ensure makes the daemon reachable: a healthy server already on the port
// is adopted as-is (whoever runs it), an in-flight spawn is joined, and
// otherwise a fresh `opencode serve` is spawned. It returns the base URL
// on success.
func (m *Manager) Ensure(ctx context.Context) (string, error) {
	if ctx == nil {
		ctx = context.Background()
	}
	if u := m.BaseURL(); u != "" {
		// An adopted server may have died since adoption; re-probe it
		// before trusting the cached state, then fall through to spawn.
		m.mu.Lock()
		adopted := m.adopted
		m.mu.Unlock()
		if !adopted {
			return u, nil
		}
		if healthy, version := m.checkHealth(ctx, u); healthy {
			m.mu.Lock()
			m.version = version
			m.mu.Unlock()
			return u, nil
		}
		m.mu.Lock()
		m.adopted = false
		m.lastErr = "adopted OpenCode server stopped answering health checks"
		m.mu.Unlock()
	}

	m.mu.Lock()
	if m.starting != nil {
		wait := m.starting
		m.mu.Unlock()
		select {
		case <-wait:
		case <-ctx.Done():
			return "", fmt.Errorf("opencode daemon: start wait cancelled: %w", ctx.Err())
		}
		if u := m.BaseURL(); u != "" {
			return u, nil
		}
		return "", fmt.Errorf("opencode daemon: %s", m.lastError())
	}
	done := make(chan struct{})
	m.starting = done
	m.mu.Unlock()

	url, err := m.spawn(ctx)
	m.mu.Lock()
	close(done)
	m.starting = nil
	if err != nil {
		m.lastErr = err.Error()
	}
	m.mu.Unlock()
	if err != nil {
		return "", err
	}
	return url, nil
}

func (m *Manager) lastError() string {
	m.mu.Lock()
	defer m.mu.Unlock()
	return m.lastErr
}

// spawn finds the binary, prepares the workspace, starts the process and
// waits for health. It runs under the Ensure singleflight.
func (m *Manager) spawn(ctx context.Context) (string, error) {
	cfg := m.ConfigSnapshot()
	url := cfg.URL()

	// A server may have come up between the first probe and the spawn:
	// adopt it instead of starting a second one on the same port.
	if healthy, version := m.checkHealth(ctx, url); healthy {
		m.mu.Lock()
		m.adopted = true
		m.version = version
		m.startedAt = time.Now()
		m.mu.Unlock()
		return url, nil
	}

	binary, err := m.findBinary()
	if err != nil {
		return "", err
	}
	workspace, err := m.prepareWorkspace()
	if err != nil {
		return "", fmt.Errorf("opencode daemon: prepare workspace: %w", err)
	}
	env := append(os.Environ(),
		"OPENCODE_DISABLE_AUTOUPDATE=true",
		"OPENCODE_DISABLE_LSP_DOWNLOAD=true",
		"OPENCODE_DISABLE_MODELS_FETCH=true",
	)
	proc, err := m.Starter(ctx, binary, []string{"serve", "--port", strconv.Itoa(cfg.Port), "--hostname", "127.0.0.1"}, workspace, env)
	if err != nil {
		return "", fmt.Errorf("opencode daemon: spawn %s: %w", binary, err)
	}
	done := make(chan struct{})
	m.mu.Lock()
	m.proc = proc
	m.procDone = done
	m.adopted = false
	m.version = m.BinaryVersion(binary)
	m.startedAt = time.Now()
	m.lastErr = ""
	m.mu.Unlock()
	go func() {
		_ = proc.Wait()
		close(done)
		m.mu.Lock()
		if m.proc == proc {
			m.proc = nil
			m.procDone = nil
			m.lastErr = "OpenCode daemon process exited"
		}
		m.mu.Unlock()
	}()

	for i := 0; i < spawnPollAttempts; i++ {
		select {
		case <-done:
			return "", m.failSpawn(proc, fmt.Errorf("opencode daemon: process exited during startup"))
		case <-ctx.Done():
			return "", m.failSpawn(proc, fmt.Errorf("opencode daemon: startup wait cancelled: %w", ctx.Err()))
		case <-time.After(spawnPollInterval):
		}
		if healthy, version := m.checkHealth(ctx, url); healthy {
			m.mu.Lock()
			m.version = version
			m.mu.Unlock()
			return url, nil
		}
	}
	if healthy, version := m.checkHealth(ctx, url); healthy {
		m.mu.Lock()
		m.version = version
		m.mu.Unlock()
		return url, nil
	}
	return "", m.failSpawn(proc, fmt.Errorf("opencode daemon: server did not become healthy on %s", url))
}

// failSpawn terminates a spawned process that never became usable and
// clears the tracked state, so a failed start never leaves a stray
// `opencode serve` behind.
func (m *Manager) failSpawn(proc Process, err error) error {
	_ = proc.Terminate()
	m.mu.Lock()
	if m.proc == proc {
		m.proc = nil
		m.procDone = nil
	}
	m.mu.Unlock()
	return err
}

// Start enables the daemon and ensures it is running.
func (m *Manager) Start(ctx context.Context) (string, error) {
	m.mu.Lock()
	m.cfg.Enabled = true
	m.mu.Unlock()
	m.startWatchdog()
	return m.Ensure(ctx)
}

// Stop terminates a daemon this manager spawned (SIGTERM, grace, SIGKILL
// over the process group) and detaches from an adopted server without
// killing a process it does not own. It also clears the enable flag, so a
// stopped daemon stays stopped across restarts until started again.
func (m *Manager) Stop() {
	m.mu.Lock()
	m.cfg.Enabled = false
	proc := m.proc
	done := m.procDone
	m.proc = nil
	m.procDone = nil
	m.adopted = false
	m.lastErr = ""
	m.mu.Unlock()
	if proc == nil {
		return
	}
	_ = proc.Terminate()
	if done != nil {
		select {
		case <-done:
		case <-time.After(stopGrace + time.Second):
		}
	}
}

// Restart stops the daemon (without clearing the enable flag) and starts
// it again.
func (m *Manager) Restart(ctx context.Context) (string, error) {
	m.stopProcessOnly()
	return m.Ensure(ctx)
}

func (m *Manager) stopProcessOnly() {
	m.mu.Lock()
	proc := m.proc
	done := m.procDone
	m.proc = nil
	m.procDone = nil
	m.adopted = false
	m.mu.Unlock()
	if proc == nil {
		return
	}
	_ = proc.Terminate()
	if done != nil {
		select {
		case <-done:
		case <-time.After(stopGrace + time.Second):
		}
	}
}

// Shutdown stops the daemon and the watchdog. Called from the gateway's
// OnStop hook; the process exit path also terminates the daemon via the
// same Stop, so a gateway restart never leaves a stray `opencode serve`.
func (m *Manager) Shutdown() {
	m.Stop()
	select {
	case <-m.watchdogStop:
	default:
		close(m.watchdogStop)
	}
}

func (m *Manager) startWatchdog() {
	m.watchdogOnce.Do(func() {
		go m.watchdogLoop()
	})
}

func (m *Manager) watchdogLoop() {
	ticker := time.NewTicker(watchdogInterval)
	defer ticker.Stop()
	for {
		select {
		case <-m.watchdogStop:
			return
		case <-ticker.C:
		}
		if !m.IsEnabled() {
			continue
		}
		if m.BaseURL() != "" {
			// Re-validate an adopted server; a dead adoption must not
			// mask itself as running until the next request.
			m.mu.Lock()
			adopted := m.adopted
			m.mu.Unlock()
			if !adopted {
				continue
			}
		}
		ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
		_, _ = m.Ensure(ctx)
		cancel()
	}
}

func (m *Manager) checkHealth(ctx context.Context, url string) (bool, string) {
	check := m.HealthCheck
	if check == nil {
		check = defaultHealthCheck
	}
	return check(ctx, url)
}

// prepareWorkspace creates the isolated workspace under DATA_DIR and
// best-effort initialises a git repo in it, like the reference (the CLI
// expects a project directory). A missing git binary never fails the
// spawn.
func (m *Manager) prepareWorkspace() (string, error) {
	dir := filepath.Join(m.DataDir(), "opencode-daemon")
	if err := os.MkdirAll(dir, 0o755); err != nil {
		return "", err
	}
	if _, err := os.Stat(filepath.Join(dir, ".git")); os.IsNotExist(err) {
		ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
		defer cancel()
		cmd := exec.CommandContext(ctx, "git", "init", "-q")
		cmd.Dir = dir
		_ = cmd.Run()
	}
	return dir, nil
}

// --- binary discovery ---

func (m *Manager) findBinary() (string, error) {
	m.mu.Lock()
	cached, at := m.lastBinary, m.lastBinaryAt
	m.mu.Unlock()
	if cached != "" && time.Since(at) < time.Minute {
		if _, err := os.Stat(cached); err == nil {
			return cached, nil
		}
	}
	resolve := m.FindBinary
	if resolve == nil {
		resolve = func() (string, error) { return FindBinary(m.BinaryVersion) }
	}
	binary, err := resolve()
	if err != nil {
		return "", err
	}
	m.mu.Lock()
	m.lastBinary = binary
	m.lastBinaryAt = time.Now()
	m.mu.Unlock()
	return binary, nil
}

// FindBinary resolves the opencode binary: OPENCODE_BIN first, then PATH,
// then the well-known install locations, ranked by semver (highest wins).
// versionFn may be nil, in which case no version ranking is applied.
func FindBinary(versionFn func(string) string) (string, error) {
	if v := strings.TrimSpace(os.Getenv("OPENCODE_BIN")); v != "" {
		if _, err := os.Stat(v); err == nil {
			return v, nil
		}
		return "", fmt.Errorf("opencode daemon: OPENCODE_BIN %q not found", v)
	}
	candidates := candidateBinaries()
	if p, err := exec.LookPath("opencode"); err == nil && p != "" {
		candidates = append([]string{p}, candidates...)
	}
	var found []string
	seen := map[string]bool{}
	for _, c := range candidates {
		if seen[c] || c == "" {
			continue
		}
		seen[c] = true
		if info, err := os.Stat(c); err == nil && !info.IsDir() {
			found = append(found, c)
		}
	}
	if len(found) == 0 {
		return "", fmt.Errorf("opencode daemon: no opencode binary found (set OPENCODE_BIN or install the OpenCode CLI)")
	}
	if versionFn == nil || len(found) == 1 {
		return found[0], nil
	}
	best, bestVer := found[0], parseSemver(versionFn(found[0]))
	for _, c := range found[1:] {
		if v := parseSemver(versionFn(c)); compareSemver(v, bestVer) > 0 {
			best, bestVer = c, v
		}
	}
	return best, nil
}

func candidateBinaries() []string {
	home, _ := os.UserHomeDir()
	paths := []string{
		"/usr/local/bin/opencode",
		"/usr/bin/opencode",
		"/opt/homebrew/bin/opencode",
		"/usr/local/lib/node_modules/@opencode/cli/bin/opencode",
		"/usr/lib/node_modules/@opencode/cli/bin/opencode",
	}
	if home != "" {
		paths = append(paths,
			filepath.Join(home, ".local", "bin", "opencode"),
			filepath.Join(home, ".bun", "bin", "opencode"),
			filepath.Join(home, ".bun", "install", "global", "node_modules", "@opencode", "cli", "bin", "opencode"),
			filepath.Join(home, ".npm-global", "bin", "opencode"),
			filepath.Join(home, ".pnpm", "bin", "opencode"),
			filepath.Join(home, ".yarn", "bin", "opencode"),
			filepath.Join(home, ".volta", "bin", "opencode"),
			filepath.Join(home, ".asdf", "shims", "opencode"),
			filepath.Join(home, ".local", "share", "fnm", "current", "bin", "opencode"),
		)
		if runtime.GOOS == "windows" {
			paths = append(paths,
				filepath.Join(home, ".bun", "bin", "opencode.exe"),
				filepath.Join(home, "AppData", "Roaming", "npm", "opencode.cmd"),
				filepath.Join(home, "AppData", "Local", "Programs", "opencode", "opencode.exe"),
			)
		}
	}
	return paths
}

// parseSemver extracts the first x.y[.z] triple; unparseable input is 0.0.0.
func parseSemver(v string) [3]int {
	var out [3]int
	rest := v
	for i := 0; i < 3; i++ {
		for len(rest) > 0 && (rest[0] < '0' || rest[0] > '9') {
			rest = rest[1:]
		}
		if rest == "" {
			return out
		}
		j := 0
		for j < len(rest) && rest[j] >= '0' && rest[j] <= '9' {
			j++
		}
		n, _ := strconv.Atoi(rest[:j])
		out[i] = n
		rest = rest[j:]
	}
	return out
}

func compareSemver(a, b [3]int) int {
	for i := 0; i < 3; i++ {
		if a[i] != b[i] {
			if a[i] < b[i] {
				return -1
			}
			return 1
		}
	}
	return 0
}

// --- default starter / health check / version probe ---

func defaultStarter(_ context.Context, binary string, args []string, dir string, env []string) (Process, error) {
	cmd := exec.Command(binary, args...)
	cmd.Dir = dir
	cmd.Env = env
	cmd.Stdout = io.Discard
	cmd.Stderr = io.Discard
	// Own process group, so Terminate can signal the whole tree the CLI
	// spawns (language servers, child tools) rather than only the parent.
	cmd.SysProcAttr = &syscall.SysProcAttr{Setpgid: true}
	if err := cmd.Start(); err != nil {
		return nil, err
	}
	// One Wait ever: the goroutine below owns it, and Wait()/Terminate()
	// only observe its result. Calling cmd.Wait() twice is an error in
	// os/exec, so neither the manager's exit watcher nor Terminate may
	// call it themselves.
	p := &cmdProcess{cmd: cmd, done: make(chan struct{})}
	go func() {
		p.err = cmd.Wait()
		close(p.done)
	}()
	return p, nil
}

type cmdProcess struct {
	cmd  *exec.Cmd
	done chan struct{}
	err  error
}

func (p *cmdProcess) Pid() int { return p.cmd.Process.Pid }

// Wait blocks until the process exits and reports its exit error.
func (p *cmdProcess) Wait() error {
	<-p.done
	return p.err
}

// Terminate signals the process group: SIGTERM, a grace period for the
// server to drain, then SIGKILL. Matches the reference's
// terminateCliProcess (which also kills the group first).
func (p *cmdProcess) Terminate() error {
	pid := p.cmd.Process.Pid
	_ = syscall.Kill(-pid, syscall.SIGTERM)
	select {
	case <-p.done:
		return nil
	case <-time.After(stopGrace):
	}
	_ = syscall.Kill(-pid, syscall.SIGKILL)
	select {
	case <-p.done:
		return nil
	case <-time.After(2 * time.Second):
	}
	return fmt.Errorf("opencode daemon: process %d did not exit after SIGKILL", pid)
}

var daemonHTTPClient = &http.Client{Timeout: HealthTimeout}

func defaultHealthCheck(ctx context.Context, url string) (bool, string) {
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, strings.TrimRight(url, "/")+"/global/health", nil)
	if err != nil {
		return false, ""
	}
	resp, err := daemonHTTPClient.Do(req)
	if err != nil {
		return false, ""
	}
	defer func() { _ = resp.Body.Close() }()
	if resp.StatusCode != http.StatusOK {
		return false, ""
	}
	body, _ := io.ReadAll(io.LimitReader(resp.Body, 1<<20))
	var health struct {
		Healthy bool   `json:"healthy"`
		Version string `json:"version"`
	}
	if json.Unmarshal(body, &health) != nil {
		return false, ""
	}
	return health.Healthy, health.Version
}

func defaultBinaryVersion(binary string) string {
	ctx, cancel := context.WithTimeout(context.Background(), 2*time.Second)
	defer cancel()
	cmd := exec.CommandContext(ctx, binary, "--version")
	out, err := cmd.Output()
	if err != nil {
		return ""
	}
	return strings.TrimSpace(string(out))
}
