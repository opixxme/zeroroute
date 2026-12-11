// 9RouterX — all source code port and modification by https://github.com/yanstd888/ — https://t.me/aiclub_id
package chat

import "testing"

// TestDetectNewTurnResponsesInput pins C7: the Responses lane sends `input[]`
// items, not `messages[]`. A function_call_output continues the turn; a new
// user item starts one.
func TestDetectNewTurnResponsesInput(t *testing.T) {
	if detectNewTurn([]byte(`{"model":"m","input":[{"type":"function_call_output","call_id":"c1","output":"ok"}]}`)) {
		t.Error("a function_call_output continuation was treated as a new turn")
	}
	if !detectNewTurn([]byte(`{"model":"m","input":[{"role":"user","content":[{"type":"input_text","text":"next"}]}]}`)) {
		t.Error("a new user item was not treated as a new turn")
	}
	if !detectNewTurn([]byte(`{"model":"m","input":"hello"}`)) {
		t.Error("a plain string input was not treated as a new turn")
	}
}

// TestDetectNewTurnImageOnlyUserMessage pins the other half: an image-only
// user turn is a real turn boundary, not a continuation.
func TestDetectNewTurnImageOnlyUserMessage(t *testing.T) {
	body := []byte(`{"model":"m","messages":[{"role":"user","content":[{"type":"image_url","image_url":{"url":"data:image/png;base64,xx"}}]}]}`)
	if !detectNewTurn(body) {
		t.Error("an image-only user turn was treated as a continuation")
	}
}
