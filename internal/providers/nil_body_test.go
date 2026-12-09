package providers

import "testing"

// ApplyNousAttribution reads the caller's `tags`, appends the attribution
// fallbacks, and assigns `req["tags"]`. The JSON literal `null` unmarshals
// into a nil map without error, so that final write panicked. It runs on
// every Nous-attributed chat request (handlers/chat/forward.go:87).
func TestNilBodyDoesNotPanicApplyNousAttribution(t *testing.T) {
	for _, body := range []string{"null", " null ", "\nnull\n"} {
		t.Run(body, func(t *testing.T) {
			defer func() {
				if p := recover(); p != nil {
					t.Fatalf("ApplyNousAttribution PANIC on %q: %v", body, p)
				}
			}()
			if got := ApplyNousAttribution([]byte(body)); string(got) != body {
				t.Fatalf("ApplyNousAttribution(%q) = %q, want the body untouched", body, got)
			}
		})
	}
}
