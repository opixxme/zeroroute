package executor

import (
	"testing"
)

// ensureMessagesFor is the OpenAI→Claude Messages converter every Claude-shaped
// lane runs on the request goroutine (minimax-code, opencode-zen, poe, zed,
// ghe-copilot, command-code, and the chat handler's fallback path). It starts
// with `json.Unmarshal(body, &reqMap)`; unmarshalling the JSON literal `null`
// into a map succeeds and leaves the map nil, so the first assignment panics —
// a remote 500 that dumps the whole request body into the Recoverer log.
//
// The HTTP entrypoint rejects a body without a model before the converters run,
// so this is not reachable today, but it is a guard on the request goroutine
// of every Claude upstream.

// TestNilBodyDoesNotPanic is the regression: it fails on both entrypoints
// without the nil check in ensureMessagesFor and passes with it.
func TestNilBodyDoesNotPanic(t *testing.T) {
	bodies := [][]byte{
		[]byte("null"),
		[]byte(" null "),
		[]byte("\nnull\n"),
	}

	for _, body := range bodies {
		body := body
		t.Run(string(body), func(t *testing.T) {
			defer func() {
				if p := recover(); p != nil {
					t.Fatalf("EnsureClaudeMessages PANIC on input %q: %v", string(body), p)
				}
			}()
			if got := EnsureClaudeMessages(body, "claude-x"); string(got) != string(body) {
				t.Fatalf("EnsureClaudeMessages(%q) = %q, want the body untouched", string(body), string(got))
			}
		})
	}

	for _, body := range bodies {
		body := body
		t.Run("for/"+string(body), func(t *testing.T) {
			defer func() {
				if p := recover(); p != nil {
					t.Fatalf("EnsureClaudeMessagesFor PANIC on input %q: %v", string(body), p)
				}
			}()
			if got := EnsureClaudeMessagesFor(body, "minimax-code", "m"); string(got) != string(body) {
				t.Fatalf("EnsureClaudeMessagesFor(%q) = %q, want the body untouched", string(body), string(got))
			}
		})
	}
}

// FuzzExportedBodyShapers drives every exported helper in this package that
// consumes a client-supplied request or response body. The asserted property is
// only "does not panic": these all run inside a request, so a panic is a
// remote 500. 435k executions across a 3m run found no further panic.
func FuzzExportedBodyShapers(f *testing.F) {
	seeds := [][]byte{
		[]byte(`{"model":"m","messages":[{"role":"user","content":"hi"}]}`),
		[]byte(`{"model":"m","messages":[]}`),
		[]byte(`{"model":"m","messages":[{"role":"user","content":[{"type":"text","text":"x"}]}]}`),
		[]byte(`{"model":"m","messages":[{"role":"assistant","content":null,"tool_calls":[{"id":"a","function":{"name":"f","arguments":"{}"}}]}]}`),
		[]byte(`{"model":"m","messages":[{"role":"tool","content":"x","tool_call_id":"a"}]}`),
		[]byte(`{"model":"m","tools":[{"type":"function","function":{"name":"f","parameters":{"type":"object","properties":{}}}}]}`),
		[]byte(`{"model":"m","tools":[null]}`),
		[]byte(`{"model":"m","thinking":{"type":"disabled"}}`),
		[]byte(`{"model":"m","reasoning_effort":"none"}`),
		[]byte(`{"object":"chat.completion","choices":[{"message":{"content":"x"},"finish_reason":"stop"}]}`),
		[]byte(`{"required_version":"1.2.3"}`),
		[]byte(`{"schema":{"type":"object","properties":{"a":{"type":"string"}}}}`),
		[]byte(`null`),
		[]byte(`{}`),
		[]byte(`[]`),
		[]byte(``),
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

		run("NormalizeDeepSeekThinkingToolChoice", func() { _ = NormalizeDeepSeekThinkingToolChoice(body) })
		run("WantsThinkingSummaries", func() { _ = WantsThinkingSummaries(body) })
		run("SanitizeMoonshotTools", func() { _, _ = SanitizeMoonshotTools(body) })
		run("DowngradeJsonSchemaToJSONObject", func() { _ = DowngradeJsonSchemaToJSONObject(body) })
		run("EnsureClaudeMessages", func() { _ = EnsureClaudeMessages(body, "claude-x") })
		run("EnsureClaudeMessagesFor", func() { _ = EnsureClaudeMessagesFor(body, "minimax-code", "m") })
		run("InjectReasoningContent", func() { _ = InjectReasoningContent(body, "deepseek") })
		run("DecloakClaudeResponseBody", func() { _ = DecloakClaudeResponseBody(body, map[string]string{"f": "g"}) })
		run("ParseFreepiRequiredVersion", func() { _ = ParseFreepiRequiredVersion(body) })
		run("DeepSeekEnforcementFromBody", func() { _ = DeepSeekEnforcementFromBody(body) })
		run("NormalizeMoonshotRequest", func() { _, _ = NormalizeMoonshotRequest(body, false, nil) })
	})
}
