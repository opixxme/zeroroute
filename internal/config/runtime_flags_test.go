// 9RouterX — this file is part of a port maintained by https://github.com/yanstd888/ — https://t.me/aiclub_id
// ZRouterX — fork of 9RouterX by yanstd888 (https://github.com/yanstd888/9routerx), maintained by zaiyin (https://github.com/zaiyin/zrouterx)
package config

import (
	"os"
	"path/filepath"
	"testing"
)

func TestZeroRouteFlagPrecedence(t *testing.T) {
	t.Setenv("ZEROROUTE_ENABLE_A2A", "false")
	t.Setenv("ZROUTERX_ENABLE_A2A", "true")
	if runtimeFlag(NewViper(), "ZROUTERX_ENABLE_A2A", "ROUTERX_ENABLE_A2A") {
		t.Fatal("explicit ZeroRoute false must override legacy true")
	}
}

func TestRuntimeFlagAliases(t *testing.T) {
	flags := []struct {
		name string
		get  func(*Config) bool
	}{
		{"ENABLE_A2A", func(c *Config) bool { return c.EnableA2A }},
		{"TLS_STEALTH", func(c *Config) bool { return c.EnableTLSStealth }},
	}
	tests := []struct {
		name        string
		env         [3]string
		file        [3]string
		wantEnabled bool
	}{
		{name: "off by default"},
		{name: "canonical env", env: [3]string{"true"}, wantEnabled: true},
		{name: "prefork env", env: [3]string{"", "true"}, wantEnabled: true},
		{name: "original env", env: [3]string{"", "", "true"}, wantEnabled: true},
		{name: "canonical false wins", env: [3]string{"false", "true", "true"}},
		{name: "canonical zero wins", env: [3]string{"0", "true", "true"}},
		{name: "prefork false wins original", env: [3]string{"", "false", "true"}},
		{name: "invalid canonical retains Viper false", env: [3]string{"yes", "true", "true"}},
		{name: "canonical file only", file: [3]string{"true"}, wantEnabled: true},
		{name: "prefork file only", file: [3]string{"", "true"}, wantEnabled: true},
		{name: "original file only", file: [3]string{"", "", "true"}, wantEnabled: true},
		{name: "canonical file false wins", file: [3]string{"false", "true", "true"}},
		{name: "canonical file zero wins", file: [3]string{"0", "true", "true"}},
		{name: "prefork file false wins original", file: [3]string{"", "false", "true"}},
		{name: "canonical env overrides original file", env: [3]string{"false"}, file: [3]string{"", "", "true"}},
		{name: "prefork env overrides canonical file", env: [3]string{"", "false"}, file: [3]string{"true"}},
		{name: "original true env overrides canonical false file", env: [3]string{"", "", "true"}, file: [3]string{"false"}, wantEnabled: true},
		{name: "original env overrides canonical file", env: [3]string{"", "", "false"}, file: [3]string{"true"}},
		{name: "original env overrides original file", env: [3]string{"", "", "true"}, file: [3]string{"", "", "false"}, wantEnabled: true},
	}

	for _, flag := range flags {
		t.Run(flag.name, func(t *testing.T) {
			t.Setenv("ZEROROUTE_"+flag.name, "")
			keys := [3]string{"ZROUTERX_" + flag.name, "9ROUTERX_" + flag.name, "ROUTERX_" + flag.name}
			for _, tt := range tests {
				t.Run(tt.name, func(t *testing.T) {
					dir := t.TempDir()
					t.Setenv("DATA_DIR", dir)
					t.Setenv("JWT_SECRET", "runtime-flags-test-secret")
					content := "ZROUTERX_A2A_TOKEN=file-only-a2a-token\nZROUTERX_MCP_TOKEN=file-only-mcp-token\n"
					for i, key := range keys {
						t.Setenv(key, tt.env[i])
						content += key + "=" + tt.file[i] + "\n"
					}
					for _, key := range []string{"ZROUTERX_A2A_TOKEN", "ZROUTERX_MCP_TOKEN"} {
						t.Setenv(key, "")
					}
					writeDotEnv(t, dir, content)

					cfg := LoadConfigFromViper(NewViperWithFile(filepath.Join(dir, ".env")))
					if got := flag.get(cfg); got != tt.wantEnabled {
						t.Errorf("flag = %v, want %v", got, tt.wantEnabled)
					}
					for i, key := range keys {
						if got := os.Getenv(key); got != tt.env[i] {
							t.Errorf("config exported %s = %q, want unchanged %q", key, got, tt.env[i])
						}
					}
					for _, key := range []string{"ZROUTERX_A2A_TOKEN", "ZROUTERX_MCP_TOKEN"} {
						if os.Getenv(key) != "" {
							t.Errorf("config exported file-only %s", key)
						}
					}
				})
			}
		})
	}
}
