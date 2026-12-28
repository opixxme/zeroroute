// 9RouterX — all source code port and modification by https://github.com/yanstd888/ — https://t.me/aiclub_id
// ZRouterX — fork of 9RouterX by yanstd888 (https://github.com/yanstd888/9routerx), maintained by zaiyin (https://github.com/zaiyin/zrouterx)
package main

import (
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"strings"

	"github.com/urfave/cli/v2"

	"zrouterx/proxy/internal/daemon"
	"zrouterx/proxy/internal/service"
)

// serviceInstall writes the autostart entry so the gateway starts on boot,
// then reports which backend owns it.
func serviceInstall(cCtx *cli.Context) error {
	if backend := cCtx.String("backend"); backend != "" {
		if err := os.Setenv(service.BackendOverrideEnv, backend); err != nil {
			return fmt.Errorf("service install: %w", err)
		}
	}
	args, err := serviceArgs(cCtx)
	if err != nil {
		return err
	}
	info, err := service.Install(args)
	if err != nil {
		return err
	}
	warnPidConflict()
	fmt.Printf("Autostart installed via %s\n", info.Backend)
	fmt.Printf("  Entry:   %s\n", info.Path)
	fmt.Printf("  Command: %s\n", info.Exec)
	switch {
	case info.ActiveUnknown:
		fmt.Println("  State:   enabled — its current state could not be read on this system.")
	case info.Active:
		fmt.Println("  State:   enabled and running — it will start automatically on boot.")
	case info.Enabled:
		fmt.Println("  State:   enabled — it will start automatically on next boot.")
		fmt.Println("  Note:    the current gateway (if any) keeps running; reboot or run `zeroroute service restart` to hand over.")
	}
	if info.Backend == service.BackendSystemdUser {
		fmt.Println("  Tip:     run `loginctl enable-linger $USER` to keep it alive after logout.")
	}
	if hint := inspectHint(info); hint != "" {
		fmt.Printf("  Inspect: %s\n", hint)
	}
	return nil
}

// serviceUninstall removes every autostart entry this binary manages.
func serviceUninstall(_ *cli.Context) error {
	removed, err := service.Uninstall()
	if err != nil {
		// Nothing was removed: either genuinely not installed, or every
		// removal failed (e.g. a root-owned entry and no permission). Report
		// which one instead of claiming it was never installed.
		if info, ok := service.Status(); ok {
			return fmt.Errorf("failed to remove %s entry %s — check permissions and retry", info.Backend, info.Path)
		}
		fmt.Println("ZeroRoute autostart is not installed.")
		return nil
	}
	for _, info := range removed {
		fmt.Printf("Removed %s entry: %s\n", info.Backend, info.Path)
	}
	fmt.Println("Autostart uninstalled — the gateway will no longer start on boot.")
	return nil
}

// serviceStart starts the supervised service now. With no installed entry —
// or a backend without a supervisor (cron) — it falls back to the pid-file
// background daemon so `service start` works everywhere.
func serviceStart(cCtx *cli.Context) error {
	warnPidConflict()
	info, err := service.Start()
	if errors.Is(err, service.ErrNotInstalled) || errors.Is(err, service.ErrNoSupervisor) {
		return startDetached(cCtx)
	}
	if err != nil {
		return err
	}
	fmt.Printf("ZeroRoute started via %s (%s, starts on boot)\n", info.Backend, activeState(info))
	return nil
}

// serviceStop stops the supervised service now but keeps it enabled for boot.
// Without a supervisor it falls back to stopping the background daemon.
func serviceStop(cCtx *cli.Context) error {
	info, err := service.Stop()
	if errors.Is(err, service.ErrNotInstalled) || errors.Is(err, service.ErrNoSupervisor) {
		return stopDetached(cCtx)
	}
	if err != nil {
		return err
	}
	fmt.Printf("ZeroRoute stopped via %s (still enabled for boot)\n", info.Backend)
	return nil
}

// serviceRestart restarts the supervised service now, or the background
// daemon when no supervisor owns the gateway.
func serviceRestart(cCtx *cli.Context) error {
	info, err := service.Restart()
	if errors.Is(err, service.ErrNotInstalled) || errors.Is(err, service.ErrNoSupervisor) {
		return restartDetached(cCtx)
	}
	if err != nil {
		return err
	}
	fmt.Printf("ZeroRoute restarted via %s (%s)\n", info.Backend, activeState(info))
	return nil
}

// warnPidConflict notes when the pid-file daemon is also alive: two
// supervisors binding the same port means one of them crash-loops, which is
// exactly the `activating (auto-restart)` state users hit after installing
// the unit while `zeroroute start` still holds the port.
func warnPidConflict() {
	if pid := daemon.RunningPID(); pid > 0 {
		fmt.Printf("  Warning: background daemon (pid %d) from `zeroroute start` is also running — both bind the same port. Keep one: `zeroroute stop` or `zeroroute service stop`.\n", pid)
	}
}

// serviceStatus reports the autostart entry in effect, if any.
func serviceStatus(_ *cli.Context) error {
	info, ok := service.Status()
	if !ok {
		fmt.Println("ZeroRoute autostart is not installed.")
		fmt.Println("  Install with: zeroroute service install")
		return nil
	}
	fmt.Printf("Autostart backend: %s\n", info.Backend)
	fmt.Printf("  Entry:   %s\n", info.Path)
	if info.Exec != "" {
		fmt.Printf("  Command: %s\n", info.Exec)
	}
	fmt.Printf("  Enabled: %v\n", info.Enabled)
	if info.ActiveUnknown {
		fmt.Println("  Active:  unknown (this backend could not be interrogated)")
	} else {
		fmt.Printf("  Active:  %v\n", info.Active)
	}
	if hint := inspectHint(info); hint != "" {
		fmt.Printf("  Inspect: %s\n", hint)
	}
	return nil
}

// activeState renders the active flag for one-line output. An unanswered
// probe is reported as unknown rather than as false: start and restart re-probe
// through Status, so they inherit the same uncertainty that `service status`
// states explicitly.
func activeState(info service.Info) string {
	if info.ActiveUnknown {
		return "active: unknown"
	}
	return fmt.Sprintf("active: %v", info.Active)
}

// inspectHint uses the backend-reported registration path, not the product name.
// Keep systemd's user scope and runit's service directory explicit.
func inspectHint(info service.Info) string {
	switch info.Backend {
	case service.BackendSystemdUser:
		return "systemctl --user status " + filepath.Base(info.Path)
	case service.BackendLaunchd:
		return "launchctl list " + strings.TrimSuffix(filepath.Base(info.Path), ".plist")
	case service.BackendOpenRC:
		return "rc-service " + filepath.Base(info.Path) + " status"
	case service.BackendRunit:
		dir := strings.ReplaceAll(filepath.Dir(info.Path), "'", "'\\''")
		return "sv status '" + dir + "'"
	case service.BackendCron:
		// List all entries so historical ownership markers remain visible too.
		return "crontab -l"
	case service.BackendWindowsTask:
		return "schtasks /query /tn " + info.Path
	default:
		return ""
	}
}
