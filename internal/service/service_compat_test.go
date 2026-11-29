// ZRouterX — fork of 9RouterX by yanstd888 (https://github.com/yanstd888/9routerx), maintained by zaiyin (https://github.com/zaiyin/zrouterx)
package service

import (
	"errors"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"
)

func TestServiceOwnershipIDsRemainCompatible(t *testing.T) {
	home := setHome(t)
	stubHost(t, hostStub{goos: "linux", euid: 1000})
	tests := []struct{ name, got, want string }{
		{"systemd", unitName, "9routerx.service"},
		{"launchd", launchdLabel, "com.9routerx.gateway"},
		{"scheduled task", windowsTaskName, "9routerx"},
		{"OpenRC", openRCServicePath, "/etc/init.d/9routerx"},
		{"system runit directory", runitSystemDir, "/etc/sv/9routerx"},
		{"system runit activation", runitSystemLink, "/var/service/9routerx"},
		{"user runit", runitServiceDir(), filepath.Join(home, "service", "9routerx")},
		{"desktop", autostartDesktopPath(), filepath.Join(home, ".config", "autostart", "9routerx.desktop")},
		{"journal hint", logHint(), "journalctl --user -u 9routerx.service"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			if tt.got != tt.want {
				t.Errorf("ownership ID = %q, want %q", tt.got, tt.want)
			}
		})
	}
	if script := renderOpenRCScript("/usr/local/bin/zrouterx", nil); !strings.Contains(script, "pidfile=\"/run/9routerx.pid\"\n") {
		t.Errorf("OpenRC lost its existing pidfile ownership:\n%s", script)
	}
}

func TestLegacyServiceRegistrationsRemainManageable(t *testing.T) {
	tests := []struct {
		name, goos, relativePath, supervisor, target, oldContent string
		backend                                                  Backend
		euid                                                     int
		systemPath                                               bool
	}{
		{"systemd", "linux", ".config/systemd/user/9routerx.service", "systemctl", "9routerx.service", "[Service]\nExecStart=/old/9routerx\n", BackendSystemdUser, 1000, false},
		{"launchd", "darwin", "Library/LaunchAgents/com.9routerx.gateway.plist", "launchctl", "", "<plist><dict><key>Label</key><string>com.9routerx.gateway</string></dict></plist>\n", BackendLaunchd, 1000, false},
		{"OpenRC", "linux", "etc/init.d/9routerx", "rc-service", "9routerx", "#!/sbin/openrc-run\ncommand=/old/9routerx\npidfile=\"/run/9routerx.pid\"\n", BackendOpenRC, 0, true},
		{"user runit", "linux", "service/9routerx/run", "sv", "", "#!/bin/sh\nexec /old/9routerx\n", BackendRunit, 1000, false},
		{"system runit", "linux", "etc/sv/9routerx/run", "sv", "9routerx", "#!/bin/sh\nexec /old/9routerx\n", BackendRunit, 0, true},
		{"scheduled task", "windows", "", "schtasks.exe", "9routerx", "", BackendWindowsTask, 1000, false},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			home := setHome(t)
			root := redirectInitPaths(t)
			stubLinks(t)
			stubHost(t, hostStub{goos: tt.goos, euid: tt.euid, bins: map[string]string{"schtasks.exe": "schtasks.exe"}})
			stubWindowsTaskUser(t, "test-user")
			t.Setenv(BackendOverrideEnv, string(tt.backend))
			t.Setenv("9ROUTERX_SERVICE_BACKEND", "")
			t.Setenv("NINEROUTER_SERVICE_BACKEND", "")
			crontab := stubCrontab(t, "")
			calls, tasks := stubCompatSupervisors(t)
			path, target := "9routerx", tt.target
			if tt.relativePath != "" {
				base := home
				if tt.systemPath {
					base = root
				}
				path = filepath.Join(base, filepath.FromSlash(tt.relativePath))
				writeFile(t, path, tt.oldContent)
				if target == "" {
					target = path
					if tt.backend == BackendRunit {
						target = filepath.Dir(path)
					}
				}
			}

			if info, ok := Status(); !ok || info.Backend != tt.backend || info.Path != path || !info.Active {
				t.Fatalf("Status() = %+v, %v; want active %s at %s", info, ok, tt.backend, path)
			}
			for _, op := range []struct {
				name string
				run  func() (Info, error)
			}{{"start", Start}, {"stop", Stop}, {"restart", Restart}} {
				before := len(*calls)
				if _, err := op.run(); err != nil {
					t.Fatalf("%s() error = %v", op.name, err)
				}
				for _, want := range compatControlCalls(tt.supervisor, target, op.name) {
					assertCompatCall(t, (*calls)[before:], want)
				}
			}

			// Changing backend must not leave the old supervisor competing with cron.
			t.Setenv(BackendOverrideEnv, string(BackendCron))
			info, err := Install(nil)
			if err == nil || info.Backend != tt.backend {
				t.Fatalf("Install(cron) = %+v, %v; want refusal naming %s", info, err, tt.backend)
			}
			if *crontab != "" || fileExists(autostartDesktopPath()) {
				t.Fatal("refused install created a competing cron/desktop launcher")
			}
			if tt.relativePath != "" {
				data, err := os.ReadFile(path)
				if err != nil || string(data) != tt.oldContent {
					t.Fatalf("refused install changed existing registration: %q, %v", data, err)
				}
			}

			t.Setenv(BackendOverrideEnv, string(tt.backend))
			info, err = Install([]string{"--port=20128"})
			if err != nil || info.Backend != tt.backend || info.Path != path {
				t.Fatalf("reinstall = %+v, %v; want same registration at %s", info, err, path)
			}
			if tt.relativePath == "" {
				if len(tasks) != 1 || !strings.Contains(tasks["9routerx"], "--port=20128") {
					t.Fatalf("reinstall created a competing task or kept old command: %v", tasks)
				}
			} else {
				data, err := os.ReadFile(path)
				if err != nil || !strings.Contains(string(data), "--port=20128") || strings.Contains(string(data), "/old/9routerx") {
					t.Fatalf("reinstall did not update existing command: %q, %v", data, err)
				}
				draft := strings.ReplaceAll(path, "9routerx", "zrouterx")
				if fileExists(draft) {
					t.Fatalf("reinstall created a competing registration at %s", draft)
				}
			}

			before := len(*calls)
			removed, err := Uninstall()
			if err != nil || len(removed) != 1 || removed[0].Backend != tt.backend || removed[0].Path != path {
				t.Fatalf("Uninstall() = %+v, %v; want removal of %s", removed, err, path)
			}
			for _, want := range compatUninstallCalls(tt.supervisor, target) {
				assertCompatCall(t, (*calls)[before:], want)
			}
			if info, ok := Status(); ok {
				t.Errorf("Status() after uninstall = %+v, true; want false", info)
			}
		})
	}
}

// All supervisor effects stay in memory; no host service commands run.
func stubCompatSupervisors(t *testing.T) (*[]svcCall, map[string]string) {
	t.Helper()
	active := true
	tasks := map[string]string{"9routerx": `C:\old\9routerx.exe`}
	calls := stubRunFunc(t, func(name string, args ...string) (string, error) {
		switch name {
		case "systemctl":
			if slices.Contains(args, "stop") {
				active = false
			}
			if slices.Contains(args, "start") || slices.Contains(args, "restart") {
				active = true
			}
			if slices.Contains(args, "is-active") && !active {
				return "inactive", errors.New("inactive")
			}
		case "launchctl":
			return "com.9routerx.gateway", nil
		case "rc-service":
			return "status: started", nil
		case "sv":
			return "run: 9routerx: (pid 1) 0s", nil
		case "schtasks.exe":
			task := argAfter(args, "/tn")
			if slices.Contains(args, "/query") {
				if _, ok := tasks[task]; !ok {
					return "", errors.New("task not found")
				}
				return task + " Ready", nil
			}
			if slices.Contains(args, "/create") {
				tasks[task] = argAfter(args, "/tr")
			}
			if slices.Contains(args, "/delete") {
				delete(tasks, task)
			}
		case "powershell.exe":
			return "4", nil
		}
		return "", nil
	})
	return calls, tasks
}

func compatControlCalls(command, target, op string) []svcCall {
	switch command {
	case "systemctl":
		return []svcCall{{command, []string{"--user", op, target}}}
	case "rc-service":
		return []svcCall{{command, []string{target, op}}}
	case "sv":
		return []svcCall{{command, []string{op, target}}}
	case "launchctl":
		load := svcCall{command, []string{"load", "-w", target}}
		unload := svcCall{command, []string{"unload", target}}
		if op == "start" {
			return []svcCall{load}
		}
		if op == "stop" {
			return []svcCall{unload}
		}
		return []svcCall{unload, load}
	default:
		start := svcCall{command, []string{"/run", "/tn", target}}
		stop := svcCall{command, []string{"/end", "/tn", target}}
		if op == "start" {
			return []svcCall{start}
		}
		if op == "stop" {
			return []svcCall{stop}
		}
		return []svcCall{stop, start}
	}
}

func compatUninstallCalls(command, target string) []svcCall {
	switch command {
	case "systemctl":
		return []svcCall{{command, []string{"--user", "disable", "--now", target}}}
	case "launchctl":
		return []svcCall{{command, []string{"unload", "-w", target}}}
	case "rc-service":
		return []svcCall{{command, []string{target, "stop"}}, {"rc-update", []string{"del", target, "default"}}}
	case "sv":
		return []svcCall{{command, []string{"stop", target}}}
	default:
		return []svcCall{{command, []string{"/end", "/tn", target}}, {command, []string{"/delete", "/tn", target, "/f"}}}
	}
}

func assertCompatCall(t *testing.T, calls []svcCall, want svcCall) {
	t.Helper()
	for _, call := range calls {
		if call.name == want.name && slices.Equal(call.args, want.args) {
			return
		}
	}
	t.Errorf("calls = %v, want exact call %v", calls, want)
}
