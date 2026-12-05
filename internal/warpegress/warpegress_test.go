// 9RouterX — source port and modifications by https://github.com/yanstd888/ — https://t.me/aiclub_id
// ZRouterX — fork of 9RouterX by yanstd888 (https://github.com/yanstd888/9routerx), maintained by zaiyin (https://github.com/zaiyin/zrouterx)
package warpegress

import (
	"context"
	"fmt"
	"io"
	"net/http"
	"strings"
	"sync"
	"testing"
	"time"
)

// fakeRunner records docker calls and answers them from canned values. No
// real docker binary is ever executed.
type fakeRunner struct {
	mu sync.Mutex

	calls []string

	inspectOut string
	inspectErr error
	versionErr error
	runErr     error

	runCount   int
	runStarted chan struct{}
	releaseRun chan struct{}
	once       sync.Once
}

func (f *fakeRunner) Run(ctx context.Context, name string, args ...string) (string, error) {
	f.mu.Lock()
	f.calls = append(f.calls, name+" "+strings.Join(args, " "))
	f.mu.Unlock()
	if len(args) == 0 {
		return "", fmt.Errorf("no args")
	}
	switch args[0] {
	case "inspect":
		return f.inspectOut, f.inspectErr
	case "version":
		return "28.0.0", f.versionErr
	case "rm":
		return "", nil
	case "run":
		f.mu.Lock()
		f.runCount++
		f.mu.Unlock()
		f.once.Do(func() {
			if f.runStarted != nil {
				close(f.runStarted)
			}
		})
		if f.releaseRun != nil {
			select {
			case <-ctx.Done():
				return "", ctx.Err()
			case <-f.releaseRun:
			}
		}
		return "", f.runErr
	default:
		return "", fmt.Errorf("unexpected docker subcommand %q", args[0])
	}
}

func (f *fakeRunner) countCalls(prefix string) int {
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

// fakeTransport answers the trace probe with a canned body, no network.
type fakeTransport struct {
	body   string
	status int
	err    error
}

func (f fakeTransport) RoundTrip(req *http.Request) (*http.Response, error) {
	if f.err != nil {
		return nil, f.err
	}
	status := f.status
	if status == 0 {
		status = http.StatusOK
	}
	return &http.Response{
		StatusCode: status,
		Body:       io.NopCloser(strings.NewReader(f.body)),
		Header:     make(http.Header),
	}, nil
}

func TestParseProbe(t *testing.T) {
	tests := []struct {
		name string
		body string
		want ProbeResult
	}{
		{
			name: "warp on with ip",
			body: "fl=1\nip=203.0.113.7\nwarp=on\n",
			want: ProbeResult{OK: true, IP: "203.0.113.7"},
		},
		{
			name: "warp off with ip",
			body: "ip=203.0.113.7\nwarp=off\n",
			want: ProbeResult{OK: false, IP: "203.0.113.7"},
		},
		{
			name: "warp on without ip",
			body: "warp=on\nloc=ID\n",
			want: ProbeResult{OK: false, IP: ""},
		},
		{
			name: "empty body",
			body: "",
			want: ProbeResult{},
		},
		{
			name: "warp=on as a substring does not count",
			body: "ip=203.0.113.7\nxwarp=on\n",
			want: ProbeResult{OK: false, IP: "203.0.113.7"},
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			if got := ParseProbe(tt.body); got != tt.want {
				t.Errorf("ParseProbe() = %+v, want %+v", got, tt.want)
			}
		})
	}
}

func TestConfigFromEnv(t *testing.T) {
	t.Setenv(EnvContainer, "my-warp")
	t.Setenv(EnvPort, "9999")
	t.Setenv(EnvImage, "example/warp:test")
	t.Setenv(EnvMinRotateInterval, "120000")
	cfg := ConfigFromEnv()
	if cfg.Container != "my-warp" || cfg.Port != 9999 || cfg.Image != "example/warp:test" {
		t.Errorf("ConfigFromEnv() = %+v, want container my-warp port 9999 image example/warp:test", cfg)
	}
	if cfg.MinRotateInterval != 2*time.Minute {
		t.Errorf("ConfigFromEnv() MinRotateInterval = %v, want 2m", cfg.MinRotateInterval)
	}
	if cfg.URL() != "http://127.0.0.1:9999" {
		t.Errorf("URL() = %q, want http://127.0.0.1:9999", cfg.URL())
	}
}

func TestConfigFromEnvBadValuesFallBackToDefaults(t *testing.T) {
	t.Setenv(EnvPort, "not-a-port")
	t.Setenv(EnvMinRotateInterval, "nope")
	cfg := ConfigFromEnv()
	if cfg.Port != DefaultPort {
		t.Errorf("Port = %d, want default %d", cfg.Port, DefaultPort)
	}
	if cfg.MinRotateInterval != DefaultMinRotateInterval {
		t.Errorf("MinRotateInterval = %v, want default %v", cfg.MinRotateInterval, DefaultMinRotateInterval)
	}
}

func TestContainerRunning(t *testing.T) {
	tests := []struct {
		name       string
		inspectOut string
		inspectErr error
		want       bool
	}{
		{name: "running", inspectOut: "true\n", want: true},
		{name: "stopped", inspectOut: "false\n", want: false},
		{name: "docker error is not running", inspectOut: "", inspectErr: fmt.Errorf("exit status 1"), want: false},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			runner := &fakeRunner{inspectOut: tt.inspectOut, inspectErr: tt.inspectErr}
			m := NewManager(Config{}, runner)
			if got := m.ContainerRunning(context.Background()); got != tt.want {
				t.Errorf("ContainerRunning() = %v, want %v", got, tt.want)
			}
		})
	}
}

func TestProbe(t *testing.T) {
	tests := []struct {
		name      string
		transport fakeTransport
		want      ProbeResult
		wantErr   bool
	}{
		{
			name:      "warp on",
			transport: fakeTransport{body: "ip=203.0.113.7\nwarp=on\n"},
			want:      ProbeResult{OK: true, IP: "203.0.113.7"},
		},
		{
			name:      "warp off",
			transport: fakeTransport{body: "ip=203.0.113.7\nwarp=off\n"},
			want:      ProbeResult{OK: false, IP: "203.0.113.7"},
		},
		{
			name:      "transport error",
			transport: fakeTransport{err: fmt.Errorf("connection refused")},
			wantErr:   true,
		},
		{
			name:      "non-200 trace",
			transport: fakeTransport{body: "sorry", status: http.StatusForbidden},
			wantErr:   true,
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			m := NewManager(Config{}, &fakeRunner{}).WithTransport(tt.transport)
			got, err := m.Probe(context.Background())
			if (err != nil) != tt.wantErr {
				t.Fatalf("Probe() error = %v, wantErr %v", err, tt.wantErr)
			}
			if !tt.wantErr && got != tt.want {
				t.Errorf("Probe() = %+v, want %+v", got, tt.want)
			}
		})
	}
}

// rotateManager builds a manager whose probe answers ok with the given IP
// and whose docker fake recreates the container on demand.
func rotateManager(t *testing.T, probeIP string, wait time.Duration) (*Manager, *fakeRunner) {
	t.Helper()
	runner := &fakeRunner{inspectOut: "true\n"}
	cfg := Config{
		Container:         "warp-socks",
		Port:              9091,
		Image:             "ghcr.io/mon-ius/docker-warp-socks:latest",
		MinRotateInterval: time.Minute,
		RotateWait:        wait,
		ProbeTimeout:      time.Second,
	}
	m := NewManager(cfg, runner).WithTransport(fakeTransport{body: "ip=" + probeIP + "\nwarp=on\n"})
	return m, runner
}

func TestRotateSuccessThenCooldownReuse(t *testing.T) {
	m, runner := rotateManager(t, "203.0.113.7", 10*time.Second)
	ctx := context.Background()

	first, err := m.Rotate(ctx)
	if err != nil {
		t.Fatalf("Rotate() error = %v", err)
	}
	if !first.OK || first.IP != "203.0.113.7" || first.Reused {
		t.Fatalf("Rotate() = %+v, want ok with ip 203.0.113.7, reused=false", first)
	}
	if n := runner.countCalls("docker run"); n != 1 {
		t.Fatalf("docker run called %d times, want 1", n)
	}

	// Inside the 60s cooldown, with the container still running, the second
	// Rotate reuses the address and runs no docker command at all.
	second, err := m.Rotate(ctx)
	if err != nil {
		t.Fatalf("second Rotate() error = %v", err)
	}
	if !second.OK || !second.Reused || second.IP != "203.0.113.7" {
		t.Errorf("second Rotate() = %+v, want ok, reused, same ip", second)
	}
	if second.RetryAfter <= 0 || second.RetryAfter > time.Minute {
		t.Errorf("second Rotate() RetryAfter = %v, want within (0, 60s]", second.RetryAfter)
	}
	if n := runner.countCalls("docker run"); n != 1 {
		t.Errorf("docker run called %d times after reuse, want still 1", n)
	}
}

func TestRotateCooldownDoesNotMaskDeadContainer(t *testing.T) {
	m, runner := rotateManager(t, "203.0.113.7", 10*time.Second)
	ctx := context.Background()
	if _, err := m.Rotate(ctx); err != nil {
		t.Fatalf("Rotate() error = %v", err)
	}
	// The container died after the rotation: the cooldown must not mask it.
	runner.inspectOut = "false\n"
	second, err := m.Rotate(ctx)
	if err != nil {
		t.Fatalf("second Rotate() error = %v", err)
	}
	if !second.OK || second.Reused {
		t.Errorf("second Rotate() = %+v, want a fresh rotation, reused=false", second)
	}
	if n := runner.countCalls("docker run"); n != 2 {
		t.Errorf("docker run called %d times, want 2", n)
	}
}

func TestRotateConcurrentCallersShareOneRotation(t *testing.T) {
	runner := &fakeRunner{
		inspectOut: "true\n",
		runStarted: make(chan struct{}),
		releaseRun: make(chan struct{}),
	}
	cfg := Config{
		Container: "warp-socks", Port: 9091, Image: "img",
		MinRotateInterval: time.Minute, RotateWait: 10 * time.Second, ProbeTimeout: time.Second,
	}
	m := NewManager(cfg, runner).WithTransport(fakeTransport{body: "ip=203.0.113.9\nwarp=on\n"})
	ctx := context.Background()

	results := make(chan RotateResult, 2)
	errs := make(chan error, 2)
	go func() { r, err := m.Rotate(ctx); results <- r; errs <- err }()
	go func() { r, err := m.Rotate(ctx); results <- r; errs <- err }()

	// Wait until the docker run has actually started, so both callers are
	// provably inside the same rotation window, then let it finish.
	select {
	case <-runner.runStarted:
	case <-time.After(5 * time.Second):
		t.Fatal("docker run never started")
	}
	close(runner.releaseRun)

	for i := 0; i < 2; i++ {
		select {
		case err := <-errs:
			if err != nil {
				t.Fatalf("Rotate() error = %v", err)
			}
		case <-time.After(10 * time.Second):
			t.Fatal("Rotate() did not return")
		}
	}
	runner.mu.Lock()
	runCount := runner.runCount
	runner.mu.Unlock()
	if runCount != 1 {
		t.Errorf("docker run executed %d times for two concurrent Rotate calls, want 1", runCount)
	}
}

func TestRotateProbeNeverHealthyReportsNotOK(t *testing.T) {
	runner := &fakeRunner{inspectOut: "true\n"}
	cfg := Config{
		Container: "warp-socks", Port: 9091, Image: "img",
		MinRotateInterval: time.Minute, RotateWait: 2500 * time.Millisecond, ProbeTimeout: time.Second,
	}
	// The proxy answers, but warp never turns on.
	m := NewManager(cfg, runner).WithTransport(fakeTransport{body: "ip=203.0.113.7\nwarp=off\n"})
	res, err := m.Rotate(context.Background())
	if err != nil {
		t.Fatalf("Rotate() error = %v, want nil error with ok=false", err)
	}
	if res.OK {
		t.Errorf("Rotate() = %+v, want ok=false when the probe never turns healthy", res)
	}
	if n := runner.countCalls("docker run"); n != 1 {
		t.Errorf("docker run called %d times, want 1", n)
	}
}

func TestRotateDockerRunFailure(t *testing.T) {
	runner := &fakeRunner{inspectOut: "true\n", runErr: fmt.Errorf("exit status 125")}
	cfg := Config{
		Container: "warp-socks", Port: 9091, Image: "img",
		MinRotateInterval: time.Minute, RotateWait: 5 * time.Second, ProbeTimeout: time.Second,
	}
	m := NewManager(cfg, runner).WithTransport(fakeTransport{body: "ip=1.2.3.4\nwarp=on\n"})
	if _, err := m.Rotate(context.Background()); err == nil {
		t.Error("Rotate() error = nil, want an error when docker run fails")
	}
}

func TestStatus(t *testing.T) {
	m, _ := rotateManager(t, "203.0.113.7", 10*time.Second)
	ctx := context.Background()
	if _, err := m.Rotate(ctx); err != nil {
		t.Fatalf("Rotate() error = %v", err)
	}
	st := m.Status(ctx)
	if !st.Running || st.IP != "203.0.113.7" {
		t.Errorf("Status() = %+v, want running with ip 203.0.113.7", st)
	}
	if st.URL != "http://127.0.0.1:9091" {
		t.Errorf("Status().URL = %q, want http://127.0.0.1:9091", st.URL)
	}
	if st.CooldownRemaining <= 0 {
		t.Errorf("Status().CooldownRemaining = %v, want > 0 right after a rotation", st.CooldownRemaining)
	}
	if !st.DockerAvailable {
		t.Error("Status().DockerAvailable = false, want true with a responding fake")
	}
}

func TestStatusContainerDown(t *testing.T) {
	runner := &fakeRunner{inspectOut: "false\n", versionErr: fmt.Errorf("no docker")}
	m := NewManager(Config{}, runner).WithTransport(fakeTransport{body: "ip=1.2.3.4\nwarp=on\n"})
	st := m.Status(context.Background())
	if st.Running {
		t.Error("Status().Running = true, want false")
	}
	if st.DockerAvailable {
		t.Error("Status().DockerAvailable = true, want false when docker version fails")
	}
}
