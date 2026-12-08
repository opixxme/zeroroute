package translator

import (
	"strings"
	"testing"
)

// NilBodyEntrypoints are the translators that (a) unmarshal a request body into
// a map, (b) write into it, and (c) must therefore tolerate the body `null`:
// json.Unmarshal("null", &m) succeeds and leaves m nil, so the first write
// panicked. Three of these four did exactly that; ApplyFingerprintSystemPrompt
// only reads before it branches and is listed so the guard stays tested if it
// ever starts writing. The input is a body a client can send today.
func TestNilBodyDoesNotPanic(t *testing.T) {
	entrypoints := []struct {
		name string
		fn   func([]byte) any
	}{
		{"ApplyGeminiSafetySettings", func(b []byte) any { out, _ := ApplyGeminiSafetySettings(b); return out }},
		{"ConcealFingerprintTools", func(b []byte) any { out, _ := ConcealFingerprintTools(b); return out }},
		{"ConcealOpenCodeV2FingerprintTools", func(b []byte) any {
			out, _ := ConcealOpenCodeV2FingerprintTools(b, true, true)
			return out
		}},
		{"ApplyFingerprintSystemPrompt", func(b []byte) any { return ApplyFingerprintSystemPrompt(b) }},
	}

	bodies := []string{`null`, ` null `, "\nnull\n"}
	for _, ep := range entrypoints {
		for _, body := range bodies {
			t.Run(ep.name+"/"+strings.TrimSpace(body), func(t *testing.T) {
				defer func() {
					if p := recover(); p != nil {
						t.Fatalf("%s panicked on body %q: %v", ep.name, body, p)
					}
				}()
				if got := ep.fn([]byte(body)); got != nil {
					t.Logf("%s returned %T", ep.name, got)
				}
			})
		}
	}
}

// FuzzTranslatorEntrypoints drives every byte-in/byte-out translator entrypoint
// with arbitrary bytes. Each of these runs on a request or response body that
// arrives from a client or an upstream provider, so a panic here is a remote
// 500 at best. The asserted property is only "does not panic": a translator
// that rejects malformed input with an error or by returning the body is
// behaving correctly.
func FuzzTranslatorEntrypoints(f *testing.F) {
	seeds := [][]byte{
		[]byte(`{"model":"m","messages":[{"role":"user","content":"hi"}]}`),
		[]byte(`{"messages":[]}`),
		[]byte(`{"messages":[{"role":"user","content":[{"type":"text","text":"x"}]}]}`),
		[]byte(`{"choices":[{"message":{"content":"x","tool_calls":[{"function":{"name":"f","arguments":"{}"}}]},"finish_reason":"stop"}],"usage":{}}`),
		[]byte(`{"content":[{"type":"tool_use","id":"t","name":"f","input":{}}]}`),
		[]byte(`{"tools":[{"type":"function","function":{"name":"a b c","parameters":{"type":"object","properties":{}}}}]}`),
		[]byte(`{"input":[{"type":"function_call"}]}`),
		[]byte(`{"system":[{"type":"text","text":"s","cache_control":{"type":"ephemeral"}}]}`),
		[]byte(`{"conversationState":{"currentMessage":{"userInputMessage":{"content":"x"}}}}`),
		[]byte(`{"messages":[null,1,"s",[],{}]}`),
		[]byte(`{"messages":[{"role":"assistant","content":[{"type":"thinking","thinking":"t"}]}]}`),
		[]byte(`[]`),
		[]byte(`{}`),
		[]byte(`null`),
		[]byte(``),
		[]byte(`{"messages":[{"content":"x"}],"tools":[{"function":null}]}`),
		[]byte(`{"choices":[]}`),
		[]byte(`{"choices":[{}]}`),
		[]byte(`{"input":"x"}`),
		[]byte(`{"request":{"messages":[{"role":"user","content":"x"}]}}`),
	}
	for _, s := range seeds {
		f.Add(s)
	}

	f.Fuzz(func(t *testing.T, body []byte) {
		run := func(name string, fn func()) {
			defer func() {
				if p := recover(); p != nil {
					t.Fatalf("%s PANIC on input %q: %v", name, string(body), p)
				}
			}()
			fn()
		}

		run("EnsureTrailingUserTurnBody", func() { _ = EnsureTrailingUserTurnBody(body, false) })
		run("EnsureTrailingUserTurnBodyPrefill", func() { _ = EnsureTrailingUserTurnBody(body, true) })
		run("ApplyFingerprintSystemPrompt", func() { _ = ApplyFingerprintSystemPrompt(body) })
		run("DedupeToolsDeepSeek", func() { _ = DedupeToolsDeepSeek(body, "deepseek-v4") })
		run("UnwrapClineEnvelope", func() { _ = UnwrapClineEnvelope(body) })
		run("ApplyGeminiSafetySettings", func() { _, _ = ApplyGeminiSafetySettings(body) })
		run("SanitizeOpenAITools", func() { _, _ = SanitizeOpenAITools(body) })
		run("FitToolNames", func() { _, _ = FitToolNames(body) })
		run("ConcealFingerprintTools", func() { _, _ = ConcealFingerprintTools(body) })
		run("ConcealOpenCodeV2Flat", func() { _, _ = ConcealOpenCodeV2FingerprintTools(body, true, true) })
		run("ConcealOpenCodeV2", func() { _, _ = ConcealOpenCodeV2FingerprintTools(body, false, false) })
		run("RepairToolPayloadBytes", func() { _, _ = RepairToolPayloadBytes(body) })
		run("DegradeToolPayloadBytes0", func() { _, _ = DegradeToolPayloadBytes(body, 0) })
		run("DegradeToolPayloadBytes3", func() { _, _ = DegradeToolPayloadBytes(body, 3) })
		run("IsClaudeMessageBody", func() { _ = IsClaudeMessageBody(body) })
		run("ParseClaudeUsage", func() { _ = ParseClaudeUsage(body) })
		run("ParseResponseUsage", func() { _ = ParseResponseUsage(body) })
		run("ParseOllamaUsage", func() { _ = ParseOllamaUsage(body) })
		run("ParseResponsesUsage", func() { _ = ParseResponsesUsage(body) })
		run("ResponsesToChatRequest", func() { _, _ = ResponsesToChatRequest(body) })
		run("FilterToOpenAIFormatJSON", func() { _, _ = FilterToOpenAIFormatJSON(body, FilterOptions{}) })
		run("OpenAIToKiro", func() { _, _ = OpenAIToKiro(body, KiroTranslateOptions{}) })
	})
}
