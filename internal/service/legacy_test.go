// 9RouterX — ported & modified by https://github.com/yanstd888/ — https://t.me/aiclub_id
// ZRouterX — fork of 9RouterX by yanstd888 (https://github.com/yanstd888/9routerx), maintained by zaiyin (https://github.com/zaiyin/zrouterx)
package service

import (
	"encoding/json"
	"fmt"
	"runtime"
	"slices"
	"strings"
	"testing"

	"zrouterx/proxy/internal/daemon"
)

func TestLegacyPathMatching(t *testing.T) {
	p := daemon.ProcessInfo{Executable: "C:/node/node.exe", CommandLine: `"C:/node/node.exe" "C:/apps/9router/server.js"`}
	for _, tc := range []struct {
		command string
		want    bool
	}{
		{`"C:/node/node.exe" "C:/apps/9router/server.js"`, true},
		{`"C:\node\node.exe" "C:\apps\9router\server.js"`, true},
		{`C:/node/node.exe C:/other/app.js`, false},
		{`C:/node/node.exe`, false},
		{`C:/apps/zrouterx/server.js`, false},
		{`C:/apps/9routerx/server.js`, false},
		{`C:/apps/9router/server.js.bak`, false},
		{`C:/node/node.exe C:/apps/9router/server.js && C:/foreign.exe`, false},
		{`C:/node/node.exe C:/apps/9router/server.js &`, true},
		{"C:/node/node.exe C:/apps/9router/server.js\nC:/foreign.exe", false},
		{`C:/apps/9router/server.js --tag=zrouterx`, false},
		{`C:/apps/9router/server.js --tag=9routerx`, false},
		{`C:/apps/9router/server.js --tag=ZRoUtErX`, false},
		{`C:/apps/9router/server.js --tag=9RoUtErX`, false},
		{`C:/apps/9router/server.js C:/apps/zrouterx/server.js`, false},
		{`C:/apps/9router/server.js C:/apps/9routerx/server.js`, false},
	} {
		t.Run(tc.command, func(t *testing.T) {
			if got := MatchLegacyCommand(tc.command, p); got != tc.want {
				t.Fatalf("match=%v, want %v", got, tc.want)
			}
		})
	}
}

func TestLegacyPathsExcludeRouterX(t *testing.T) {
	for _, tc := range []struct {
		name    string
		process daemon.ProcessInfo
		want    []string
	}{
		{"legacy executable", daemon.ProcessInfo{Executable: "/opt/9router/server.js"}, []string{"/opt/9router/server.js"}},
		{"quoted legacy command path", daemon.ProcessInfo{CommandLine: `node "/opt/9router/server.js"`}, []string{"/opt/9router/server.js"}},
		{"generic node executable", daemon.ProcessInfo{Executable: "/usr/bin/node"}, nil},
		{"relative legacy path", daemon.ProcessInfo{CommandLine: "node 9router/server.js"}, nil},
		{"current executable", daemon.ProcessInfo{Executable: "/opt/zrouterx/9router/server.js"}, nil},
		{"historical executable", daemon.ProcessInfo{Executable: "/opt/9routerx/server.js"}, nil},
		{"current command path", daemon.ProcessInfo{CommandLine: "node /opt/zrouterx/9router/server.js"}, nil},
		{"historical command path", daemon.ProcessInfo{CommandLine: "node /opt/9routerx/server.js"}, nil},
		{"mixed case current path", daemon.ProcessInfo{CommandLine: "node /opt/ZRoUtErX/9router/server.js"}, nil},
		{"mixed case historical path", daemon.ProcessInfo{CommandLine: "node /opt/9RoUtErX/server.js"}, nil},
		{"mixed paths retain only legacy", daemon.ProcessInfo{CommandLine: "node /opt/9router/server.js /opt/zrouterx/9router/server.js /opt/9routerx/server.js"}, []string{"/opt/9router/server.js"}},
	} {
		t.Run(tc.name, func(t *testing.T) {
			if got := legacyPaths(tc.process); !slices.Equal(got, tc.want) {
				t.Fatalf("legacyPaths(%+v) = %v, want %v", tc.process, got, tc.want)
			}
		})
	}
}

func TestLegacyPM2EntriesExcludeRouterX(t *testing.T) {
	for _, tc := range []struct {
		name    string
		id      string
		appName string
		want    bool
	}{
		{"legacy name", "7", "9router", true},
		{"unrelated name", "7", "old-router", true},
		{"zero ID", "0", "old-router", true},
		{"current name", "7", "zrouterx", false},
		{"historical name", "7", "9routerx", false},
		{"current name marker", "7", "worker-zrouterx-old", false},
		{"historical name marker", "7", "worker-9routerx-old", false},
		{"mixed case current name", "7", "ZRoUtErX", false},
		{"mixed case historical name", "7", "9RoUtErX", false},
		{"missing ID", "null", "old-router", false},
		{"negative ID", "-1", "old-router", false},
	} {
		t.Run(tc.name, func(t *testing.T) {
			out := fmt.Sprintf(`[{"pm_id":%s,"name":%q,"pm2_env":{"pm_exec_path":"/opt/9router/server.js"}}]`, tc.id, tc.appName)
			entries, warnings := parseLegacyPM2Entries(out)
			if len(warnings) != 0 {
				t.Fatalf("unexpected warnings: %v", warnings)
			}
			var want []LegacyEntry
			if tc.want {
				want = []LegacyEntry{{Kind: LegacyPM2, Name: tc.id, Command: "/opt/9router/server.js", Snapshot: tc.id + ":" + tc.appName + ":/opt/9router/server.js"}}
			}
			if !slices.Equal(entries, want) {
				t.Fatalf("parseLegacyPM2Entries() = %+v, want %+v", entries, want)
			}
		})
	}
}

func TestLegacyPM2EntriesParsing(t *testing.T) {
	for _, tc := range []struct {
		name        string
		out         string
		wantWarning bool
	}{
		{"empty list", `[]`, false},
		{"null list", `null`, false},
		{"empty output", "", true},
		{"malformed JSON", `[`, true},
		{"wrong JSON shape", `{}`, true},
	} {
		t.Run(tc.name, func(t *testing.T) {
			entries, warnings := parseLegacyPM2Entries(tc.out)
			if len(entries) != 0 || (len(warnings) != 0) != tc.wantWarning {
				t.Fatalf("entries=%+v warnings=%v, wantWarning=%v", entries, warnings, tc.wantWarning)
			}
			if tc.wantWarning && (len(warnings) != 1 || !strings.HasPrefix(warnings[0], "pm2 jlist: ")) {
				t.Fatalf("unexpected parse warning: %v", warnings)
			}
		})
	}
}

func TestLegacyUnknownPathRefusesAction(t *testing.T) {
	before := legacyCommand
	defer func() { legacyCommand = before }()
	called := false
	legacyCommand = func(string, ...string) (string, error) { called = true; return "", nil }
	err := DisableLegacy(LegacyEntry{Kind: LegacyTask, Name: "foreign", Command: "node.exe"}, daemon.ProcessInfo{Executable: "node.exe"})
	if err == nil || called {
		t.Fatalf("err=%v called=%v", err, called)
	}
}
func TestWindowsLegacyReadOnlyThenChangedEntryRefused(t *testing.T) {
	if runtime.GOOS != "windows" {
		t.Skip("Windows discovery")
	}
	before := legacyCommand
	defer func() { legacyCommand = before }()
	p := daemon.ProcessInfo{PID: 123, CommandLine: `C:/node/node.exe C:/apps/9router/server.js`}
	e := LegacyEntry{Kind: LegacyTask, Name: "old-router", Command: p.CommandLine, Snapshot: "old XML"}
	writes := 0
	legacyCommand = func(name string, args ...string) (string, error) {
		if name != "powershell.exe" {
			return "", fmt.Errorf("unexpected helper %s", name)
		}
		if strings.Contains(strings.Join(args, " "), "/disable") {
			writes++
		}
		// A matching command but changed XML must not pass the second scan.
		e.Snapshot = "changed XML"
		b, _ := json.Marshal(struct {
			Entries  []LegacyEntry
			Warnings []string
		}{Entries: []LegacyEntry{e}})
		return string(b), nil
	}
	if err := DisableLegacy(LegacyEntry{Kind: LegacyTask, Name: e.Name, Command: e.Command, Snapshot: "old XML"}, p); err == nil {
		t.Fatal("stale snapshot accepted")
	}
	if writes != 0 {
		t.Fatal("wrote before validation")
	}
}
func TestRefuseHKLMWithoutProvenScope(t *testing.T) {
	p := daemon.ProcessInfo{CommandLine: `node.exe C:/apps/9router/server.js`}
	e := LegacyEntry{Kind: LegacyRegistry, Name: "old", Path: `HKLM\Software\Microsoft\Windows\CurrentVersion\Run`, Command: p.CommandLine}
	if err := DisableLegacy(e, p); err == nil || !strings.Contains(err.Error(), "proven system scope") {
		t.Fatalf("unproven HKLM write: %v", err)
	}
}

func TestWindowsHKLMScopeAndReadOnlyDiscovery(t *testing.T) {
	if runtime.GOOS != "windows" {
		t.Skip("Windows discovery")
	}
	before := legacyCommand
	defer func() { legacyCommand = before }()
	for _, scope := range []bool{false, true} {
		legacyCommand = func(name string, args ...string) (string, error) {
			script := strings.Join(args, " ")
			if !strings.Contains(script, fmt.Sprintf("$systemScope=$%t", scope)) {
				t.Fatal("missing proven scope")
			}
			for _, mutation := range []string{"Remove-Item", "Set-ItemProperty", "Stop-Process", "Unregister-ScheduledTask"} {
				if strings.Contains(script, mutation) {
					t.Fatal("enumeration mutated state")
				}
			}
			return `{"Entries":[],"Warnings":[]}`, nil
		}
		entries, warnings := discoverWindowsLegacy(daemon.ProcessInfo{PID: 123, SystemScope: scope})
		if len(entries) != 0 || len(warnings) != 0 {
			t.Fatalf("%v %v", entries, warnings)
		}
	}
}
