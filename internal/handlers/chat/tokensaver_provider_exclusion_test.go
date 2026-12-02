package chat

import (
	"context"
	"encoding/json"
	"testing"
)

// A provider listed in tokenSaverProviderExclusions must skip every prompt
// injection and RTK compression: trial providers reject the inflated body
// (Verboo 422 free_tokens_request_too_large), so the exclusion has to cover
// all of them, not just the style prompts.
func TestApplyTokenSavers_ProviderExclusionSkipsAllInjection(t *testing.T) {
	h, cleanup := setupHandlerForForward(t)
	defer cleanup()
	h.TokenSaver.SetRTK(true)
	h.TokenSaver.SetCaveman(true)
	h.TokenSaver.SetPonytail(true)
	h.TokenSaver.SetADHD(true)
	h.TokenSaver.SetAntislopLevel("full")
	h.TokenSaver.SetProviderExclusions([]string{"openai-compatible-chat-38857cc7-1da0-4311-810a-56b6bbe2e4c4"})

	body, _ := json.Marshal(map[string]any{
		"model":      "verboo/glm-5.3-flash",
		"messages":   []map[string]string{{"role": "user", "content": "Reply OK."}},
		"max_tokens": 16,
	})
	out, _, _, _ := h.applyTokenSavers(context.Background(), body, false,
		"openai-compatible-chat-38857cc7-1da0-4311-810a-56b6bbe2e4c4")
	if string(out) != string(body) {
		t.Fatalf("excluded provider body was modified: %s", out)
	}

	// Same flags, unlisted provider: injection still runs (guard stays global).
	out2, _, _, _ := h.applyTokenSavers(context.Background(), body, false, "some-other-provider")
	if string(out2) == string(body) {
		t.Fatal("non-excluded provider lost injection")
	}

	// No exclusions configured: behave exactly as before.
	h.TokenSaver.SetProviderExclusions(nil)
	out3, _, _, _ := h.applyTokenSavers(context.Background(), body, false, "openai-compatible-chat-38857cc7-1da0-4311-810a-56b6bbe2e4c4")
	if string(out3) == string(body) {
		t.Fatal("empty exclusion list changed behavior")
	}
}
