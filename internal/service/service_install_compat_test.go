// ZRouterX — fork of 9RouterX by yanstd888 (https://github.com/yanstd888/9routerx), maintained by zaiyin (https://github.com/zaiyin/zrouterx)
package service

import (
	"os"
	"path/filepath"
	"testing"
)

func TestInstallChecksBeyondSelectedBackend(t *testing.T) {
	tests := []struct {
		name         string
		existing     Backend
		seedSelected bool
		desktop      bool
	}{
		{"legacy cron blocks systemd", BackendCron, false, false},
		{"selected systemd cannot hide later cron", BackendCron, true, false},
		{"selected systemd cannot hide later launchd", BackendLaunchd, true, false},
		{"desktop-only legacy install blocks systemd", BackendCron, false, true},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			home := setHome(t)
			redirectInitPaths(t)
			stubHost(t, hostStub{goos: "linux", euid: 1000})
			t.Setenv(BackendOverrideEnv, string(BackendSystemdUser))
			calls := stubRun(t)
			crontab := stubCrontab(t, "")
			var oldPath string
			const oldContent = "existing registration\n"
			oldEntry := oldContent
			if tt.existing == BackendLaunchd {
				oldPath = filepath.Join(home, "Library", "LaunchAgents", "com.9routerx.gateway.plist")
			} else if tt.desktop {
				oldPath = filepath.Join(home, ".config", "autostart", "9router-go.desktop")
				oldEntry = "[Desktop Entry]\nExec=/old/9router-go start\n# 9router-go-autostart\n"
			} else {
				*crontab = "@reboot /old/9routerx start # 9routerx-autostart\n"
			}
			if oldPath != "" {
				writeFile(t, oldPath, oldEntry)
			}
			selectedPath := filepath.Join(home, ".config", "systemd", "user", "9routerx.service")
			if tt.seedSelected {
				writeFile(t, selectedPath, oldContent)
			}
			originalCron := *crontab

			info, err := Install(nil)
			if err == nil || info.Backend != tt.existing {
				t.Fatalf("Install() = %+v, %v; want refusal naming %s", info, err, tt.existing)
			}
			for _, call := range *calls {
				if call.name == "systemctl" && (argAfter(call.args, "--user") == "is-enabled" || argAfter(call.args, "--user") == "is-active") {
					continue
				}
				if call.name == "launchctl" && len(call.args) > 0 && call.args[0] == "list" {
					continue
				}
				t.Errorf("refused install changed supervisor state: %v", call)
			}
			if *crontab != originalCron {
				t.Fatal("refused install changed existing crontab")
			}
			if oldPath != "" {
				data, err := os.ReadFile(oldPath)
				if err != nil || string(data) != oldEntry {
					t.Fatalf("refused install changed existing registration: %q, %v", data, err)
				}
			}
			data, err := os.ReadFile(selectedPath)
			if tt.seedSelected {
				if err != nil || string(data) != oldContent {
					t.Fatalf("refused install overwrote selected registration: %q, %v", data, err)
				}
			} else if !os.IsNotExist(err) {
				t.Fatalf("refused install created selected registration: %q, %v", data, err)
			}
		})
	}
}
