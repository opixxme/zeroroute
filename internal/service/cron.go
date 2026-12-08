// 9RouterX — derived from the work of https://github.com/yanstd888/ — port and modifications by the maintainers — https://t.me/aiclub_id
// ZRouterX — fork of 9RouterX by yanstd888 (https://github.com/yanstd888/9routerx), maintained by zaiyin (https://github.com/zaiyin/zrouterx)
package service

import (
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"slices"
	"strings"

	"zrouterx/proxy/internal/constants"
)

// cronMarker tags the @reboot line this package owns, so install stays
// idempotent and uninstall never touches the user's own crontab entries.
const cronMarker = "# zrouterx-autostart"

// Historical ownership tags must retain their original spelling so upgrades
// replace old @reboot lines and uninstall can still remove them.
const (
	legacy9RouterXCronMarker = "# 9routerx-autostart"
	legacyCronMarker         = "# 9router" + "-go-autostart"
)

// ownedCronLine recognizes the current and both historical ownership tags.
func ownedCronLine(line string) bool {
	return strings.Contains(line, cronMarker) ||
		strings.Contains(line, legacy9RouterXCronMarker) ||
		strings.Contains(line, legacyCronMarker)
}

// renderCronLine renders the @reboot entry: cron has no supervisor, so it
// launches the existing `start` daemon which detaches and owns its pid file.
func renderCronLine(exe string, args []string) string {
	return "@reboot " + commandLine(exe, append(slices.Clone(args), "start")) + " " + cronMarker
}

// renderAutostartDesktop renders the XDG autostart entry, a companion for
// graphical logins on distros where cron is not enabled by default. The
// ownership marker travels as a comment line so uninstall recognizes the file
// even when the binary was renamed.
func renderAutostartDesktop(exe string, args []string) string {
	return "[Desktop Entry]\n" +
		"Type=Application\n" +
		"Name=ZeroRoute gateway\n" +
		"Comment=ZeroRoute AI API proxy gateway\n" +
		"Exec=" + commandLine(exe, append(slices.Clone(args), "start")) + "\n" +
		"Terminal=false\n" +
		"X-GNOME-Autostart-enabled=true\n" +
		cronMarker + "\n"
}

func autostartDesktopPath() string {
	home, err := userHomeDir()
	if err != nil {
		return ""
	}
	// Keep the filename stable: changing it would leave the old login launcher
	// enabled alongside the new one even after the crontab line is replaced.
	return filepath.Join(home, ".config", "autostart", "9routerx.desktop")
}

func installCron(exe string, args []string) (Info, error) {
	if err := checkDesktopInstall(); err != nil {
		return Info{}, err
	}
	if err := addCronEntry(renderCronLine(exe, args)); err != nil {
		return Info{}, err
	}
	path := autostartDesktopPath()
	if path != "" {
		if err := os.MkdirAll(filepath.Dir(path), constants.FilePermDir); err == nil {
			_ = os.WriteFile(path, []byte(renderAutostartDesktop(exe, args)), constants.FilePermFile)
		}
	}
	return Info{Backend: BackendCron, Path: "crontab (@reboot)", Exec: commandLine(exe, args), Enabled: true}, nil
}

// checkDesktopInstall refuses to overwrite an unowned launcher or add one
// beside a historical filename. No entries are deleted or migrated implicitly.
func checkDesktopInstall() error {
	stable := autostartDesktopPath()
	for _, path := range ownedDesktopPaths() {
		if path == "" {
			continue
		}
		data, err := os.ReadFile(path)
		if os.IsNotExist(err) {
			continue
		}
		if err != nil {
			return fmt.Errorf("service.Install: inspect desktop entry %s: %w", path, err)
		}
		if path != stable || !ownedCronLine(string(data)) {
			return fmt.Errorf("service.Install: desktop entry already exists at %s; inspect and remove it before installing autostart", path)
		}
	}
	return nil
}

func uninstallCron() (Info, bool) {
	removedCrontab := removeCronEntry()
	desktopRemoved := removeOwnedDesktopEntry()
	if !removedCrontab && !desktopRemoved {
		return Info{}, false
	}
	return Info{Backend: BackendCron, Path: "crontab (@reboot)"}, true
}

// removeOwnedDesktopEntry deletes the autostart .desktop file, but only when
// this package wrote it, and it reports removal as the source of truth — the
// rule the launchd and OpenRC backends already follow. A file that survived
// (locked, permission denied) still fires at the next graphical login, so
// reporting it as removed told the user something untrue. Historical and
// draft-rebrand filenames are checked too, but only a marked file is owned.
func removeOwnedDesktopEntry() bool {
	removed := false
	for _, path := range ownedDesktopPaths() {
		if path == "" {
			continue
		}
		if _, err := os.Stat(path); err != nil {
			continue
		}
		data, err := os.ReadFile(path)
		if err != nil || !ownedCronLine(string(data)) {
			// Not written by this package, or unreadable: leave the user's own
			// autostart entry alone.
			continue
		}
		if remove(path) == nil {
			removed = true
		}
	}
	return removed
}

// ownedDesktopPaths lists the autostart .desktop files this package may have
// written: the stable 9RouterX name, the draft rebrand, and the Go port name.
func ownedDesktopPaths() []string {
	paths := []string{autostartDesktopPath()}
	if home, err := userHomeDir(); err == nil {
		paths = append(paths,
			filepath.Join(home, ".config", "autostart", "zrouterx.desktop"),
			filepath.Join(home, ".config", "autostart", "9router-go.desktop"),
		)
	}
	return paths
}

func statusCron() (Info, bool) {
	if cronEntryPresent() {
		return Info{Backend: BackendCron, Path: "crontab (@reboot)", Enabled: true}, true
	}
	for _, path := range ownedDesktopPaths() {
		if path == "" {
			continue
		}
		if data, err := os.ReadFile(path); err == nil && ownedCronLine(string(data)) {
			return Info{Backend: BackendCron, Path: path, Enabled: true}, true
		}
	}
	return Info{}, false
}

// readCrontab and writeCrontab shell out to the real crontab(1). They are vars
// so tests can drive the cron backend without a crontab binary present.
var (
	readCrontab = func() string {
		cmd := exec.Command("crontab", "-l")
		out, err := cmd.Output()
		if err != nil {
			return ""
		}
		return string(out)
	}
	writeCrontab = func(content string) error {
		cmd := exec.Command("crontab", "-")
		cmd.Stdin = strings.NewReader(content)
		if out, err := cmd.CombinedOutput(); err != nil {
			return fmt.Errorf("service.Install: write crontab: %w: %s", err, strings.TrimSpace(string(out)))
		}
		return nil
	}
)

func cronEntryPresent() bool {
	for _, line := range strings.Split(readCrontab(), "\n") {
		if ownedCronLine(line) {
			return true
		}
	}
	return false
}

func addCronEntry(line string) error {
	existing := readCrontab()
	// Strip all owned tags before appending, even if the new line is already
	// present: a mixed old/new crontab must not retain a competing launcher.
	stripped, _ := stripCronEntries(existing)
	merged, _ := mergeCronEntry(stripped, line)
	if merged == existing {
		return nil
	}
	return writeCrontab(merged)
}

// mergeCronEntry appends line to the crontab content unless the exact line is
// already present. It reports whether the entry already existed.
func mergeCronEntry(existing, line string) (string, bool) {
	for _, l := range strings.Split(existing, "\n") {
		if strings.TrimSpace(l) == strings.TrimSpace(line) {
			return existing, true
		}
	}
	content := strings.TrimRight(existing, "\n")
	if content != "" {
		content += "\n"
	}
	return content + line + "\n", false
}

func removeCronEntry() bool {
	existing := readCrontab()
	if existing == "" {
		return false
	}
	content, removed := stripCronEntries(existing)
	if !removed {
		return false
	}
	if err := writeCrontab(content); err != nil {
		return false
	}
	return true
}

// stripCronEntries removes every line this package owns from the crontab
// content, preserving the user's own entries byte for byte. Lines tagged with
// the pre-rename marker count as owned, so an uninstall reaches installs that
// predate the ZRouterX rename.
func stripCronEntries(existing string) (string, bool) {
	kept := []string{}
	removed := false
	for _, l := range strings.Split(existing, "\n") {
		if ownedCronLine(l) {
			removed = true
			continue
		}
		kept = append(kept, l)
	}
	if !removed {
		return existing, false
	}
	content := strings.TrimRight(strings.Join(kept, "\n"), "\n")
	if content != "" {
		content += "\n"
	}
	return content, true
}
