package chat

import "testing"

// Regression for the nil-map class in three handlers/chat body helpers (follow-up to
// #185 / #190-194). Each unmarshals the request body into a map, then writes into it;
// the JSON literal `null` unmarshals without error and leaves the map nil, so the first
// write panicked with "assignment to entry in nil map".
//
//	rewriteBodyModel    (budget_downgrade.go) — swaps the model on the budget-downgrade path
//	applyClaudeCloaking (claude_cloaking.go)  — injects the billing header + metadata
//	appendUserTurn      (combo_fusion.go)     — appends a user turn for combo fusion
//
// All three run on the request goroutine. The guard returns the body untouched — the same
// contract each already had for a body that fails to unmarshal.
func TestNilBodyDoesNotPanicChatHelpers(t *testing.T) {
	bodies := []string{"null", " null ", "\nnull\n"}

	t.Run("rewriteBodyModel", func(t *testing.T) {
		for _, b := range bodies {
			b := b
			t.Run(b, func(t *testing.T) {
				defer func() {
					if p := recover(); p != nil {
						t.Fatalf("rewriteBodyModel PANIC on %q: %v", b, p)
					}
				}()
				got, err := rewriteBodyModel([]byte(b), "m")
				if err != nil {
					t.Fatalf("rewriteBodyModel(%q) error = %v, want nil", b, err)
				}
				if string(got) != b {
					t.Fatalf("rewriteBodyModel(%q) = %q, want the body untouched", b, got)
				}
			})
		}
	})

	t.Run("applyClaudeCloaking", func(t *testing.T) {
		for _, b := range bodies {
			b := b
			t.Run(b, func(t *testing.T) {
				defer func() {
					if p := recover(); p != nil {
						t.Fatalf("applyClaudeCloaking PANIC on %q: %v", b, p)
					}
				}()
				if got := applyClaudeCloaking([]byte(b), "key", "sess"); string(got) != b {
					t.Fatalf("applyClaudeCloaking(%q) = %q, want the body untouched", b, got)
				}
			})
		}
	})

	t.Run("appendUserTurn", func(t *testing.T) {
		for _, b := range bodies {
			b := b
			t.Run(b, func(t *testing.T) {
				defer func() {
					if p := recover(); p != nil {
						t.Fatalf("appendUserTurn PANIC on %q: %v", b, p)
					}
				}()
				if got := appendUserTurn([]byte(b), "hi"); string(got) != b {
					t.Fatalf("appendUserTurn(%q) = %q, want the body untouched", b, got)
				}
			})
		}
	})
}
