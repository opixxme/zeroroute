// 9RouterX — all source code port and modification by https://github.com/yanstd888/ — https://t.me/aiclub_id
// ZRouterX — fork of 9RouterX by yanstd888 (https://github.com/yanstd888/9routerx), maintained by zaiyin (https://github.com/zaiyin/zrouterx)
package providers

import (
	"os"
	"strconv"
	"strings"
)

// Upstream ships one version constant per client family and derives every
// identity header from it (open-sse/providers/registry/codex.js CODEX_CLI_VERSION,
// open-sse/config/grokCli.js GROK_CLI_VERSION). These are the same two values,
// so the Go port has exactly one literal per family instead of one per call
// site — the previous layout hardcoded "0.2.99" and "0.2.93" in six files,
// which is how the grok-cli proxy ended up rejecting every request with
// HTTP 426 once cli-chat-proxy required 1.0.13.
const (
	// CodexCLIVersion is the codex CLI identity OpenAI's backend sees.
	// The backend rejects 0.159.0 identities with HTTP 400, so this tracks
	// the Codex CLI release the backend currently accepts (9capn v0.5.119).
	CodexCLIVersion = "0.167.1"
	// CodexCLIUserAgent is the User-Agent header the codex backend expects.
	CodexCLIUserAgent = "codex_cli_rs/" + CodexCLIVersion
	// CodexCLIVersionHeader carries the same value in the `version` header,
	// which upstream sends alongside the User-Agent. Omitting it is what
	// leaves newer Codex models gated (upstream decolua/9router ca6e8407).
	CodexCLIVersionHeader = CodexCLIVersion
)

// GrokCLIMinimumVersion is the floor cli-chat-proxy.grok.com enforces: any
// identity below it is refused with HTTP 426. It stays a constant beside the
// shipped version so a bump that reintroduces an older identity fails
// loudly instead of at runtime against the proxy.
const GrokCLIMinimumVersion = "1.0.13"

// defaultGrokCLIVersion is the shipped grok identity, used when
// GROK_CLI_VERSION is unset, unparsable, or below GrokCLIMinimumVersion.
const defaultGrokCLIVersion = "1.0.44"

// The grok family are vars, not consts, because the shipped version is
// overridable at startup through GROK_CLI_VERSION (VansRouter): operators
// tracking a newer grok CLI release set the env var instead of waiting for
// a gateway release. Every derived identity is built from the resolved
// version in the same var block, so the User-Agents always match the
// version the proxy actually sees.
var (
	// GrokCLIVersion is the @xai-official/grok identity
	// cli-chat-proxy.grok.com validates; anything below
	// GrokCLIMinimumVersion is refused with HTTP 426.
	GrokCLIVersion = resolveGrokCLIVersion()
	// GrokCLIUserAgent is the inference-path identity (grok-shell).
	GrokCLIUserAgent = "grok-shell/" + GrokCLIVersion + " (linux; x86_64)"
	// GrokCLIPagerUserAgent is the billing/probe identity. Upstream keeps a
	// separate pager UA because those calls go through the pager client, not
	// the inference one (open-sse/config/grokCli.js GROK_CLI_PAGER_USER_AGENT).
	GrokCLIPagerUserAgent = "grok-pager/" + GrokCLIVersion + " grok-shell/" + GrokCLIVersion + " (linux; x86_64)"
)

const (

	// GrokCLIClientIdentifier is the x-grok-client-identifier sent by the
	// inference path; the pager paths below use GrokCLIPagerIdentifier.
	GrokCLIClientIdentifier = "grok-shell"
	// GrokCLIPagerIdentifier is the identifier the probe and OAuth paths send.
	GrokCLIPagerIdentifier = "grok-pager"

	// Antigravity client identifiers. Google Cloud Code upstream requires the 'cli'
	// flavor for Gemini 4 Argon tiered models (the 'ide' flavor receives HTTP 404).
	AntigravityCLIVersion   = "1.4.0"
	AntigravityIDEVersion   = "2.23.0"
	AntigravityCLIUserAgent = "antigravity/cli/" + AntigravityCLIVersion + " (aidev_client; os_type=windows; arch=amd64; cl=1000494485; auth_method=consumer)"
	AntigravityIDEUserAgent = AntigravityCLIUserAgent

	// AntigravityImageIDEVersion is the IDE version the image path presents,
	// matching the 9Router reference (ANTIGRAVITY_IDE_VERSION = "2.33.0").
	// It is separate from AntigravityIDEVersion because the chat path
	// deliberately keeps the CLI flavor (see above), while the reference
	// image executor presents the IDE flavor.
	AntigravityImageIDEVersion = "2.33.0"
	// AntigravityImageUserAgent is the image-path User-Agent, built the same
	// way as the reference buildAntigravityUserAgent:
	// "antigravity/<version> darwin/arm64".
	AntigravityImageUserAgent = "antigravity/" + AntigravityImageIDEVersion + " darwin/arm64"
)

// resolveGrokCLIVersion reads the GROK_CLI_VERSION startup override
// (VansRouter). An empty value keeps the shipped default; a value that does
// not parse as a dotted numeric version, or that falls below
// GrokCLIMinimumVersion, also keeps the default — a too-old identity would
// be refused with HTTP 426 by cli-chat-proxy, so silently serving it helps
// nobody. The fallback is deliberate and silent: this runs at package init,
// before any logger is configured, and the shipped default is always a
// working identity.
func resolveGrokCLIVersion() string {
	raw := strings.TrimSpace(os.Getenv("GROK_CLI_VERSION"))
	if raw == "" {
		return defaultGrokCLIVersion
	}
	if !validGrokCLIVersion(raw) || compareVersions(raw, GrokCLIMinimumVersion) < 0 {
		return defaultGrokCLIVersion
	}
	return raw
}

// validGrokCLIVersion reports whether v is a dotted numeric version such as
// "1.0.44" (two or more numeric segments, no suffix).
func validGrokCLIVersion(v string) bool {
	parts := strings.Split(v, ".")
	if len(parts) < 2 {
		return false
	}
	for _, p := range parts {
		if p == "" {
			return false
		}
		if _, err := strconv.Atoi(p); err != nil {
			return false
		}
	}
	return true
}

// compareVersions orders dotted numeric segments ("1.0.44" against "1.0.13").
// strconv cannot do this — these are four-segment versions, not floats — and
// the proxy compares them the same way, segment by segment.
func compareVersions(a, b string) int {
	as, bs := strings.Split(a, "."), strings.Split(b, ".")
	for i := 0; i < len(as) || i < len(bs); i++ {
		av, bv := versionSegment(as, i), versionSegment(bs, i)
		if av != bv {
			if av < bv {
				return -1
			}
			return 1
		}
	}
	return 0
}

// versionSegment reads one numeric segment, treating anything unparseable or
// absent as 0 so a short version like "1.0" does not sort above "1.0.1".
func versionSegment(parts []string, i int) int {
	if i >= len(parts) {
		return 0
	}
	n, err := strconv.Atoi(parts[i])
	if err != nil {
		return 0
	}
	return n
}
