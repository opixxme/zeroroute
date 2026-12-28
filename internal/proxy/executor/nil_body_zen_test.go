package executor

import "testing"

// The nil-map class, part two: three body-rewriting helpers in this package
// unmarshal into a map, write into it, and treat "unmarshalled without error"
// as "the map is usable". The JSON literal `null` unmarshals successfully and
// leaves the map nil, so the first write panicked with
// "assignment to entry in nil map".
//
// All three run on the request goroutine of real lanes:
//
//	normalizeZenResponsesBody  opencode-zen, kimi, muse
//	withJSONFields             poe, commandcode-goat, kimi, opencode-zen
//	zcodeShapePlanBody         zcode start-plan
//
// The HTTP entrypoint rejects a body with no model before these run, so the
// panic is not reachable today — but it is a guard on the request goroutine, and
// the same class produced two remote-500 paths in #185 and #190.

// TestNilBodyDoesNotPanicZenAndZcode is the regression: every case below fails
// without the nil guard and passes with it.
func TestNilBodyDoesNotPanicZenAndZcode(t *testing.T) {
	bodies := []struct {
		name string
		body []byte
	}{
		{"null", []byte("null")},
		{"padded", []byte(" null ")},
		{"newlines", []byte("\nnull\n")},
	}

	for _, tc := range bodies {
		tc := tc
		t.Run("zen/"+tc.name, func(t *testing.T) {
			defer func() {
				if p := recover(); p != nil {
					t.Fatalf("normalizeZenResponsesBody PANIC on %q: %v", string(tc.body), p)
				}
			}()
			got, err := normalizeZenResponsesBody(tc.body, "m")
			if err != nil {
				t.Fatalf("normalizeZenResponsesBody(%q) error = %v, want nil", tc.body, err)
			}
			if string(got) != string(tc.body) {
				t.Fatalf("normalizeZenResponsesBody(%q) = %q, want the body untouched", tc.body, got)
			}
		})

		t.Run("fields/"+tc.name, func(t *testing.T) {
			defer func() {
				if p := recover(); p != nil {
					t.Fatalf("withJSONFields PANIC on %q: %v", string(tc.body), p)
				}
			}()
			if got := withJSONFields(tc.body, map[string]any{"model": "m"}); string(got) != string(tc.body) {
				t.Fatalf("withJSONFields(%q) = %q, want the body untouched", tc.body, got)
			}
		})

		t.Run("zcode/"+tc.name, func(t *testing.T) {
			defer func() {
				if p := recover(); p != nil {
					t.Fatalf("zcodeShapePlanBody PANIC on %q: %v", string(tc.body), p)
				}
			}()
			if _, err := zcodeShapePlanBody(tc.body, "s", "d", "a"); err == nil {
				t.Fatalf("zcodeShapePlanBody(%q) error = nil, want a parse error", tc.body)
			}
		})
	}
}
