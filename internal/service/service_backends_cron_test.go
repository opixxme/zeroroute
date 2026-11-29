// 9RouterX — source port and modifications by https://github.com/yanstd888/ — https://t.me/aiclub_id
// ZRouterX — fork of 9RouterX by yanstd888 (https://github.com/yanstd888/9routerx), maintained by zaiyin (https://github.com/zaiyin/zrouterx)
package service

import (
	"errors"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
)

func TestInstallCronWritesEntryAndDesktopFile(t *testing.T) {
	home := setHome(t)
	crontab := stubCrontab(t, "")
	stubRun(t)

	info, err := installCron("/usr/local/bin/zrouterx", []string{"--rtk=true"})
	if err != nil {
		t.Fatalf("installCron() error = %v", err)
	}
	if info.Backend != BackendCron || !info.Enabled {
		t.Errorf("Info = %+v, want enabled cron", info)
	}
	if !strings.Contains(*crontab, cronMarker) || !strings.Contains(*crontab, "@reboot") {
		t.Errorf("crontab = %q, want an @reboot entry carrying the marker", *crontab)
	}
	desktop := filepath.Join(home, ".config", "autostart", "9routerx.desktop")
	if !fileExists(desktop) {
		t.Fatalf("autostart desktop entry not written to %s", desktop)
	}
}

func TestInstallCronIsIdempotent(t *testing.T) {
	setHome(t)
	line := renderCronLine("/usr/local/bin/zrouterx", nil)
	crontab := stubCrontab(t, "0 * * * * /usr/bin/backup\n"+line+"\n")
	stubRun(t)

	if _, err := installCron("/usr/local/bin/zrouterx", nil); err != nil {
		t.Fatalf("installCron() error = %v", err)
	}
	if strings.Count(*crontab, cronMarker) != 1 {
		t.Errorf("crontab has %d owned lines, want exactly 1:\n%s", strings.Count(*crontab, cronMarker), *crontab)
	}
	if !strings.Contains(*crontab, "/usr/bin/backup") {
		t.Errorf("install dropped the user's own entry:\n%s", *crontab)
	}
}

func TestInstallCronMigratesLegacyMarker(t *testing.T) {
	setHome(t)
	// A pre-rename install carries the old ownership tag. Installing again must
	// replace that line, not add a second @reboot that fights it for the port.
	legacy := "@reboot /usr/local/bin/9router" + "-go start # 9router" + "-go-autostart"
	crontab := stubCrontab(t, "0 * * * * /usr/bin/backup\n"+legacy+"\n")
	stubRun(t)

	if _, err := installCron("/usr/local/bin/zrouterx", nil); err != nil {
		t.Fatalf("installCron() error = %v", err)
	}
	if strings.Contains(*crontab, legacyCronMarker) {
		t.Errorf("crontab still carries the legacy entry:\n%s", *crontab)
	}
	if strings.Count(*crontab, "@reboot") != 1 {
		t.Errorf("crontab has %d @reboot lines, want exactly 1:\n%s", strings.Count(*crontab, "@reboot"), *crontab)
	}
	if !strings.Contains(*crontab, "/usr/bin/backup") {
		t.Errorf("install dropped the user's own entry:\n%s", *crontab)
	}
}

func TestUninstallCronRemovesLegacyMarker(t *testing.T) {
	setHome(t)
	legacy := "@reboot /usr/local/bin/9router" + "-go start # 9router" + "-go-autostart"
	crontab := stubCrontab(t, "0 * * * * /usr/bin/backup\n"+legacy+"\n")
	stubRun(t)

	if _, ok := uninstallCron(); !ok {
		t.Fatal("uninstallCron() ok = false with a legacy owned line, want true")
	}
	if strings.Contains(*crontab, legacyCronMarker) {
		t.Errorf("uninstall left the legacy @reboot line:\n%s", *crontab)
	}
	if !strings.Contains(*crontab, "/usr/bin/backup") {
		t.Errorf("uninstall dropped the user's own entry:\n%s", *crontab)
	}
}

func TestUninstallCronRemovesLegacyDesktopFile(t *testing.T) {
	home := setHome(t)
	stubCrontab(t, "")
	stubRun(t)
	legacy := filepath.Join(home, ".config", "autostart", "9routerx.desktop")
	writeFile(t, legacy, "[Desktop Entry]\nExec=/usr/local/bin/zrouterx start\n"+legacyCronMarker+"\n")

	if _, ok := uninstallCron(); !ok {
		t.Fatal("uninstallCron() ok = false with a legacy desktop entry, want true")
	}
	if fileExists(legacy) {
		t.Errorf("legacy desktop entry survived uninstall at %s", legacy)
	}
}

func TestInstallCronWriteFailure(t *testing.T) {
	setHome(t)
	previous := writeCrontab
	writeCrontab = func(string) error { return errors.New("crontab denied") }
	t.Cleanup(func() { writeCrontab = previous })
	stubRun(t)

	if _, err := installCron("/usr/local/bin/zrouterx", nil); err == nil {
		t.Fatal("installCron() error = nil when crontab write fails, want error")
	}
}

func TestStatusCron(t *testing.T) {
	t.Run("crontab owns an entry", func(t *testing.T) {
		setHome(t)
		stubCrontab(t, renderCronLine("/usr/local/bin/zrouterx", nil)+"\n")
		stubRun(t)

		info, ok := statusCron()
		if !ok || info.Backend != BackendCron {
			t.Fatalf("statusCron() = %+v, %v; want cron", info, ok)
		}
		if info.Path != "crontab (@reboot)" {
			t.Errorf("Info.Path = %q, want the crontab marker", info.Path)
		}
	})

	t.Run("only the desktop entry is present", func(t *testing.T) {
		home := setHome(t)
		stubCrontab(t, "")
		stubRun(t)
		desktop := filepath.Join(home, ".config", "autostart", "9routerx.desktop")
		writeFile(t, desktop, renderAutostartDesktop("/usr/local/bin/zrouterx", nil))

		info, ok := statusCron()
		if !ok || info.Path != desktop {
			t.Errorf("statusCron() = %+v, %v; want the desktop entry at %s", info, ok, desktop)
		}
	})

	t.Run("nothing installed", func(t *testing.T) {
		setHome(t)
		stubCrontab(t, "")
		stubRun(t)
		if _, ok := statusCron(); ok {
			t.Error("statusCron() ok = true with no entry, want false")
		}
	})
}

func TestUninstallCron(t *testing.T) {
	t.Run("removes the crontab entry and the desktop entry", func(t *testing.T) {
		home := setHome(t)
		crontab := stubCrontab(t, "0 * * * * /usr/bin/backup\n"+renderCronLine("/usr/local/bin/zrouterx", nil)+"\n")
		stubRun(t)
		desktop := filepath.Join(home, ".config", "autostart", "9routerx.desktop")
		writeFile(t, desktop, renderAutostartDesktop("/usr/local/bin/zrouterx", nil))

		if _, ok := uninstallCron(); !ok {
			t.Fatal("uninstallCron() = false, want true")
		}
		if strings.Contains(*crontab, cronMarker) {
			t.Errorf("crontab still owns an entry:\n%s", *crontab)
		}
		if !strings.Contains(*crontab, "/usr/bin/backup") {
			t.Errorf("uninstall dropped the user's own entry:\n%s", *crontab)
		}
		if fileExists(desktop) {
			t.Errorf("desktop entry still present at %s", desktop)
		}
	})

	t.Run("removes a foreign desktop file only when it carries the marker", func(t *testing.T) {
		home := setHome(t)
		stubCrontab(t, "")
		stubRun(t)
		desktop := filepath.Join(home, ".config", "autostart", "9routerx.desktop")
		writeFile(t, desktop, "[Desktop Entry]\nExec=someone-elses-app\n")

		if _, ok := uninstallCron(); ok {
			t.Fatal("uninstallCron() = true for a file this package does not own")
		}
		if !fileExists(desktop) {
			t.Error("uninstallCron() removed a desktop file it does not own")
		}
	})

	t.Run("nothing installed", func(t *testing.T) {
		setHome(t)
		stubCrontab(t, "")
		stubRun(t)
		if _, ok := uninstallCron(); ok {
			t.Error("uninstallCron() = true with no entry, want false")
		}
	})

	// The crontab entry is gone but the desktop entry survived: the gateway
	// would still autostart at the next graphical login.
	t.Run("a desktop entry that survives removal is not reported as uninstalled", func(t *testing.T) {
		home := setHome(t)
		stubCrontab(t, "")
		stubRun(t)
		desktop := filepath.Join(home, ".config", "autostart", "9routerx.desktop")
		writeFile(t, desktop, renderAutostartDesktop("/usr/local/bin/zrouterx", nil))
		previousRemove := remove
		remove = func(string) error { return errors.New("permission denied") }
		t.Cleanup(func() { remove = previousRemove })

		if _, ok := uninstallCron(); ok {
			t.Error("uninstallCron() = true although the desktop entry survived")
		}
		if !fileExists(desktop) {
			t.Error("test setup: the desktop entry should still be present")
		}
	})
}

// TestCronLineHasRebootSchedule pins the @reboot schedule and the trailing
// ownership marker.
func TestCronLineHasRebootSchedule(t *testing.T) {
	line := renderCronLine("/usr/local/bin/zrouterx", []string{"--rtk=true"})
	if !strings.HasPrefix(line, "@reboot ") {
		t.Fatalf("cron line = %q, want an @reboot schedule", line)
	}
	if !strings.HasSuffix(line, cronMarker) {
		t.Errorf("cron line = %q, want the ownership marker last", line)
	}
	command := strings.TrimSpace(strings.TrimSuffix(strings.TrimPrefix(line, "@reboot "), cronMarker))
	if command == "" {
		t.Fatal("cron line has an empty command")
	}
	if !strings.Contains(command, " start") {
		t.Errorf("cron command = %q, want the `start` subcommand", command)
	}
}

// TestAutostartDesktopIsAValidEntry validates the XDG autostart entry with
// desktop-file-validate where present, plus the required keys and marker.
func TestAutostartDesktopIsAValidEntry(t *testing.T) {
	entry := renderAutostartDesktop("/usr/local/bin/zrouterx", []string{"--rtk=true"})

	section, keys := parseDesktopEntry(t, entry)
	if section != "Desktop Entry" {
		t.Errorf("first section = %q, want Desktop Entry", section)
	}
	if keys["Type"] != "Application" {
		t.Errorf("Type = %q, want Application", keys["Type"])
	}
	if keys["Name"] == "" {
		t.Error("Name is required and empty")
	}
	if keys["Exec"] == "" || !strings.Contains(keys["Exec"], "start") {
		t.Errorf("Exec = %q, want the start command", keys["Exec"])
	}
	if keys["Terminal"] != "false" {
		t.Errorf("Terminal = %q, want false", keys["Terminal"])
	}
	if !strings.Contains(entry, cronMarker) {
		t.Errorf("autostart entry must carry the ownership marker as a comment:\n%s", entry)
	}

	validate, err := exec.LookPath("desktop-file-validate")
	if err != nil {
		t.Logf("desktop-file-validate not installed, structural checks only")
		return
	}
	path := filepath.Join(t.TempDir(), "zrouterx.desktop")
	if err := os.WriteFile(path, []byte(entry), 0o644); err != nil {
		t.Fatal(err)
	}
	if out, err := exec.Command(validate, path).CombinedOutput(); err != nil {
		t.Fatalf("desktop-file-validate rejected the entry: %v\n%s", err, out)
	}
}

func parseDesktopEntry(t *testing.T, data string) (string, map[string]string) {
	t.Helper()
	keys := map[string]string{}
	section := ""
	for i, raw := range strings.Split(data, "\n") {
		line := strings.TrimSpace(raw)
		if line == "" || strings.HasPrefix(line, "#") {
			continue
		}
		if strings.HasPrefix(line, "[") && strings.HasSuffix(line, "]") {
			if section == "" {
				section = strings.Trim(line, "[]")
			}
			continue
		}
		eq := strings.IndexByte(line, '=')
		if eq < 0 {
			t.Fatalf("desktop line %d is not key=value: %q", i+1, line)
		}
		keys[line[:eq]] = line[eq+1:]
	}
	return section, keys
}
