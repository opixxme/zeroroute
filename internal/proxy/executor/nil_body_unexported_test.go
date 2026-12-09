package executor

import "testing"

// The nil-map class, part three: three unexported body rewriters in this
// package unmarshal into a map, write into it, and treat "unmarshalled without
// error" as "the map is usable". The JSON literal `null` unmarshals
// successfully and leaves the map nil, so the first write panicked with
// "assignment to entry in nil map" — on a request goroutine.
//
//	injectCodexPromptCacheKey   codex lane, every request with a session id
//	transformCodebuddyBody      codebuddy lane, every request
//	zedClaudeProviderRequest    zed Claude lane
//
// Fourth instalment of the class after #185, #190 (ensureMessagesFor, which the
// zed lane also calls) and #191.

// TestNilBodyDoesNotPanicUnexportedRewriters is the regression: every `null`
// case below fails without the nil guard and passes with it.
func TestNilBodyDoesNotPanicUnexportedRewriters(t *testing.T) {
	bodies := []struct {
		name string
		body []byte
	}{
		{"null", []byte("null")},
		{"padded", []byte(" null ")},
		{"newlines", []byte("\nnull\n")},
	}

	t.Run("injectCodexPromptCacheKey", func(t *testing.T) {
		for _, tc := range bodies {
			tc := tc
			t.Run(tc.name, func(t *testing.T) {
				defer func() {
					if p := recover(); p != nil {
						t.Fatalf("injectCodexPromptCacheKey PANIC on %q: %v", string(tc.body), p)
					}
				}()
				if got := injectCodexPromptCacheKey(tc.body, "sess"); string(got) != string(tc.body) {
					t.Fatalf("injectCodexPromptCacheKey(%q) = %q, want the body untouched", tc.body, got)
				}
			})
		}
	})

	t.Run("transformCodebuddyBody", func(t *testing.T) {
		for _, tc := range bodies {
			tc := tc
			t.Run(tc.name, func(t *testing.T) {
				defer func() {
					if p := recover(); p != nil {
						t.Fatalf("transformCodebuddyBody PANIC on %q: %v", string(tc.body), p)
					}
				}()
				if _, err := transformCodebuddyBody(tc.body); err == nil {
					t.Fatalf("transformCodebuddyBody(%q) error = nil, want a parse error", tc.body)
				}
			})
		}
	})

	t.Run("zedClaudeProviderRequest", func(t *testing.T) {
		for _, tc := range bodies {
			tc := tc
			t.Run(tc.name, func(t *testing.T) {
				defer func() {
					if p := recover(); p != nil {
						t.Fatalf("zedClaudeProviderRequest PANIC on %q: %v", string(tc.body), p)
					}
				}()
				if _, err := zedClaudeProviderRequest(tc.body, "claude-x"); err == nil {
					t.Fatalf("zedClaudeProviderRequest(%q) error = nil, want a parse error", tc.body)
				}
			})
		}
	})
}
