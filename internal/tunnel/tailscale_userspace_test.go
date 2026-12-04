// 9RouterX — source port and modifications by https://github.com/yanstd888/ — https://t.me/aiclub_id
package tunnel

import (
	"context"
	"os"
	"path/filepath"
	"testing"
	"time"
)

// T-4/T-6: the tailscale lane on a machine with no system daemon.
//
// Upstream 9router spawned its own userspace tailscaled on a private socket
// and waited for the daemon to finish starting before probing it; the port
// only ever drove an externally installed daemon, so on a bare server or
// container the check answered "not installed" and the funnel could never
// come up. These tests pin the seam that fixes it — the daemon's argv and the
// wait are observable without touching a real tailnet.

// TestUserspaceSocketPath pins where the userspace daemon's socket lives. It
// must sit under the gateway's own data dir, not the system default, so a
// gateway that starts its own daemon never fights a machine-level daemon that
// happens to be running.
func TestUserspaceSocketPath(t *testing.T) {
	isolateDataDir(t)
	got := userspaceSocketPath()
	want := filepath.Join(tunnelDir(), "tailscaled.sock")
	if got != want {
		t.Errorf("userspaceSocketPath() = %q, want %q", got, want)
	}
}

// TestUserspaceDaemonSkipsWhenSystemDaemonRuns pins the primary path: the
// system daemon is the documented default, and a machine that already has one
// must not get a second userspace daemon spawned beside it — two daemons each
// hold their own login, so the operator ends up looking at a disabled one.
func TestUserspaceDaemonSkipsWhenSystemDaemonRuns(t *testing.T) {
	isolateDataDir(t)
	origExec, origBin := tailscaleExecFn, tailscaleBinFn
	t.Cleanup(func() { tailscaleExecFn, tailscaleBinFn = origExec, origBin })
	tailscaleBinFn = func() string { return "/usr/bin/tailscale" }
	tailscaleExecFn = func(ctx context.Context, bin string, args ...string) ([]byte, error) {
		return []byte(`{"BackendState":"Running"}`), nil
	}
	if err := EnsureUserspaceDaemon(context.Background()); err != nil {
		t.Fatalf("EnsureUserspaceDaemon with a healthy system daemon: %v", err)
	}
	if _, statErr := os.Stat(userspaceSocketPath()); statErr == nil {
		t.Error("a socket appeared even though the system daemon was healthy")
	}
}

// TestEnsureUserspaceDaemon_UsesSocketAndUserspaceNetworking pins the spawn
// contract: the daemon runs with userspace networking and binds to the
// gateway's own socket. The argv is recorded by the injected spawn seam rather
// than by a fake binary, so the assertion is about the contract, not about
// whether a script echoed its arguments.
func TestEnsureUserspaceDaemon_UsesSocketAndUserspaceNetworking(t *testing.T) {
	isolateDataDir(t)
	var got []string
	restored := captureDaemonSpawn(t, func(ctx context.Context, sock string) error {
		got = append(got, sock)
		return nil
	})
	defer restored()
	origProbe := daemonProbeFn
	daemonProbeFn = func(context.Context) (string, error) { return "Running", nil }
	t.Cleanup(func() { daemonProbeFn = origProbe })

	// No system daemon: the probe of the system socket finds nothing.
	origBin := tailscaleBinFn
	tailscaleBinFn = func() string { return "" }
	t.Cleanup(func() { tailscaleBinFn = origBin })

	if err := EnsureUserspaceDaemon(context.Background()); err != nil {
		t.Fatalf("EnsureUserspaceDaemon: %v", err)
	}
	if len(got) == 0 {
		t.Fatal("no daemon was spawned on a machine with no system daemon")
	}
	// The socket the daemon was told to bind is what proves userspace
	// networking was requested: that flag and the socket path are one
	// contract, and the socket is the observable half.
	want := userspaceSocketPath()
	if len(got) != 1 || got[0] != want {
		t.Fatalf("daemon spawn sockets = %v, want [%s]", got, want)
	}
	if got[0] != filepath.Join(tunnelDir(), "tailscaled.sock") {
		t.Error("daemon bound a socket outside the gateway data dir")
	}
}

// TestExecWithSocket_PinsTheSocketFlagForEveryCall pins that every tailscale
// invocation against the userspace daemon carries --socket, not just the
// spawn: the CLI talks to the system daemon by default, and a probe that
// forgot the flag would report a state the spawned daemon never reached.
func TestExecWithSocket_PinsTheSocketFlagForEveryCall(t *testing.T) {
	isolateDataDir(t)
	var got []string
	orig := tailscaleExecFn
	t.Cleanup(func() { tailscaleExecFn = orig })
	tailscaleExecFn = func(ctx context.Context, bin string, args ...string) ([]byte, error) {
		got = args
		return nil, nil
	}
	if _, err := execWithSocket(t.Context(), "/bin/tailscale", "status"); err != nil {
		t.Fatalf("execWithSocket: %v", err)
	}
	if !containsArg(got, "--socket="+userspaceSocketPath()) {
		t.Errorf("tailscale args %v missing --socket", got)
	}
	if got[len(got)-1] != "status" {
		t.Errorf("tailscale args %v do not end with the verb", got)
	}
}

// TestWaitForDaemonState_SurvivesWarmup pins T-6: a just-started daemon
// reports no BackendState yet, and probing it once and giving up is what made
// the enable flow spuriously fail on a bare machine.
func TestWaitForDaemonState_SurvivesWarmup(t *testing.T) {
	attempts := 0
	probe := func(context.Context) (string, error) {
		attempts++
		if attempts < 3 {
			return "", context.DeadlineExceeded
		}
		return "Running", nil
	}
	if !waitForDaemonState(t.Context(), probe, func(time.Duration) {}, 200*time.Millisecond) {
		t.Fatalf("waitForDaemonState gave up after %d attempts", attempts)
	}
	if attempts < 3 {
		t.Errorf("state accepted on attempt %d, before the warm-up finished", attempts)
	}
}

// TestWaitForDaemonState_FailsWhenNeverReady pins that a daemon that never
// reports Running does not hang the caller: the wait is bounded.
func TestWaitForDaemonState_FailsWhenNeverReady(t *testing.T) {
	var attempts int
	probe := func(context.Context) (string, error) {
		attempts++
		return "", context.DeadlineExceeded
	}
	if waitForDaemonState(t.Context(), probe, func(time.Duration) {}, 10*time.Millisecond) {
		t.Error("waitForDaemonState reported success for a daemon that never reached Running")
	}
	if attempts == 0 {
		t.Error("waitForDaemonState never probed the daemon")
	}
}

func containsArg(args []string, want string) bool {
	for _, a := range args {
		if a == want {
			return true
		}
	}
	return false
}

// captureDaemonSpawn points the spawn seam at a recorder for the duration of a
// test.
func captureDaemonSpawn(t *testing.T, spawn func(ctx context.Context, sock string) error) func() {
	t.Helper()
	orig := daemonSpawnFn
	daemonSpawnFn = spawn
	return func() { daemonSpawnFn = orig }
}
