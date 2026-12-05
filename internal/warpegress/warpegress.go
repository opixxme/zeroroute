// 9RouterX — source port and modifications by https://github.com/yanstd888/ — https://t.me/aiclub_id
// ZRouterX — fork of 9RouterX by yanstd888 (https://github.com/yanstd888/9routerx), maintained by zaiyin (https://github.com/zaiyin/zrouterx)
package warpegress

// Scoped WARP egress for the OpenCode free lane only — port of the VansRouter
// fork's open-sse/services/warpEgress.js.
//
// WARP runs in a local Docker container that exposes an HTTP proxy on
// loopback. The host route never changes: only OpenCode free connections point
// at this URL, so every other provider keeps leaving from the server address.
// Rotating recreates the container, which registers a new WARP identity (the
// assigned egress address can repeat).
//
// This is an experiment, and the UI says so honestly: VansRouter reports
// OpenCode still answered 429 from every WARP address it tried, so a rotation
// is not a promise the gate opens — it is one more egress to try before the
// client is told to wait.
//
// The manager never dials Docker or the network directly: every external call
// goes through the injected Runner (docker) or RoundTripper (probe), so unit
// tests run offline with fakes. Rotation is fail-closed: a container that
// never probes healthy reports ok=false instead of handing out a dead proxy.

import (
	"bufio"
	"context"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"os"
	"os/exec"
	"strconv"
	"strings"
	"sync"
	"time"
)

// Defaults mirror the VansRouter reference (WARP_EGRESS_* env names kept so
// an operator moving from that fork keeps their deployment).
const (
	DefaultContainer = "warp-socks"
	DefaultPort      = 9091
	DefaultImage     = "ghcr.io/mon-ius/docker-warp-socks:latest"
	DefaultTraceURL  = "https://cloudflare.com/cdn-cgi/trace"

	// DefaultMinRotateInterval is the cooldown between recreations.
	// Re-registering on every fast retry would hammer the WARP API; reuse the
	// address that was just issued and make the client wait out the window.
	DefaultMinRotateInterval = 60 * time.Second
	// DefaultRotateWait bounds the readiness poll. Readiness ranges from ~3s
	// (clean registration) to ~24s when Cloudflare throttles repeated
	// registrations; the budget only affects the error path.
	DefaultRotateWait = 45 * time.Second
	// DefaultProbeTimeout bounds one probe of the trace endpoint.
	DefaultProbeTimeout = 4 * time.Second
	// ProbeInterval is the pause between readiness probes during a rotation.
	ProbeInterval = time.Second
)

// Env names, kept identical to the VansRouter reference.
const (
	EnvContainer         = "WARP_EGRESS_CONTAINER"
	EnvPort              = "WARP_EGRESS_PORT"
	EnvImage             = "WARP_EGRESS_IMAGE"
	EnvMinRotateInterval = "WARP_EGRESS_MIN_ROTATE_INTERVAL_MS"
)

// Config describes one WARP container. Zero values mean the defaults.
type Config struct {
	Container         string
	Port              int
	Image             string
	TraceURL          string
	MinRotateInterval time.Duration
	RotateWait        time.Duration
	ProbeTimeout      time.Duration
}

// ConfigFromEnv reads the WARP_EGRESS_* overrides. Anything unparseable
// falls back to the default rather than failing the boot: a bad env value
// must not take the whole gateway down.
func ConfigFromEnv() Config {
	cfg := Config{
		Container:         DefaultContainer,
		Port:              DefaultPort,
		Image:             DefaultImage,
		TraceURL:          DefaultTraceURL,
		MinRotateInterval: DefaultMinRotateInterval,
		RotateWait:        DefaultRotateWait,
		ProbeTimeout:      DefaultProbeTimeout,
	}
	if v := strings.TrimSpace(os.Getenv(EnvContainer)); v != "" {
		cfg.Container = v
	}
	if v := strings.TrimSpace(os.Getenv(EnvPort)); v != "" {
		if p, err := strconv.Atoi(v); err == nil && p > 0 && p <= 65535 {
			cfg.Port = p
		}
	}
	if v := strings.TrimSpace(os.Getenv(EnvImage)); v != "" {
		cfg.Image = v
	}
	if v := strings.TrimSpace(os.Getenv(EnvMinRotateInterval)); v != "" {
		if ms, err := strconv.Atoi(v); err == nil && ms > 0 {
			cfg.MinRotateInterval = time.Duration(ms) * time.Millisecond
		}
	}
	return cfg
}

// URL returns the loopback proxy URL the container exposes.
func (c Config) URL() string {
	port := c.Port
	if port <= 0 {
		port = DefaultPort
	}
	return fmt.Sprintf("http://127.0.0.1:%d", port)
}

func (c Config) container() string {
	if strings.TrimSpace(c.Container) == "" {
		return DefaultContainer
	}
	return c.Container
}

func (c Config) image() string {
	if strings.TrimSpace(c.Image) == "" {
		return DefaultImage
	}
	return c.Image
}

func (c Config) traceURL() string {
	if strings.TrimSpace(c.TraceURL) == "" {
		return DefaultTraceURL
	}
	return c.TraceURL
}

func (c Config) minRotateInterval() time.Duration {
	if c.MinRotateInterval <= 0 {
		return DefaultMinRotateInterval
	}
	return c.MinRotateInterval
}

func (c Config) rotateWait() time.Duration {
	if c.RotateWait <= 0 {
		return DefaultRotateWait
	}
	return c.RotateWait
}

func (c Config) probeTimeout() time.Duration {
	if c.ProbeTimeout <= 0 {
		return DefaultProbeTimeout
	}
	return c.ProbeTimeout
}

// Runner runs one external command and returns its stdout. It is the only
// seam the manager needs to reach Docker, so tests substitute a fake.
type Runner interface {
	Run(ctx context.Context, name string, args ...string) (string, error)
}

// ExecRunner is the production Runner: os/exec with the caller's context
// (which carries the per-command timeout), stdout captured, stderr folded
// into the error so a failed docker call still says why.
type ExecRunner struct{}

func (ExecRunner) Run(ctx context.Context, name string, args ...string) (string, error) {
	cmd := exec.CommandContext(ctx, name, args...)
	var stdout, stderr strings.Builder
	cmd.Stdout = &stdout
	cmd.Stderr = &stderr
	if err := cmd.Run(); err != nil {
		if trimmed := strings.TrimSpace(stderr.String()); trimmed != "" {
			return stdout.String(), fmt.Errorf("%s %s: %w: %s", name, strings.Join(args, " "), err, trimmed)
		}
		return stdout.String(), fmt.Errorf("%s %s: %w", name, strings.Join(args, " "), err)
	}
	return stdout.String(), nil
}

// ProbeResult is the verdict of one trace probe.
type ProbeResult struct {
	OK bool   `json:"ok"`
	IP string `json:"ip,omitempty"`
}

// ParseProbe reads a cloudflare.com/cdn-cgi/trace body: ok only when the
// trace says warp=on AND carries an ip= line.
func ParseProbe(body string) ProbeResult {
	var res ProbeResult
	sc := bufio.NewScanner(strings.NewReader(body))
	for sc.Scan() {
		line := strings.TrimSpace(sc.Text())
		if strings.HasPrefix(line, "ip=") {
			res.IP = strings.TrimSpace(strings.TrimPrefix(line, "ip="))
		}
		if line == "warp=on" {
			res.OK = true
		}
	}
	if res.IP == "" {
		res.OK = false
	}
	return res
}

// RotateResult is the outcome of one Rotate call.
type RotateResult struct {
	OK           bool          `json:"ok"`
	IP           string        `json:"ip,omitempty"`
	Reused       bool          `json:"reused"`
	RetryAfter   time.Duration `json:"retryAfter,omitempty"`
	RetryAfterMs int64         `json:"retryAfterMs,omitempty"`
}

// Status is the operator-facing snapshot for the dashboard.
type Status struct {
	Running             bool          `json:"running"`
	IP                  string        `json:"ip,omitempty"`
	URL                 string        `json:"url"`
	Container           string        `json:"container"`
	LastRotation        time.Time     `json:"lastRotation,omitempty"`
	CooldownRemaining   time.Duration `json:"cooldownRemaining,omitempty"`
	CooldownRemainingMs int64         `json:"cooldownRemainingMs,omitempty"`
	DockerAvailable     bool          `json:"dockerAvailable"`
}

// Manager owns one WARP container: its identity, its cooldown, and the
// serialisation of rotations. Use Default for the process-wide manager;
// NewManager exists so tests can run in isolation.
type Manager struct {
	cfg       Config
	runner    Runner
	transport http.RoundTripper // nil: built from cfg on first probe

	mu             sync.Mutex
	inflight       *rotateCall
	lastRotationAt time.Time
	lastIP         string
}

type rotateCall struct {
	done   chan struct{}
	result RotateResult
	err    error
}

// Default is the process-wide manager, driven by the WARP_EGRESS_* env.
var Default = NewManager(ConfigFromEnv(), ExecRunner{})

// NewManager returns a manager for cfg that reaches Docker through runner.
// A nil runner means ExecRunner; a nil RoundTripper (see WithTransport)
// means the probe builds a proxy transport from cfg.
func NewManager(cfg Config, runner Runner) *Manager {
	if runner == nil {
		runner = ExecRunner{}
	}
	return &Manager{cfg: cfg, runner: runner}
}

// WithTransport overrides the probe transport (tests substitute a fake
// RoundTripper that answers the trace body without a network). It returns
// the manager so a test can chain it onto NewManager.
func (m *Manager) WithTransport(rt http.RoundTripper) *Manager {
	m.transport = rt
	return m
}

// SetDefault swaps the process-wide manager (tests only).
func SetDefault(m *Manager) {
	if m == nil {
		m = NewManager(ConfigFromEnv(), ExecRunner{})
	}
	Default = m
}

// URL returns the loopback proxy URL this manager's container exposes.
func (m *Manager) URL() string { return m.cfg.URL() }

// Config returns the manager's effective config.
func (m *Manager) Config() Config { return m.cfg }

// ContainerRunning reports whether the docker container is up. Any docker
// error (docker missing, container absent) is false, not an error: a
// missing container is a state, and the caller decides what it means.
func (m *Manager) ContainerRunning(ctx context.Context) bool {
	ctx, cancel := context.WithTimeout(ctx, 5*time.Second)
	defer cancel()
	out, err := m.runner.Run(ctx, "docker", "inspect", "-f", "{{.State.Running}}", m.cfg.container())
	if err != nil {
		return false
	}
	return strings.TrimSpace(out) == "true"
}

// DockerAvailable reports whether the docker CLI answers at all.
func (m *Manager) DockerAvailable(ctx context.Context) bool {
	ctx, cancel := context.WithTimeout(ctx, 5*time.Second)
	defer cancel()
	_, err := m.runner.Run(ctx, "docker", "version", "--format", "{{.Server.Version}}")
	return err == nil
}

// Probe asks the trace endpoint through the WARP proxy: ok only when the
// trace says warp=on and carries an ip=. A transport or HTTP failure is an
// error, not a silent not-ok, so the caller can tell "proxy down" apart
// from "proxy up but not WARP".
func (m *Manager) Probe(ctx context.Context) (ProbeResult, error) {
	proxyURL, err := url.Parse(m.cfg.URL())
	if err != nil {
		return ProbeResult{}, fmt.Errorf("warpegress: parse proxy url: %w", err)
	}
	transport := m.transport
	if transport == nil {
		transport = &http.Transport{Proxy: http.ProxyURL(proxyURL)}
	}
	client := &http.Client{Transport: transport, Timeout: m.cfg.probeTimeout()}
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, m.cfg.traceURL(), nil)
	if err != nil {
		return ProbeResult{}, fmt.Errorf("warpegress: build probe request: %w", err)
	}
	resp, err := client.Do(req)
	if err != nil {
		return ProbeResult{}, fmt.Errorf("warpegress: probe %s via %s: %w", m.cfg.traceURL(), m.cfg.URL(), err)
	}
	defer resp.Body.Close()
	body, err := io.ReadAll(io.LimitReader(resp.Body, 64*1024))
	if err != nil {
		return ProbeResult{}, fmt.Errorf("warpegress: read probe body: %w", err)
	}
	if resp.StatusCode != http.StatusOK {
		return ProbeResult{}, fmt.Errorf("warpegress: probe answered %d", resp.StatusCode)
	}
	return ParseProbe(string(body)), nil
}

// Rotate replaces the local WARP egress and waits until it carries traffic.
//
//   - When the last rotation is still inside its cooldown AND the container
//     is still running, the previous address is reused: the caller gets
//     Reused=true plus the remaining wait, and no docker call is made.
//     A deleted container must not be masked by the cooldown, so the cached
//     address is only reusable while the process that carries it is alive.
//   - Concurrent callers share one rotation: the second waits for the first
//     and receives its result.
//   - The recreate is docker rm -f + docker run with NET_ADMIN and
//     /dev/net/tun on the loopback port mapping, then a probe poll every
//     second until RotateWait. A probe that never turns ok reports ok=false.
func (m *Manager) Rotate(ctx context.Context) (RotateResult, error) {
	// Fast path: a rotation already in flight — wait for it instead of
	// fighting over the container name.
	m.mu.Lock()
	if m.inflight != nil {
		call := m.inflight
		m.mu.Unlock()
		select {
		case <-ctx.Done():
			return RotateResult{}, fmt.Errorf("warpegress: rotate wait cancelled: %w", ctx.Err())
		case <-call.done:
			return call.result, call.err
		}
	}
	// Cooldown reuse, checked before claiming the rotation slot.
	if !m.lastRotationAt.IsZero() {
		remaining := m.cfg.minRotateInterval() - time.Since(m.lastRotationAt)
		if remaining > 0 && m.ContainerRunning(ctx) {
			ip := m.lastIP
			m.mu.Unlock()
			return RotateResult{OK: true, IP: ip, Reused: true, RetryAfter: remaining, RetryAfterMs: remaining.Milliseconds()}, nil
		}
	}
	call := &rotateCall{done: make(chan struct{})}
	m.inflight = call
	m.mu.Unlock()

	go m.runRotation(ctx, call)
	select {
	case <-ctx.Done():
		// The rotation keeps running in the background (abandoning it
		// mid-recreate would leave a half-registered container and the
		// in-flight slot dangling); the caller just stops waiting for it.
		return RotateResult{}, fmt.Errorf("warpegress: rotate wait cancelled: %w", ctx.Err())
	case <-call.done:
		return call.result, call.err
	}
}

func (m *Manager) runRotation(ctx context.Context, call *rotateCall) {
	defer func() {
		m.mu.Lock()
		m.inflight = nil
		m.mu.Unlock()
		close(call.done)
	}()
	result, err := m.doRotate(ctx)
	call.result, call.err = result, err
}

func (m *Manager) doRotate(ctx context.Context) (RotateResult, error) {
	container := m.cfg.container()
	rmCtx, rmCancel := context.WithTimeout(ctx, 30*time.Second)
	defer rmCancel()
	// A missing container is fine: rm -f fails and the error is ignored,
	// exactly like the reference.
	_, _ = m.runner.Run(rmCtx, "docker", "rm", "-f", container)

	runCtx, runCancel := context.WithTimeout(ctx, 30*time.Second)
	defer runCancel()
	_, err := m.runner.Run(runCtx, "docker", "run", "-d",
		"--name", container, "--restart=always",
		"--cap-add", "NET_ADMIN", "--device", "/dev/net/tun",
		"-p", fmt.Sprintf("127.0.0.1:%d:9091", m.cfg.Port),
		m.cfg.image(),
	)
	if err != nil {
		return RotateResult{}, fmt.Errorf("warpegress: docker run %s: %w", container, err)
	}

	deadline := time.Now().Add(m.cfg.rotateWait())
	for time.Now().Before(deadline) {
		select {
		case <-ctx.Done():
			return RotateResult{}, fmt.Errorf("warpegress: rotate wait cancelled: %w", ctx.Err())
		case <-time.After(ProbeInterval):
		}
		status, err := m.Probe(ctx)
		if err == nil && status.OK {
			m.mu.Lock()
			m.lastRotationAt = time.Now()
			m.lastIP = status.IP
			m.mu.Unlock()
			return RotateResult{OK: true, IP: status.IP}, nil
		}
	}
	return RotateResult{OK: false}, nil
}

// Status snapshots the container for the dashboard. It probes once when
// the container runs but no rotation IP is cached, so a container started
// outside this process still shows its address.
func (m *Manager) Status(ctx context.Context) Status {
	st := Status{
		URL:       m.cfg.URL(),
		Container: m.cfg.container(),
	}
	st.DockerAvailable = m.DockerAvailable(ctx)
	st.Running = m.ContainerRunning(ctx)
	m.mu.Lock()
	st.LastRotation = m.lastRotationAt
	st.IP = m.lastIP
	if !m.lastRotationAt.IsZero() {
		if remaining := m.cfg.minRotateInterval() - time.Since(m.lastRotationAt); remaining > 0 {
			st.CooldownRemaining = remaining
			st.CooldownRemainingMs = remaining.Milliseconds()
		}
	}
	m.mu.Unlock()
	if st.Running && st.IP == "" {
		if probe, err := m.Probe(ctx); err == nil && probe.IP != "" {
			st.IP = probe.IP
		}
	}
	return st
}

// CooldownRemaining reports how long the current rotation must be reused
// before another recreate is allowed; zero means a rotate may proceed.
func (m *Manager) CooldownRemaining() time.Duration {
	m.mu.Lock()
	defer m.mu.Unlock()
	if m.lastRotationAt.IsZero() {
		return 0
	}
	if remaining := m.cfg.minRotateInterval() - time.Since(m.lastRotationAt); remaining > 0 {
		return remaining
	}
	return 0
}
