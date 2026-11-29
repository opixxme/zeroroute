// ZRouterX — fork of 9RouterX by yanstd888 (https://github.com/yanstd888/9routerx), maintained by zaiyin (https://github.com/zaiyin/zrouterx)
package main

import (
	"path/filepath"
	"testing"

	"zrouterx/proxy/internal/service"
)

func TestInspectHintUsesInstalledRegistration(t *testing.T) {
	userRunitDir := filepath.Join("home", "test user", "service", "9routerx")
	systemRunitDir := filepath.Join("etc", "sv", "9routerx")
	quotedRunitDir := filepath.Join("home", "user's gateway", "service", "9routerx")
	for _, tc := range []struct {
		name string
		info service.Info
		want string
	}{
		{"systemd user scope", service.Info{Backend: service.BackendSystemdUser, Path: filepath.Join("home", "user", ".config", "systemd", "user", "9routerx.service")}, "systemctl --user status 9routerx.service"},
		{"launchd label", service.Info{Backend: service.BackendLaunchd, Path: filepath.Join("home", "user", "Library", "LaunchAgents", "com.9routerx.gateway.plist")}, "launchctl list com.9routerx.gateway"},
		{"OpenRC name", service.Info{Backend: service.BackendOpenRC, Path: filepath.Join("etc", "init.d", "9routerx")}, "rc-service 9routerx status"},
		{"user runit directory", service.Info{Backend: service.BackendRunit, Path: filepath.Join(userRunitDir, "run")}, "sv status '" + userRunitDir + "'"},
		{"system runit directory", service.Info{Backend: service.BackendRunit, Path: filepath.Join(systemRunitDir, "run")}, "sv status '" + systemRunitDir + "'"},
		{"runit directory quoting", service.Info{Backend: service.BackendRunit, Path: filepath.Join(quotedRunitDir, "run")}, "sv status '" + filepath.Join("home", "user'\\''s gateway", "service", "9routerx") + "'"},
		{"cron includes all historical markers", service.Info{Backend: service.BackendCron, Path: "crontab (@reboot)"}, "crontab -l"},
		{"Windows task", service.Info{Backend: service.BackendWindowsTask, Path: "9routerx"}, "schtasks /query /tn 9routerx"},
		{"not installed", service.Info{Backend: service.BackendNone}, ""},
		{"unknown backend", service.Info{Backend: service.Backend("unknown")}, ""},
	} {
		t.Run(tc.name, func(t *testing.T) {
			if got := inspectHint(tc.info); got != tc.want {
				t.Fatalf("inspectHint(%+v) = %q, want %q", tc.info, got, tc.want)
			}
		})
	}
}
