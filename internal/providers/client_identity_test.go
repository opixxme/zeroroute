// 9RouterX — all source code port and modification by https://github.com/yanstd888/ — https://t.me/aiclub_id
// ZRouterX — fork of 9RouterX by yanstd888 (https://github.com/yanstd888/9routerx), maintained by zaiyin (https://github.com/zaiyin/zrouterx)
package providers

import (
	"os"
	"strings"
	"testing"
)

// TestClientIdentitiesMeetUpstreamMinimums pins the two identity floors that
// upstream's proxies enforce outright. cli-chat-proxy.grok.com refuses a
// grok-shell identity below 1.0.13 with HTTP 426 before the request is routed,
// and the codex backend gates newer models on a CLI version it recognises.
//
// Both constants used to be literals scattered across six files (0.2.99 and
// 0.2.93), which is how grok-cli ended up serving an identity its own proxy
// rejects. Asserting the floor here means the next bump that regresses fails
// in unit tests instead of in production.
func TestClientIdentitiesMeetUpstreamMinimums(t *testing.T) {
	tests := []struct {
		name    string
		version string
		minimum string
	}{
		{name: "grok-cli", version: GrokCLIVersion, minimum: GrokCLIMinimumVersion},
		{name: "codex", version: CodexCLIVersion, minimum: "0.155.0"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			if compareVersions(tt.version, tt.minimum) < 0 {
				t.Fatalf("%s identity %q is below the %q minimum its proxy enforces", tt.name, tt.version, tt.minimum)
			}
		})
	}
}

// TestClientIdentityHeadersAreInternallyConsistent guards the other half of the
// contract: every header is derived from the one version literal. A header that
// still spells the version out would drift on the next bump, which is exactly
// how two different versions ended up shipping in one build.
func TestClientIdentityHeadersAreInternallyConsistent(t *testing.T) {
	tests := []struct {
		name   string
		header string
		want   string
	}{
		{name: "codex user-agent", header: CodexCLIUserAgent, want: "codex_cli_rs/" + CodexCLIVersion},
		{name: "codex version header", header: CodexCLIVersionHeader, want: CodexCLIVersion},
		{name: "grok user-agent", header: GrokCLIUserAgent, want: "grok-shell/" + GrokCLIVersion + " (linux; x86_64)"},
		{name: "grok pager user-agent", header: GrokCLIPagerUserAgent, want: "grok-pager/" + GrokCLIVersion + " grok-shell/" + GrokCLIVersion + " (linux; x86_64)"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			if tt.header != tt.want {
				t.Errorf("header = %q, want %q", tt.header, tt.want)
			}
			if !strings.Contains(tt.header, GrokCLIVersion) && !strings.Contains(tt.header, CodexCLIVersion) {
				t.Errorf("header %q carries no version literal, so it will not move on the next bump", tt.header)
			}
		})
	}
}

// TestCodexStaticHeadersCarryVersion is the client-visible half: the codex
// backend reads the `version` header next to the User-Agent, and omitting it
// is what leaves newer models gated (upstream decolua/9router ca6e8407).
func TestCodexStaticHeadersCarryVersion(t *testing.T) {
	cfg, ok := KnownProviders["codex"]
	if !ok {
		t.Fatal("codex provider is missing from KnownProviders")
	}
	if got := cfg.StaticHeaders["User-Agent"]; got != CodexCLIUserAgent {
		t.Errorf("codex User-Agent = %q, want %q", got, CodexCLIUserAgent)
	}
	if got := cfg.StaticHeaders["version"]; got != CodexCLIVersionHeader {
		t.Errorf("codex version header = %q, want %q", got, CodexCLIVersionHeader)
	}
	if cfg.StaticHeaders["originator"] != "codex_cli_rs" {
		t.Errorf("codex originator = %q, want codex_cli_rs", cfg.StaticHeaders["originator"])
	}
}

// TestResolveGrokCLIVersionEnv pins the GROK_CLI_VERSION startup override
// (VansRouter): a newer shipped identity is honoured, while an unset, broken
// or below-minimum value keeps the default instead of serving an identity
// cli-chat-proxy refuses with HTTP 426.
func TestResolveGrokCLIVersionEnv(t *testing.T) {
	tests := []struct {
		name string
		env  string
		set  bool
		want string
	}{
		{name: "unset keeps default", set: false, want: defaultGrokCLIVersion},
		{name: "empty keeps default", env: "", set: true, want: defaultGrokCLIVersion},
		{name: "newer version honoured", env: "1.0.50", set: true, want: "1.0.50"},
		{name: "minimum accepted", env: GrokCLIMinimumVersion, set: true, want: GrokCLIMinimumVersion},
		{name: "below minimum falls back", env: "1.0.12", set: true, want: defaultGrokCLIVersion},
		{name: "garbage falls back", env: "latest", set: true, want: defaultGrokCLIVersion},
		{name: "trailing suffix falls back", env: "1.0.44-beta", set: true, want: defaultGrokCLIVersion},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			if tt.set {
				t.Setenv("GROK_CLI_VERSION", tt.env)
			} else if err := os.Unsetenv("GROK_CLI_VERSION"); err != nil {
				t.Fatalf("Unsetenv: %v", err)
			}
			if got := resolveGrokCLIVersion(); got != tt.want {
				t.Errorf("resolveGrokCLIVersion() = %q, want %q", got, tt.want)
			}
		})
	}
}
