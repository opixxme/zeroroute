// 9RouterX — derived from the work of https://github.com/yanstd888/ — port and modifications by the maintainers — https://t.me/aiclub_id
// ZRouterX — fork of 9RouterX by yanstd888 (https://github.com/yanstd888/9routerx), maintained by zaiyin (https://github.com/zaiyin/zrouterx)
package media

import (
	"context"
	"errors"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestDetectAll_OneFailingDetectorIsNull(t *testing.T) {
	ctx := context.Background()
	v := "1.2.3"
	det := map[string]toolDetector{
		"ok": func(context.Context) (*cliStatus, error) {
			return &cliStatus{Installed: true, Version: &v}, nil
		},
		"bad": func(context.Context) (*cliStatus, error) {
			return nil, errors.New("boom")
		},
		"panic-tool": func(context.Context) (*cliStatus, error) {
			panic("probe threw")
		},
		"none": func(context.Context) (*cliStatus, error) {
			return &cliStatus{Installed: false}, nil
		},
	}

	res := detectAll(ctx, det)

	if res["bad"] != nil {
		t.Fatalf("failing detector should map to null, got %+v", res["bad"])
	}
	if res["panic-tool"] != nil {
		t.Fatalf("panicking detector should map to null, got %+v", res["panic-tool"])
	}
	if res["ok"] == nil || !res["ok"].Installed || res["ok"].Version == nil || *res["ok"].Version != v {
		t.Fatalf("ok tool mangled: %+v", res["ok"])
	}
	if res["none"] == nil || res["none"].Installed {
		t.Fatalf("not-installed tool mangled: %+v", res["none"])
	}
}

func TestCLIDetectors_HasAllToolIDs(t *testing.T) {
	// The tool ID set is load-bearing: it must match what the dashboard's
	// status card renders. A missing or renamed ID silently drops a card.
	want := []string{
		"claude", "codex", "opencode", "droid", "openclaw", "hermes",
		"cowork", "copilot", "cline", "kilo", "deepseek-tui", "jcode",
		"grok-build", "devin", "pi", "omp",
		"crush", "forge", "smelt", "codewhale",
	}
	m := cliDetectors()
	for _, id := range want {
		if _, ok := m[id]; !ok {
			t.Errorf("missing tool detector for %q", id)
		}
	}
	if len(m) != len(want) {
		t.Errorf("got %d detectors, want %d", len(m), len(want))
	}
}

func TestCLIDetectors_ClaudeHas9Router(t *testing.T) {
	envVars := []string{"ANTHROPIC_BASE_URL", "ZROUTERX_URL", "9ROUTERX_URL", "NINEROUTER_URL"}
	tests := []struct {
		name   string
		envVar string
		want   bool
	}{
		{"unconfigured", "", false},
		{"anthropic env", "ANTHROPIC_BASE_URL", true},
		{"canonical env", "ZROUTERX_URL", true},
		{"prefork env", "9ROUTERX_URL", true},
		{"older env", "NINEROUTER_URL", true},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			for _, envVar := range envVars {
				t.Setenv(envVar, "")
			}
			tmpHome := t.TempDir()
			t.Setenv("HOME", tmpHome)
			// Windows resolves os.UserHomeDir from USERPROFILE.
			t.Setenv("USERPROFILE", tmpHome)
			if tt.envVar != "" {
				t.Setenv(tt.envVar, "http://127.0.0.1:20130/v1")
			}
			if got := claudeHas9Router(); got != tt.want {
				t.Errorf("claudeHas9Router() = %v, want %v", got, tt.want)
			}
		})
	}
}

func TestCLIDetectors_ClaudeSavedConfigHas9Router(t *testing.T) {
	tests := []struct {
		name    string
		content string
		want    bool
	}{
		{"JSON anthropic", `{"env":{"ANTHROPIC_BASE_URL":"http://127.0.0.1:20130/v1"}}`, true},
		{"JSON canonical", `{"env":{"ZROUTERX_URL":"http://127.0.0.1:20130"}}`, true},
		{"JSON prefork", `{"env":{"9ROUTERX_URL":"http://127.0.0.1:20130"}}`, true},
		{"JSON older", `{"env":{"NINEROUTER_URL":"http://127.0.0.1:20130"}}`, true},
		// An escaped key cannot match the raw-text regex, so this pins the JSON map path.
		{"JSON escaped prefork key", `{"env":{"\u0039ROUTERX_URL":"http://127.0.0.1:20130"}}`, true},
		{"JSONC anthropic", "{\n// endpoint\n\"env\":{\"ANTHROPIC_BASE_URL\":\"http://127.0.0.1:20130/v1\",},}", true},
		{"JSONC canonical", "{\n// endpoint\n\"env\":{\"ZROUTERX_URL\":\"http://127.0.0.1:20130\",},}", true},
		{"JSONC prefork", "{\n// endpoint\n\"env\":{\"9ROUTERX_URL\":\"http://127.0.0.1:20130\",},}", true},
		{"JSONC older", "{\n// endpoint\n\"env\":{\"NINEROUTER_URL\":\"http://127.0.0.1:20130\",},}", true},
		{"empty env", `{"env":{}}`, false},
		{"empty prefork URL", `{"env":{"9ROUTERX_URL":""}}`, false},
		{"nonstring prefork URL", `{"env":{"9ROUTERX_URL":123}}`, false},
		{"unrelated URL", `{"env":{"OTHER_URL":"http://127.0.0.1:20130"}}`, false},
	}
	for _, rel := range []string{filepath.Join(".claude", "settings.json"), ".claude.json"} {
		t.Run(rel, func(t *testing.T) {
			for _, tt := range tests {
				t.Run(tt.name, func(t *testing.T) {
					for _, envVar := range []string{"ANTHROPIC_BASE_URL", "ZROUTERX_URL", "9ROUTERX_URL", "NINEROUTER_URL"} {
						t.Setenv(envVar, "")
					}
					tmpHome := t.TempDir()
					t.Setenv("HOME", tmpHome)
					t.Setenv("USERPROFILE", tmpHome)
					path := filepath.Join(tmpHome, rel)
					if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
						t.Fatal(err)
					}
					if err := os.WriteFile(path, []byte(tt.content), 0o644); err != nil {
						t.Fatal(err)
					}
					if got := claudeHas9Router(); got != tt.want {
						t.Errorf("claudeHas9Router() = %v, want %v", got, tt.want)
					}
				})
			}
		})
	}
}

func TestCLIToolsHandler_AllStatuses_CarriesHas9Router(t *testing.T) {
	t.Setenv("ANTHROPIC_BASE_URL", "http://127.0.0.1:20130/v1")
	tmpBin := t.TempDir()
	fakeClaude := filepath.Join(tmpBin, "claude")
	if err := os.WriteFile(fakeClaude, []byte("#!/bin/sh\nexit 0\n"), 0o755); err != nil {
		t.Fatal(err)
	}
	t.Setenv("PATH", tmpBin+string(os.PathListSeparator)+os.Getenv("PATH"))

	h := NewCLIToolsHandler()
	rec := httptest.NewRecorder()
	req := httptest.NewRequest(http.MethodGet, "/api/cli-tools/all-statuses", nil)
	h.HandleAllStatuses(rec, req)

	if rec.Code != http.StatusOK {
		t.Fatalf("status = %d, want 200", rec.Code)
	}
	body := rec.Body.String()
	if !strings.Contains(body, `"has9Router":true`) && !strings.Contains(body, `"has9Router": true`) {
		t.Fatalf("expected all-statuses response to carry has9Router, got %s", body)
	}

	// When binary is not on PATH (like in a CI runner) but tool is configured in env,
	// it must still report installed: true and has9Router: true.
	t.Run("without binary on PATH but configured in env", func(t *testing.T) {
		t.Setenv("PATH", t.TempDir()) // empty PATH
		t.Setenv("ANTHROPIC_BASE_URL", "http://127.0.0.1:20130/v1")
		recEmptyPath := httptest.NewRecorder()
		h.HandleAllStatuses(recEmptyPath, httptest.NewRequest(http.MethodGet, "/api/cli-tools/all-statuses", nil))
		if !strings.Contains(recEmptyPath.Body.String(), `"has9Router":true`) && !strings.Contains(recEmptyPath.Body.String(), `"has9Router": true`) {
			t.Fatalf("expected has9Router true even without binary in PATH, got %s", recEmptyPath.Body.String())
		}
	})
}
