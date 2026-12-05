// ZRouterX — Gemini Free chat executor tests (port(serenhope) gemini-free.js).
// Offline: the upstream relay is an httptest fake, so no relay call is ever made.
package executor

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync"
	"testing"

	json "encoding/json/v2"

	"zrouterx/proxy/internal/providers"
	"zrouterx/proxy/internal/proxy"
)

func TestGeminiFreeModel(t *testing.T) {
	tests := []struct {
		requested, body, wantWanted, wantUpstream string
	}{
		{"", "", "gemini-3.1-flash-lite", "gemini-3.1-flash-lite"},
		{"gfree/gemini-3.1-pro", "", "gemini-3.1-pro", "gemini-3.1-pro"},
		{"1", "", "gemini-3.1-pro", "gemini-3.1-pro"},
		{"2", "", "gemini-3.1-flash", "gemini-3.1-flash"},
		{"3", "", "gemini-3.1-flash-lite", "gemini-3.1-flash-lite"},
		{"4", "", "gemini-2.5-pro", "gemini-3.1-pro"},
		{"5", "", "gemini-2.5-flash", "gemini-3.1-flash"},
		{"6", "", "gemini-2.0-flash-thinking", "gemini-2.0-flash-thinking"},
		{"gemini-2.5-pro", "", "gemini-2.5-pro", "gemini-3.1-pro"},
		{"gemini-2.5-flash", "", "gemini-2.5-flash", "gemini-3.1-flash"},
		{"gemini-9-ultra", "", "gemini-9-ultra", "gemini-3.1-flash-lite"},
		{"", "gemini-3.1-flash", "gemini-3.1-flash", "gemini-3.1-flash"},
	}
	for _, tt := range tests {
		wanted, upstream := geminiFreeModel(tt.requested, tt.body)
		if wanted != tt.wantWanted || upstream != tt.wantUpstream {
			t.Errorf("geminiFreeModel(%q, %q) = (%q, %q), want (%q, %q)",
				tt.requested, tt.body, wanted, upstream, tt.wantWanted, tt.wantUpstream)
		}
	}
}

func TestGeminiFreeToUpstreamPayload(t *testing.T) {
	// Build through the real message type so content shapes are exercised.
	var parsed geminiFreeChatRequest
	raw := `{"prompt":"ping","messages":[
		{"role":"system","content":"be brief"},
		{"role":"user","content":"hello"},
		{"role":"user","content":[{"type":"text","text":"look at this"},{"type":"image_url","image_url":{"url":"data:image/png;base64,AAA"}}]},
		{"role":"assistant","content":"hi back"},
		{"role":"user","content":""},
		{"role":"user","content":[{"type":"image_url","image_url":{"url":"https://example.com/pic.jpg"}}]}
	],"tools":[{"type":"web_search"}]}`
	if err := json.Unmarshal([]byte(raw), &parsed); err != nil {
		t.Fatalf("unmarshal: %v", err)
	}
	messages, system, webSearch := geminiFreeToUpstreamPayload(parsed)
	if system != "be brief" {
		t.Errorf("system = %q", system)
	}
	if !webSearch {
		t.Error("webSearch not detected from the web_search tool")
	}
	// prompt + user + image-text user + assistant + image-only user = 5.
	if len(messages) != 5 {
		t.Fatalf("messages = %d, want 5: %+v", len(messages), messages)
	}
	if messages[0].Role != "user" || messages[0].Content != "ping" {
		t.Errorf("prompt turn = %+v", messages[0])
	}
	if messages[2].Role != "user" || messages[2].Content != "look at this" {
		t.Errorf("image turn = %+v", messages[2])
	}
	if len(messages[2].Attachments) != 1 || messages[2].Attachments[0].MimeType != "image/png" {
		t.Errorf("attachments = %+v", messages[2].Attachments)
	}
	if messages[4].Role != "user" || len(messages[4].Attachments) != 1 || messages[4].Attachments[0].MimeType != "image/jpeg" {
		t.Errorf("remote image turn = %+v", messages[4])
	}
}

func TestGeminiFreeTranslateStream(t *testing.T) {
	relay := "data: {\"type\":\"chunk\",\"text\":\"Hello \"}\n\ndata: {\"type\":\"chunk\",\"text\":\"world\"}\n\ndata: {\"type\":\"done\"}\n\n"
	var out bytes.Buffer
	text := geminiFreeTranslateStream(context.Background(), strings.NewReader(relay), &out, "chatcmpl-x", "gemini-3.1-flash-lite", 123)
	if text != "Hello world" {
		t.Errorf("text = %q", text)
	}
	body := out.String()
	if !strings.Contains(body, `"content":"Hello "`) || !strings.Contains(body, `"content":"world"`) {
		t.Errorf("frames missing content: %s", body)
	}
	if !strings.Contains(body, `"finish_reason":"stop"`) {
		t.Errorf("frames missing stop: %s", body)
	}
	if strings.Count(body, "data: [DONE]") != 1 {
		t.Errorf("DONE count = %d, want 1: %s", strings.Count(body, "data: [DONE]"), body)
	}
	if !strings.Contains(body, `"role":"assistant"`) {
		t.Errorf("frames missing role chunk: %s", body)
	}
}

func TestGeminiFreeTranslateStreamErrorAndCutoff(t *testing.T) {
	// An error event becomes an [upstream error] line; a cut-off stream
	// still closes with exactly one [DONE].
	relay := "data: {\"type\":\"chunk\",\"text\":\"part\"}\n\ndata: {\"type\":\"error\",\"message\":\"boom\"}\n\n"
	var out bytes.Buffer
	text := geminiFreeTranslateStream(context.Background(), strings.NewReader(relay), &out, "chatcmpl-x", "gemini-3.1-flash-lite", 123)
	if text != "part" {
		t.Errorf("text = %q", text)
	}
	if !strings.Contains(out.String(), "[upstream error] boom") {
		t.Errorf("error line missing: %s", out.String())
	}
	if strings.Count(out.String(), "data: [DONE]") != 1 {
		t.Errorf("DONE count = %d, want 1", strings.Count(out.String(), "data: [DONE]"))
	}

	// Unknown error message reads "unknown", like the reference.
	relay = "data: {\"type\":\"error\"}\n\n"
	out.Reset()
	geminiFreeTranslateStream(context.Background(), strings.NewReader(relay), &out, "chatcmpl-x", "gemini-3.1-flash-lite", 123)
	if !strings.Contains(out.String(), "[upstream error] unknown") {
		t.Errorf("unknown error line missing: %s", out.String())
	}
}

func TestGeminiFreeDrainText(t *testing.T) {
	raw := []byte("data: {\"type\":\"chunk\",\"text\":\"a\"}\n\ndata: {\"type\":\"chunk\",\"text\":\"b\"}\n\ndata: {\"type\":\"done\"}\n\n")
	if got := geminiFreeDrainText(raw); got != "ab" {
		t.Errorf("drain = %q", got)
	}
	if got := geminiFreeDrainText([]byte("not sse at all")); got != "" {
		t.Errorf("drain of garbage = %q", got)
	}
}

func TestGeminiFreeRelayURL(t *testing.T) {
	if got := geminiFreeRelayURL(""); got != geminiFreeDefaultURL {
		t.Errorf("empty = %q", got)
	}
	if got := geminiFreeRelayURL("https://relay.example/api"); got != "https://relay.example/api" {
		t.Errorf("config = %q", got)
	}
	t.Setenv("GEMINI_FREE_URL", "https://env.example/stream")
	if got := geminiFreeRelayURL("https://relay.example/api"); got != "https://env.example/stream" {
		t.Errorf("env = %q, want the env override", got)
	}
	t.Setenv("ZROUTERX_GEMINI_FREE_URL", "https://z.example/stream")
	if got := geminiFreeRelayURL(""); got != "https://z.example/stream" {
		t.Errorf("zrouterx env = %q, want the ZROUTERX_ override first", got)
	}
}

// geminiFreeFakeRelay answers like the relay (SSE of chunk/done) while
// recording what the executor sent.
type geminiFreeFakeRelay struct {
	server  *httptest.Server
	mu      sync.Mutex
	lastReq *http.Request
	lastBody map[string]any
	frames  string
	status  int
	reply   string
}

func newGeminiFreeFakeRelay(t *testing.T, frames string, status int, reply string) *geminiFreeFakeRelay {
	t.Helper()
	f := &geminiFreeFakeRelay{frames: frames, status: status, reply: reply}
	f.server = httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		raw, _ := io.ReadAll(r.Body)
		var parsed map[string]any
		_ = json.Unmarshal(raw, &parsed)
		f.mu.Lock()
		f.lastReq, f.lastBody = r, parsed
		f.mu.Unlock()
		if status != http.StatusOK {
			w.WriteHeader(status)
			_, _ = fmt.Fprint(w, reply)
			return
		}
		w.Header().Set("Content-Type", "text/event-stream")
		_, _ = fmt.Fprint(w, frames)
	}))
	t.Cleanup(f.server.Close)
	return f
}

func geminiFreeTestRequest(t *testing.T, f *geminiFreeFakeRelay, body string, stream bool) (*Request, *httptest.ResponseRecorder) {
	t.Helper()
	req := &Request{
		Ctx:      proxy.WithAllowLoopback(context.Background()),
		Client:   f.server.Client(),
		Config:   &providers.ProviderConfig{BaseURL: f.server.URL, NoAuth: true},
		Provider: "gfree",
		Body:     []byte(body),
		IsStream: stream,
	}
	return req, httptest.NewRecorder()
}

func TestForwardGeminiFreeJSON(t *testing.T) {
	frames := "data: {\"type\":\"chunk\",\"text\":\"Hello \"}\n\ndata: {\"type\":\"chunk\",\"text\":\"there\"}\n\ndata: {\"type\":\"done\"}\n\n"
	f := newGeminiFreeFakeRelay(t, frames, http.StatusOK, "")
	req, rec := geminiFreeTestRequest(t, f, `{"model":"gfree/gemini-2.5-pro","messages":[{"role":"system","content":"be brief"},{"role":"user","content":"hi"}],"stream":false}`, false)
	if err := ForwardGeminiFree(rec, req); err != nil {
		t.Fatalf("execute: %v", err)
	}
	if rec.Code != http.StatusOK {
		t.Fatalf("status = %d, body = %s", rec.Code, rec.Body.String())
	}
	f.mu.Lock()
	sent := f.lastBody
	f.mu.Unlock()
	// 2.5-pro is aliased onto 3.1-pro upstream, but customModelId echoes
	// the id the client asked for.
	if sent["model"] != "gemini-3.1-pro" {
		t.Errorf("model = %v, want gemini-3.1-pro", sent["model"])
	}
	if sent["customModelId"] != "gemini-2.5-pro" {
		t.Errorf("customModelId = %v, want gemini-2.5-pro", sent["customModelId"])
	}
	if sent["stream"] != true {
		t.Errorf("stream = %v, want true (the relay always streams)", sent["stream"])
	}
	// The 3.1-pro default persona prefixes the user system text.
	sys, _ := sent["systemInstruction"].(string)
	if !strings.Contains(sys, "You are Google Gemini 3.1 Pro") || !strings.Contains(sys, "be brief") {
		t.Errorf("systemInstruction = %q", sys)
	}
	msgs, _ := sent["messages"].([]any)
	if len(msgs) != 1 {
		t.Fatalf("messages = %v", sent["messages"])
	}
	var completion struct {
		Object  string `json:"object"`
		Model   string `json:"model"`
		Choices []struct {
			Message struct {
				Role    string `json:"role"`
				Content string `json:"content"`
			} `json:"message"`
			FinishReason string `json:"finish_reason"`
		} `json:"choices"`
		Usage struct {
			PromptTokens     int `json:"prompt_tokens"`
			CompletionTokens int `json:"completion_tokens"`
			TotalTokens      int `json:"total_tokens"`
		} `json:"usage"`
	}
	if err := json.Unmarshal(rec.Body.Bytes(), &completion); err != nil {
		t.Fatalf("unmarshal completion: %v (%s)", err, rec.Body.String())
	}
	if completion.Object != "chat.completion" || completion.Model != "gemini-3.1-pro" {
		t.Errorf("completion = %+v", completion)
	}
	if len(completion.Choices) != 1 || completion.Choices[0].Message.Content != "Hello there" || completion.Choices[0].FinishReason != "stop" {
		t.Errorf("choices = %+v", completion.Choices)
	}
	if completion.Usage != (struct {
		PromptTokens     int `json:"prompt_tokens"`
		CompletionTokens int `json:"completion_tokens"`
		TotalTokens      int `json:"total_tokens"`
	}{}) {
		t.Errorf("usage = %+v, want zeros", completion.Usage)
	}
}

func TestForwardGeminiFreeStream(t *testing.T) {
	frames := "data: {\"type\":\"chunk\",\"text\":\"streamed \"}\n\ndata: {\"type\":\"chunk\",\"text\":\"answer\"}\n\ndata: {\"type\":\"done\"}\n\n"
	f := newGeminiFreeFakeRelay(t, frames, http.StatusOK, "")
	req, rec := geminiFreeTestRequest(t, f, `{"model":"gfree/3","messages":[{"role":"user","content":"hi"}],"stream":true}`, true)
	if err := ForwardGeminiFree(rec, req); err != nil {
		t.Fatalf("execute: %v", err)
	}
	body := rec.Body.String()
	if !strings.Contains(body, `"content":"streamed "`) || !strings.Contains(body, `"content":"answer"`) {
		t.Errorf("stream body missing content: %s", body)
	}
	if !strings.Contains(body, `"finish_reason":"stop"`) {
		t.Errorf("stream body missing stop: %s", body)
	}
	if strings.Count(body, "data: [DONE]") != 1 {
		t.Errorf("DONE count = %d, want exactly 1: %s", strings.Count(body, "data: [DONE]"), body)
	}
	f.mu.Lock()
	sent := f.lastBody
	f.mu.Unlock()
	// Preset 3 is flash-lite, and its default persona does not exist, so
	// no systemInstruction is sent at all.
	if sent["model"] != "gemini-3.1-flash-lite" || sent["customModelId"] != "gemini-3.1-flash-lite" {
		t.Errorf("preset 3 = %v/%v", sent["model"], sent["customModelId"])
	}
	if _, ok := sent["systemInstruction"]; ok {
		t.Errorf("systemInstruction sent for flash-lite: %v", sent["systemInstruction"])
	}
}

func TestForwardGeminiFreeUpstreamErrors(t *testing.T) {
	// 429 passes through; any other non-2xx becomes a 502 carrying the
	// upstream snippet, like the reference.
	f := newGeminiFreeFakeRelay(t, "", http.StatusTooManyRequests, "slow down")
	req, rec := geminiFreeTestRequest(t, f, `{"model":"gfree/gemini-3.1-flash","messages":[{"role":"user","content":"hi"}]}`, false)
	err := ForwardGeminiFree(rec, req)
	var upErr *proxy.UpstreamError
	if !errors.As(err, &upErr) || upErr.StatusCode != http.StatusTooManyRequests {
		t.Fatalf("429 err = %v, want a 429 UpstreamError", err)
	}

	f = newGeminiFreeFakeRelay(t, "", http.StatusInternalServerError, "relay exploded")
	req, rec = geminiFreeTestRequest(t, f, `{"model":"gfree/gemini-3.1-flash","messages":[{"role":"user","content":"hi"}]}`, false)
	err = ForwardGeminiFree(rec, req)
	if !errors.As(err, &upErr) || upErr.StatusCode != http.StatusBadGateway {
		t.Fatalf("500 err = %v, want a 502 UpstreamError", err)
	}
	if !strings.Contains(upErr.Error(), "relay exploded") {
		t.Errorf("502 message = %q, want the upstream snippet", upErr.Error())
	}
}

func TestForwardGeminiFreeEmptyMessages(t *testing.T) {
	f := newGeminiFreeFakeRelay(t, "", http.StatusOK, "")
	req, rec := geminiFreeTestRequest(t, f, `{"model":"gfree/gemini-3.1-flash","messages":[]}`, false)
	err := ForwardGeminiFree(rec, req)
	var upErr *proxy.UpstreamError
	if !errors.As(err, &upErr) || upErr.StatusCode != http.StatusBadRequest {
		t.Fatalf("empty err = %v, want a 400 UpstreamError", err)
	}
	if f.lastReq != nil {
		t.Error("empty messages still dialed the relay")
	}
}
