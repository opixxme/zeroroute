// ZRouterX — fork of 9RouterX by yanstd888 (https://github.com/yanstd888/9routerx), maintained by zaiyin (https://github.com/zaiyin/zrouterx)
package service

import (
	"errors"
	"os"
	"path/filepath"
	"testing"
)

func TestCronMarkerCompatibility(t *testing.T) {
	for _, marker := range []string{"# 9routerx-autostart", "# 9router-go-autostart", "# zrouterx-autostart"} {
		for _, action := range []string{"reinstall", "uninstall"} {
			t.Run(marker+"/"+action, func(t *testing.T) {
				setHome(t)
				redirectInitPaths(t)
				stubHost(t, hostStub{goos: "linux", euid: 1000})
				stubRun(t)
				const userEntry = "# user job\n0 * * * * /usr/bin/backup --keep\n"
				crontab := stubCrontab(t, userEntry+"@reboot /old/9routerx start "+marker+"\n")
				if info, ok := Status(); !ok || info.Backend != BackendCron {
					t.Fatalf("Status() = %+v, %v; want cron for %s", info, ok, marker)
				}
				if _, err := Restart(); !errors.Is(err, ErrNoSupervisor) {
					t.Fatalf("Restart() error = %v, want ErrNoSupervisor", err)
				}
				if action == "reinstall" {
					if _, err := installCron("/usr/local/bin/zrouterx", []string{"--port=20128"}); err != nil {
						t.Fatal(err)
					}
					want := userEntry + renderCronLine("/usr/local/bin/zrouterx", []string{"--port=20128"}) + "\n"
					if *crontab != want {
						t.Errorf("reinstall crontab = %q, want %q", *crontab, want)
					}
				}
				if _, err := Uninstall(); err != nil {
					t.Fatalf("Uninstall() error = %v", err)
				}
				if *crontab != userEntry {
					t.Errorf("remaining crontab = %q, want user entries %q", *crontab, userEntry)
				}
			})
		}
	}
}

func TestCronDeduplicatesMixedMarkers(t *testing.T) {
	line := renderCronLine("/usr/local/bin/zrouterx", nil)
	tests := []struct{ name, owned string }{
		{"exact current line and old duplicate", line + "\n@reboot /old/9routerx start # 9routerx-autostart\n"},
		{"both historical markers", "@reboot /old/9routerx start # 9routerx-autostart\n@reboot /old/9router-go start # 9router-go-autostart\n"},
		{"duplicate current lines", line + "\n" + line + "\n"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			setHome(t)
			const userEntry = "0 * * * * /usr/bin/backup\n"
			crontab := stubCrontab(t, userEntry+tt.owned)
			for i := 0; i < 2; i++ {
				if _, err := installCron("/usr/local/bin/zrouterx", nil); err != nil {
					t.Fatal(err)
				}
				if want := userEntry + line + "\n"; *crontab != want {
					t.Errorf("install %d crontab = %q, want %q", i+1, *crontab, want)
				}
			}
		})
	}
}

func TestDesktopOwnershipCompatibility(t *testing.T) {
	for _, filename := range []string{"9routerx.desktop", "9router-go.desktop", "zrouterx.desktop"} {
		for _, marker := range []string{"# 9routerx-autostart", "# 9router-go-autostart", "# zrouterx-autostart", ""} {
			t.Run(filename+"/"+marker, func(t *testing.T) {
				home := setHome(t)
				redirectInitPaths(t)
				stubHost(t, hostStub{goos: "linux", euid: 1000})
				stubRun(t)
				stubCrontab(t, "")
				path := filepath.Join(home, ".config", "autostart", filename)
				content := "[Desktop Entry]\nExec=/old/9routerx start\n" + marker + "\n"
				writeFile(t, path, content)
				info, ok := Status()
				if ok != (marker != "") || (ok && (info.Backend != BackendCron || info.Path != path)) {
					t.Fatalf("Status() = %+v, %v; want only marked entry at %s", info, ok, path)
				}
				_, err := Uninstall()
				if marker != "" {
					if err != nil || fileExists(path) {
						t.Fatalf("Uninstall() error = %v; marked desktop survived = %v", err, fileExists(path))
					}
					return
				}
				data, readErr := os.ReadFile(path)
				if !errors.Is(err, ErrNotInstalled) || readErr != nil || string(data) != content {
					t.Fatalf("unowned entry changed: uninstall = %v, content = %q, read = %v", err, data, readErr)
				}
			})
		}
	}
}

func TestCronReinstallKeepsStableDesktopFilename(t *testing.T) {
	for _, marker := range []string{"# 9routerx-autostart", "# 9router-go-autostart", "# zrouterx-autostart"} {
		t.Run(marker, func(t *testing.T) {
			home := setHome(t)
			stubCrontab(t, "")
			stable := filepath.Join(home, ".config", "autostart", "9routerx.desktop")
			writeFile(t, stable, "[Desktop Entry]\nExec=/old/9routerx start\n"+marker+"\n")
			if _, err := installCron("/usr/local/bin/zrouterx", nil); err != nil {
				t.Fatal(err)
			}
			data, err := os.ReadFile(stable)
			if want := renderAutostartDesktop("/usr/local/bin/zrouterx", nil); err != nil || string(data) != want {
				t.Fatalf("desktop = %q, %v; want updated zrouterx launcher %q", data, err, want)
			}
			entries, err := os.ReadDir(filepath.Dir(stable))
			if err != nil || len(entries) != 1 {
				t.Fatalf("desktop directory = %v, %v; want one stable launcher", entries, err)
			}
		})
	}
}

func TestCronRefusesAmbiguousDesktopInstall(t *testing.T) {
	tests := []struct{ name, filename, marker string }{
		{"unowned stable file", "9routerx.desktop", ""},
		{"owned historical filename", "9router-go.desktop", "# 9router-go-autostart"},
		{"unowned historical filename", "9router-go.desktop", ""},
		{"owned draft filename", "zrouterx.desktop", "# zrouterx-autostart"},
		{"unowned draft filename", "zrouterx.desktop", ""},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			home := setHome(t)
			const initial = "0 * * * * /usr/bin/backup\n@reboot /old/9routerx start # 9routerx-autostart\n"
			crontab := stubCrontab(t, initial)
			path := filepath.Join(home, ".config", "autostart", tt.filename)
			content := "[Desktop Entry]\nExec=/old/9routerx start\n" + tt.marker + "\n"
			writeFile(t, path, content)
			if _, err := installCron("/usr/local/bin/zrouterx", nil); err == nil {
				t.Fatalf("installCron() error = %v; want refusal naming %s", err, path)
			}
			data, err := os.ReadFile(path)
			if err != nil || string(data) != content || *crontab != initial {
				t.Fatalf("refused install changed entries: desktop = %q, %v; cron = %q", data, err, *crontab)
			}
			if tt.filename != "9routerx.desktop" && fileExists(autostartDesktopPath()) {
				t.Fatal("refused install created a competing stable desktop entry")
			}
		})
	}
}
