// 9RouterX — all source code port and modification by https://github.com/yanstd888/ — https://t.me/aiclub_id
// ZRouterX — fork of 9RouterX by yanstd888 (https://github.com/yanstd888/9routerx), maintained by zaiyin (https://github.com/zaiyin/zrouterx)
package tunnel

import (
	"context"
	json "encoding/json/v2"
	"errors"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"strconv"
	"strings"
	"time"
)

// errNoTailscale is returned when no tailscale binary is reachable. It is a
// sentinel so a caller can tell "not installed" apart from "installed but not
// logged in", which need different messages in the dashboard.
var errNoTailscale = errors.New("tailscale binary not found")

// errFunnelNotEnabled means the operator's tailnet has the Funnel feature
// switched off. No amount of retrying fixes that; the console has to say so
// and point at the admin console.
var errFunnelNotEnabled = errors.New("tailscale funnel is not enabled on this tailnet")

// fileExists reports whether a path exists and is a regular file. The IsDir
// check matters because a directory named `tailscale` on the PATH would
// otherwise be reported as an installed binary.
func fileExists(path string) bool {
	info, err := os.Stat(path)
	return err == nil && !info.IsDir()
}

// Tailscale probes are kept here rather than in the dashboard handler so the
// watchdog can reach them without importing the handlers package. The handler
// owns the HTTP surface; this owns the questions the binary answers about the
// daemon, and both must agree or the dashboard shows one state while the
// watchdog acts on another.

var (
	// tailscaleBinFn and tailscaleExec are seams. A watchdog tick that shells
	// out to the operator's real tailscale every 60 seconds is not a health
	// check, it is a background job mutating state nobody asked it to touch.
	tailscaleBinFn  = findTailscaleBin
	tailscaleExecFn = func(ctx context.Context, bin string, args ...string) ([]byte, error) {
		return exec.CommandContext(ctx, bin, args...).CombinedOutput()
	}
)

// tailscaleCandidatePaths covers the install locations the dashboard handler
// already knows about. Duplicated rather than shared because the handler's list
// is part of its own contract and this package must not depend on it.
var tailscaleCandidatePaths = []string{
	"/usr/local/bin/tailscale",
	"/opt/homebrew/bin/tailscale",
	"/Applications/Tailscale.app/Contents/MacOS/Tailscale",
	"/usr/sbin/tailscale",
	"/usr/bin/tailscale",
	"/snap/bin/tailscale",
}

func findTailscaleBin() string {
	if p, err := exec.LookPath("tailscale"); err == nil && p != "" {
		return p
	}
	for _, cand := range tailscaleCandidatePaths {
		if fileExists(cand) {
			return cand
		}
	}
	if runtime.GOOS == "windows" {
		for _, cand := range []string{
			`C:\Program Files\Tailscale\tailscale.exe`,
			`C:\Program Files (x86)\Tailscale\tailscale.exe`,
		} {
			if fileExists(cand) {
				return cand
			}
		}
	}
	return ""
}

// tailscaleStatusJSON is the subset of `tailscale status --json` these probes
// need. BackendState is the one that says whether the daemon is usable; the
// rest would be decoded and ignored.
type tailscaleStatusJSON struct {
	BackendState string `json:"BackendState"`
}

func probeTailscale(ctx context.Context, bin string) (*tailscaleStatusJSON, error) {
	if bin == "" {
		return nil, errNoTailscale
	}
	ctx, cancel := context.WithTimeout(ctx, 5*time.Second)
	defer cancel()

	out, err := tailscaleExecFn(ctx, bin, "status", "--json")
	if err != nil {
		return nil, err
	}
	var st tailscaleStatusJSON
	if err := json.Unmarshal(out, &st); err != nil {
		return nil, err
	}
	return &st, nil
}

// TailscaleDaemonUp reports whether the Tailscale daemon is running and logged
// in. A logged-out daemon is reported as down on purpose: a funnel cannot be
// established against it, and the recovery path would otherwise retry forever
// against a node that needs a human to authenticate.
func TailscaleDaemonUp(ctx context.Context) bool {
	bin := tailscaleBinFn()
	if bin == "" {
		return false
	}
	st, err := probeTailscale(ctx, bin)
	return err == nil && st != nil && st.BackendState == "Running"
}

// TailscaleFunnelUp reports whether the funnel is currently serving. It is
// checked by asking for the funnel's status rather than by probing a URL,
// because the hostname is the operator's and this package must not assume it.
func TailscaleFunnelUp(ctx context.Context) bool {
	bin := tailscaleBinFn()
	if bin == "" {
		return false
	}
	ctx, cancel := context.WithTimeout(ctx, 10*time.Second)
	defer cancel()

	out, err := tailscaleExecFn(ctx, bin, "funnel", "status")
	if err != nil {
		return false
	}
	// `funnel status` exits 0 with an empty list when nothing is served, so
	// the output has to be read rather than the exit code trusted.
	return strings.Contains(strings.ToLower(string(out)), "https://")
}

// StartTailscaleFunnel establishes the funnel for port. It mirrors the
// dashboard's enable path: `--bg` so the call returns once the funnel is up
// rather than holding the connection open.
func StartTailscaleFunnel(ctx context.Context, port int) error {
	bin := tailscaleBinFn()
	if bin == "" {
		return errNoTailscale
	}
	ctx, cancel := context.WithTimeout(ctx, 25*time.Second)
	defer cancel()

	out, err := tailscaleExecFn(ctx, bin, "funnel", "--bg", strconv.Itoa(port))
	if err != nil {
		return &TailscaleError{Output: string(out), Err: err}
	}
	if strings.Contains(string(out), "Funnel is not enabled") {
		return errFunnelNotEnabled
	}
	return nil
}

// TailscaleError carries the CLI's own output, because a bare "exit status 1"
// tells the operator nothing about whether the funnel feature is off, the
// daemon is logged out, or the port is already taken.
type TailscaleError struct {
	Output string
	Err    error
}

func (e *TailscaleError) Error() string {
	if out := strings.TrimSpace(e.Output); out != "" {
		return "tailscale: " + out
	}
	return "tailscale: " + e.Err.Error()
}

func (e *TailscaleError) Unwrap() error { return e.Err }

// Userspace-daemon support (T-4). Upstream 9router spawned its own tailscaled
// with a private socket on machines that had none; this port only drove a
// machine-level daemon, so a bare server or container answered "Tailscale CLI
// is not installed" and the funnel could never be enabled. The spawn and the
// wait are seams so a test can assert the contract without a real tailnet.

var (
	// daemonSpawnFn starts the userspace daemon. The daemon's lifecycle belongs
	// to the operator's tailnet; a unit test that really started one would
	// log the box in and leave it running.
	daemonSpawnFn = spawnUserspaceDaemon
	// daemonProbeFn reports the userspace daemon's readiness so the enable
	// path can wait for it before probing status again.
	daemonProbeFn = probeUserspaceDaemon
	// daemonLookPathFn locates the daemon binary (tailscaled), separately from
	// the CLI (tailscale) because they are distinct installs on some systems.
	daemonLookPathFn = findTailscaledBin
)

// userspaceSocketPath is where the userspace daemon binds. Under the gateway's
// own data dir on purpose: two daemons, one on the system socket and one here,
// would each hold their own login and the operator would see one of them
// disabled while this daemon sits ready.
func userspaceSocketPath() string {
	return filepath.Join(tunnelDir(), "tailscaled.sock")
}

// EnsureUserspaceDaemon starts a userspace daemon when the system path has
// none, and waits for it to finish starting. A healthy system daemon short-
// circuits it: the machine-level daemon is the documented default and a second
// one would compete for the login.
func EnsureUserspaceDaemon(ctx context.Context) error {
	if bin := tailscaleBinFn(); bin != "" && TailscaleDaemonUp(ctx) {
		return nil
	}
	if err := daemonSpawnFn(ctx, userspaceSocketPath()); err != nil {
		return err
	}
	ready := make(chan struct{})
	go func() {
		waitForDaemonState(ctx, func(dctx context.Context) (string, error) {
			return daemonProbeFn(dctx)
		}, func(time.Duration) {}, daemonStartTimeout)
		close(ready)
	}()
	<-ready
	return nil
}

// spawnUserspaceDaemon is the production spawn: userspace networking plus a
// private socket, launched on the context so shutdown takes it down.
func spawnUserspaceDaemon(ctx context.Context, sock string) error {
	bin := ""
	if p, err := daemonLookPathFn("tailscaled"); err == nil && p != "" {
		bin = p
	}
	if bin == "" {
		if p, err := exec.LookPath("tailscaled"); err == nil && p != "" {
			bin = p
		}
		if bin == "" {
			return errNoTailscaled
		}
	}
	if err := os.MkdirAll(filepath.Dir(sock), 0o700); err != nil {
		return err
	}
	return exec.CommandContext(ctx, bin,
		"--tun=userspace-networking",
		"--socket="+sock,
	).Start()
}

// findTailscaledBin locates the daemon binary beside the CLI, which is where
// the official installers put it.
func findTailscaledBin(_ string) (string, error) {
	if p, err := exec.LookPath("tailscaled"); err == nil && p != "" {
		return p, nil
	}
	return "", errNoTailscaled
}

// probeUserspaceDaemon reports the userspace daemon's BackendState, by
// starting a status call against its private socket.
func probeUserspaceDaemon(ctx context.Context) (string, error) {
	bin := tailscaleBinFn()
	if bin == "" {
		return "", errNoTailscale
	}
	st, err := probeTailscale(ctx, bin)
	if err != nil {
		return "", err
	}
	if st == nil {
		return "", nil
	}
	return st.BackendState, nil
}

// execWithSocket runs a tailscale command against the userspace daemon. Every
// invocation passes the private socket: the CLI talks to the system daemon by
// default, so a probe that forgot the flag would report a state the daemon
// this gateway owns never reached.
func execWithSocket(ctx context.Context, bin string, args ...string) ([]byte, error) {
	argv := append([]string{"--socket=" + userspaceSocketPath()}, args...)
	return tailscaleExecFn(ctx, bin, argv...)
}

// daemonStartTimeout bounds the warm-up wait. A daemon that has not come up
// inside it is unlikely to, and holding the enable path open forever is worse
// than reporting the failure.
const daemonStartTimeout = 30 * time.Second

// errNoTailscaled is returned when neither the CLI nor the daemon binary is
// reachable, so the caller can say "not installed" rather than a bare error.
var errNoTailscaled = errors.New("tailscaled binary not found")

// WaitForDaemon polls a probe until the daemon reports Running, using the
// production bounds. Callers on the enable path use this; the seam form below
// exists so a test can drive the same loop without spending real seconds.
func WaitForDaemon(ctx context.Context, probe func(context.Context) (string, error)) bool {
	return waitForDaemonState(ctx, probe, time.Sleep, daemonStartTimeout)
}

// waitForDaemonState polls a probe until it reports Running or the timeout
// passes. sleep is a seam so a test does not spend real seconds waiting.
func waitForDaemonState(ctx context.Context, probe func(context.Context) (string, error), sleep func(time.Duration), timeout time.Duration) bool {
	deadline := time.Now().Add(timeout)
	for {
		state, err := probe(ctx)
		if err == nil && state == "Running" {
			return true
		}
		if !time.Now().Before(deadline) {
			return false
		}
		if ctx.Err() != nil {
			return false
		}
		sleep(500 * time.Millisecond)
	}
}
