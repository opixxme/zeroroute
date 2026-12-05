// 9RouterX — ported & modified by https://github.com/yanstd888/ — https://t.me/aiclub_id
// ZRouterX — fork of 9RouterX by yanstd888 (https://github.com/yanstd888/9routerx), maintained by zaiyin (https://github.com/zaiyin/zrouterx)
package executor

import (
	"regexp"
	"testing"

	"zrouterx/proxy/internal/providers"
)

var (
	uuidRE  = regexp.MustCompile(`^[0-9a-f]{8}-[0-9a-f]{4}-[0-9a-f]{4}-[0-9a-f]{4}-[0-9a-f]{12}$`)
	hex32RE = regexp.MustCompile(`^[0-9a-f]{32}$`)
)

func TestCodebuddyConversationHeaders_FamilyPresent(t *testing.T) {
	req := &Request{Body: []byte(`{"messages":[{"role":"user","content":"hi"}]}`)}
	h := codebuddyConversationHeaders(req, req.Body)
	if !uuidRE.MatchString(h["X-Conversation-ID"]) {
		t.Errorf("X-Conversation-ID = %q, want uuid", h["X-Conversation-ID"])
	}
	for _, k := range []string{"X-Request-ID", "X-Conversation-Request-ID", "X-Conversation-Message-ID"} {
		if !hex32RE.MatchString(h[k]) {
			t.Errorf("%s = %q, want 32 hex chars", k, h[k])
		}
	}
	if h["X-Conversation-Message-ID"] != h["X-Request-ID"] {
		t.Errorf("X-Conversation-Message-ID (%s) must match X-Request-ID (%s)", h["X-Conversation-Message-ID"], h["X-Request-ID"])
	}
}

func TestCodebuddyConversationHeaders_StableAcrossRetries(t *testing.T) {
	req := &Request{Body: []byte(`{"messages":[{"role":"user","content":"same opening"}]}`)}
	a := codebuddyConversationHeaders(req, req.Body)
	b := codebuddyConversationHeaders(req, req.Body)
	if a["X-Conversation-ID"] != b["X-Conversation-ID"] {
		t.Errorf("conversation id not stable: %s != %s", a["X-Conversation-ID"], b["X-Conversation-ID"])
	}
	if a["X-Conversation-Request-ID"] == b["X-Conversation-Request-ID"] {
		t.Error("request id must be fresh per request")
	}
	if a["X-Conversation-Message-ID"] == b["X-Conversation-Message-ID"] {
		t.Error("message id must be fresh per message")
	}
}

func TestCodebuddyConversationHeaders_SessionIDPrecedence(t *testing.T) {
	a := codebuddyConversationHeaders(&Request{SessionID: "sess-123"}, []byte(`{"messages":[]}`))
	b := codebuddyConversationHeaders(&Request{SessionID: "sess-456"}, []byte(`{"messages":[]}`))
	c := codebuddyConversationHeaders(&Request{SessionID: "sess-123"}, []byte(`{"messages":[]}`))
	if a["X-Conversation-ID"] != c["X-Conversation-ID"] {
		t.Error("same session id must map to same conversation id")
	}
	if a["X-Conversation-ID"] == b["X-Conversation-ID"] {
		t.Error("different session ids must map to different conversation ids")
	}
}

func TestCodebuddyConversationHeaders_TypedBlockContent(t *testing.T) {
	req := &Request{Body: []byte(`{"messages":[{"role":"user","content":[{"type":"text","text":"typed block"}]}]}`)}
	h := codebuddyConversationHeaders(req, req.Body)
	if !uuidRE.MatchString(h["X-Conversation-ID"]) {
		t.Errorf("typed-block derivation produced non-uuid: %q", h["X-Conversation-ID"])
	}
}

func TestCodebuddyConversationHeaders_RandomFallback(t *testing.T) {
	req := &Request{Body: []byte(`{"messages":[]}`)}
	a := codebuddyConversationHeaders(req, req.Body)
	b := codebuddyConversationHeaders(req, req.Body)
	if !uuidRE.MatchString(a["X-Conversation-ID"]) {
		t.Errorf("fallback id not a uuid: %q", a["X-Conversation-ID"])
	}
	if a["X-Conversation-ID"] == b["X-Conversation-ID"] {
		t.Error("with nothing to derive from, ids must be random")
	}
}

func TestFirstUserText_StringAndBlocks(t *testing.T) {
	s := firstUserText([]byte(`{"messages":[{"role":"assistant","content":"skip"},{"role":"user","content":"plain"}]}`))
	if s != "plain" {
		t.Errorf("string content: got %q", s)
	}
	b := firstUserText([]byte(`{"messages":[{"role":"user","content":[{"type":"text","text":"blk"}]}]}`))
	if b != "blk" {
		t.Errorf("blocks content: got %q", b)
	}
}

func TestCodebuddyHeaders_ChannelVerification(t *testing.T) {
	cnCfg := &providers.ProviderConfig{BaseURL: "https://copilot.tencent.com/v2/chat/completions"}
	intlCfg := &providers.ProviderConfig{BaseURL: "https://www.codebuddy.ai/v2/chat/completions"}

	cnReq := &Request{Provider: "codebuddy-cn", Body: []byte(`{"messages":[{"role":"user","content":"hi"}]}`)}
	intlReq := &Request{Provider: "codebuddy-intl", Body: []byte(`{"messages":[{"role":"user","content":"hi"}]}`)}

	cnHeaders := codebuddyHeaders(cnReq, cnCfg, cnReq.Body)
	intlHeaders := codebuddyHeaders(intlReq, intlCfg, intlReq.Body)

	if cnHeaders["User-Agent"] != "CLI/2.133.1 CodeBuddy/2.133.1" {
		t.Errorf("cn User-Agent = %q", cnHeaders["User-Agent"])
	}
	if cnHeaders["X-App"] != "cli" {
		t.Errorf("cn X-App = %q", cnHeaders["X-App"])
	}
	if cnHeaders["X-IDE-Type"] != "CLI" || cnHeaders["X-IDE-Name"] != "CLI" || cnHeaders["X-IDE-Version"] != "2.133.1" {
		t.Errorf("cn IDE headers mismatch: type=%q name=%q ver=%q", cnHeaders["X-IDE-Type"], cnHeaders["X-IDE-Name"], cnHeaders["X-IDE-Version"])
	}
	if cnHeaders["X-Domain"] != "copilot.tencent.com" {
		t.Errorf("cn X-Domain = %q, want copilot.tencent.com", cnHeaders["X-Domain"])
	}
	if cnHeaders["X-Stainless-Lang"] != "js" || cnHeaders["X-Stainless-Runtime"] != "node" {
		t.Errorf("cn Stainless headers mismatch: lang=%q runtime=%q", cnHeaders["X-Stainless-Lang"], cnHeaders["X-Stainless-Runtime"])
	}
	if !hex32RE.MatchString(cnHeaders["X-Request-ID"]) {
		t.Errorf("cn X-Request-ID = %q, want 32 hex chars", cnHeaders["X-Request-ID"])
	}
	if cnHeaders["X-Conversation-ID"] == "" {
		t.Error("cn X-Conversation-ID must be present")
	}
	if cnHeaders["X-Agent-Intent"] != "craft" || cnHeaders["X-Agent-Purpose"] != "conversation" {
		t.Errorf("cn Agent headers mismatch: intent=%q purpose=%q", cnHeaders["X-Agent-Intent"], cnHeaders["X-Agent-Purpose"])
	}
	// The CN lane keeps the CLI identity and grows no trace family.
	if _, ok := cnHeaders["X-Trace-ID"]; ok {
		t.Error("cn must not carry the intl trace family")
	}
	if _, ok := cnHeaders["X-Model-ID"]; ok {
		t.Error("cn must not carry X-Model-ID")
	}

	if intlHeaders["User-Agent"] != "CodeBuddyIDE/4.12.1 CodeBuddy/1.106.1" {
		t.Errorf("intl User-Agent = %q", intlHeaders["User-Agent"])
	}
	if intlHeaders["X-IDE-Type"] != "CodeBuddyIDE" || intlHeaders["X-IDE-Name"] != "CodeBuddyIDE" || intlHeaders["X-IDE-Version"] != "4.12.1" {
		t.Errorf("intl IDE headers mismatch: type=%q name=%q ver=%q", intlHeaders["X-IDE-Type"], intlHeaders["X-IDE-Name"], intlHeaders["X-IDE-Version"])
	}
	if intlHeaders["X-Product-Version"] != "1.106.1" {
		t.Errorf("intl X-Product-Version = %q, want 1.106.1", intlHeaders["X-Product-Version"])
	}
	if intlHeaders["X-Domain"] != "www.codebuddy.ai" {
		t.Errorf("intl X-Domain = %q, want www.codebuddy.ai", intlHeaders["X-Domain"])
	}
	if !hex32RE.MatchString(intlHeaders["X-Request-ID"]) {
		t.Errorf("intl X-Request-ID = %q, want 32 hex chars", intlHeaders["X-Request-ID"])
	}
}

// TestCodebuddyHeaders_IntlTraceFamily pins the W3C/B3 trace headers the
// real IDE sends on every turn, plus the credential-derived X-User-Id and
// the request-derived X-Model-ID. X-Device-Token is deliberately absent:
// it comes from the Tencent Turing Shield SDK and cannot be synthesized.
func TestCodebuddyHeaders_IntlTraceFamily(t *testing.T) {
	cfg := &providers.ProviderConfig{BaseURL: "https://www.codebuddy.ai/v2/chat/completions"}
	req := &Request{
		Provider: "codebuddy-intl",
		ConnData: map[string]any{"userId": "u-123"},
		Body:     []byte(`{"model":"glm-5.2","messages":[{"role":"user","content":"hi"}]}`),
	}
	h := codebuddyHeaders(req, cfg, req.Body)

	traceID := h["X-Trace-ID"]
	if !hex32RE.MatchString(traceID) {
		t.Errorf("X-Trace-ID = %q, want 32 hex chars", traceID)
	}
	if h["X-B3-TraceId"] != traceID {
		t.Errorf("X-B3-TraceId = %q, want the trace id %q", h["X-B3-TraceId"], traceID)
	}
	if !hex32RE.MatchString(h["X-B3-ParentSpanId"]) {
		t.Errorf("X-B3-ParentSpanId = %q, want 32 hex chars", h["X-B3-ParentSpanId"])
	}
	spanID := h["X-B3-SpanId"]
	if len(spanID) != 16 {
		t.Errorf("X-B3-SpanId = %q, want 16 hex chars", spanID)
	}
	if h["X-B3-Sampled"] != "1" {
		t.Errorf("X-B3-Sampled = %q, want 1", h["X-B3-Sampled"])
	}
	wantB3 := traceID + "-" + spanID + "-1-" + h["X-B3-ParentSpanId"]
	if h["b3"] != wantB3 {
		t.Errorf("b3 = %q, want %q", h["b3"], wantB3)
	}
	if h["X-User-Id"] != "u-123" {
		t.Errorf("X-User-Id = %q, want u-123", h["X-User-Id"])
	}
	if h["X-Model-ID"] != "glm-5.2" {
		t.Errorf("X-Model-ID = %q, want glm-5.2", h["X-Model-ID"])
	}
	if _, ok := h["X-Device-Token"]; ok {
		t.Error("X-Device-Token must never be fabricated")
	}
}

func TestCodebuddyHeaders_IntlOmitsAbsentUserAndModel(t *testing.T) {
	cfg := &providers.ProviderConfig{BaseURL: "https://www.codebuddy.ai/v2/chat/completions"}
	req := &Request{
		Provider: "codebuddy-intl",
		Body:     []byte(`{"messages":[{"role":"user","content":"hi"}]}`),
	}
	h := codebuddyHeaders(req, cfg, req.Body)
	if _, ok := h["X-User-Id"]; ok {
		t.Error("X-User-Id must be omitted when the connection carries none")
	}
	if _, ok := h["X-Model-ID"]; ok {
		t.Error("X-Model-ID must be omitted when the body carries no model")
	}
	// The trace family is unconditional on the intl lane.
	if !hex32RE.MatchString(h["X-Trace-ID"]) {
		t.Errorf("X-Trace-ID = %q, want 32 hex chars", h["X-Trace-ID"])
	}
}
