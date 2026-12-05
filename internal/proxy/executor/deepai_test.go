// ZRouterX — DeepAI Free chat executor tests (port(serenhope) deepai.js).
// Offline: the upstream is an httptest fake, so no DeepAI call is ever made.
package executor

import (
	"context"
	"errors"
	"fmt"
	"net/http"
	"net/http/httptest"
	"net/url"
	"strings"
	"testing"

	json "encoding/json/v2"

	"zrouterx/proxy/internal/providers"
	"zrouterx/proxy/internal/proxy"
	"zrouterx/proxy/internal/translator"
)

func TestDeepaiMD5Reversed(t *testing.T) {
	// md5("abc") = 900150983cd24fb0d6963f7d28e17f72 (RFC 1321 vector).
	if got := deepaiMD5Reversed("abc"); got != "27f71e82d7f3696d0bf42dc389051009" {
		t.Errorf("md5Reversed(abc) = %q", got)
	}
	if got := deepaiMD5Reversed(""); got != "e7248fce8990089e402b00f89dc8d14d" {
		t.Errorf("md5Reversed(\"\") = %q", got)
	}
}

func TestDeepaiBuildAPIKey(t *testing.T) {
	key, err := deepaiBuildAPIKey()
	if err != nil {
		t.Fatalf("build: %v", err)
	}
	parts := strings.Split(key, "-")
	if len(parts) != 3 || parts[0] != "tryit" || len(parts[1]) != 11 || len(parts[2]) != 32 {
		t.Fatalf("key = %q, want tryit-<11 digits>-<32 hex>", key)
	}
	for _, c := range parts[1] {
		if c < '0' || c > '9' {
			t.Fatalf("digits = %q, want decimal only", parts[1])
		}
	}
	// Verify the chain: first = md5Reversed(UA + digits + salt), second =
	// md5Reversed(UA + first), third = md5Reversed(UA + second).
	first := deepaiMD5Reversed(deepaiBrowserUA + parts[1] + deepaiSignatureSalt)
	second := deepaiMD5Reversed(deepaiBrowserUA + first)
	if want := deepaiMD5Reversed(deepaiBrowserUA + second); parts[2] != want {
		t.Errorf("third = %q, want %q", parts[2], want)
	}
}

func TestDeepaiBuildChatHistory(t *testing.T) {
	plain := deepaiChatRequest{
		Messages: []translator.OpenAIMessage{
			{Role: "system", Content: "be brief"},
			{Role: "user", Content: "hello"},
		},
	}
	history := deepaiBuildChatHistory(plain)
	if len(history) != 1 || history[0]["role"] != "user" {
		t.Fatalf("plain history = %+v", history)
	}
	if history[0]["content"] != "be brief\n\nhello" {
		t.Errorf("system fold = %q", history[0]["content"])
	}

	empty := deepaiChatRequest{}
	history = deepaiBuildChatHistory(empty)
	if len(history) != 1 || history[0]["content"] != "Hello" {
		t.Errorf("empty history = %+v", history)
	}

	withTools := deepaiChatRequest{
		Messages: []translator.OpenAIMessage{
			{Role: "user", Content: "list files"},
		},
		Tools: []any{map[string]any{
			"type":     "function",
			"function": map[string]any{"name": "list_files", "description": "list", "parameters": map[string]any{"type": "object", "properties": map[string]any{}}},
		}},
	}
	history = deepaiBuildChatHistory(withTools)
	joined := ""
	for _, turn := range history {
		joined += turn["content"] + "\n"
	}
	if !strings.Contains(joined, "[System instruction]: You have access to tools") {
		t.Errorf("tool instructions missing: %q", joined)
	}
	if !strings.Contains(joined, "list_files") || !strings.Contains(joined, "highest priority") {
		t.Errorf("tool schema/reminder missing: %q", joined)
	}
	if !strings.Contains(joined, "list files") {
		t.Errorf("user turn lost: %q", joined)
	}

	toolResult := deepaiChatRequest{
		Messages: []translator.OpenAIMessage{
			{Role: "user", Content: "list files"},
			{Role: "assistant", Content: "", ToolCalls: []translator.OpenAIToolCall{
				{Function: translator.OpenAIFunctionCall{Name: "list_files", Arguments: `{"path": "."}`}},
			}},
			{Role: "tool", Content: "README.md"},
		},
		Tools: []any{map[string]any{
			"type":     "function",
			"function": map[string]any{"name": "list_files", "parameters": map[string]any{"type": "object"}},
		}},
	}
	history = deepaiBuildChatHistory(toolResult)
	joined = ""
	for _, turn := range history {
		joined += turn["role"] + ": " + turn["content"] + "\n"
	}
	if !strings.Contains(joined, "```tool_call") || !strings.Contains(joined, `"name": "list_files"`) {
		t.Errorf("assistant tool_calls not folded to fence: %q", joined)
	}
	if !strings.Contains(joined, "<<TOOL_RESULT>>") || !strings.Contains(joined, "README.md") {
		t.Errorf("tool result not folded: %q", joined)
	}
	// A latest turn that is a tool result already ends with the stop
	// condition, so no "call a tool NOW" reminder may follow it.
	if strings.Contains(joined, "highest priority") {
		t.Errorf("reminder must not follow a tool result: %q", joined)
	}
}

func TestDeepaiModel(t *testing.T) {
	cases := []struct {
		requested string
		bodyModel string
		want      string
	}{
		{"deepai-free/deepseek-v4.1-flash", "", "deepseek-v4.1-flash"},
		{"", "glm-5.3-flash", "glm-5.3-flash"},
		{"", "", "standard"},
		{"deepai-free/", "", "standard"},
	}
	for _, tc := range cases {
		got := deepaiModel(tc.requested, deepaiChatRequest{Model: tc.bodyModel})
		if got != tc.want {
			t.Errorf("model(%q, %q) = %q, want %q", tc.requested, tc.bodyModel, got, tc.want)
		}
	}
}

func TestDeepaiEndpointFor(t *testing.T) {
	if got := deepaiEndpointFor(""); got != deepaiEndpoint {
		t.Errorf("empty base = %q", got)
	}
	if got := deepaiEndpointFor("https://api.deepai.org"); got != deepaiEndpoint {
		t.Errorf("registry base = %q", got)
	}
	if got := deepaiEndpointFor("http://127.0.0.1:9/"); got != "http://127.0.0.1:9/hacking_is_a_serious_crime" {
		t.Errorf("custom base = %q", got)
	}
}

// deepaiFakeServer answers like the real endpoint (plain text) while
// recording what the executor sent.
type deepaiFakeServer struct {
	server   *httptest.Server
	lastReq  *http.Request
	lastForm url.Values
	reply    string
	status   int
}

func newDeepaiFakeServer(t *testing.T, reply string, status int) *deepaiFakeServer {
	t.Helper()
	f := &deepaiFakeServer{reply: reply, status: status}
	f.server = httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		f.lastReq = r
		_ = r.ParseForm()
		f.lastForm = r.PostForm
		w.WriteHeader(status)
		_, _ = fmt.Fprint(w, reply)
	}))
	t.Cleanup(f.server.Close)
	return f
}

func deepaiTestRequest(t *testing.T, f *deepaiFakeServer, body string, stream bool) (*Request, *httptest.ResponseRecorder) {
	t.Helper()
	req := &Request{
		Ctx:      proxy.WithAllowLoopback(context.Background()),
		Client:   f.server.Client(),
		Config:   &providers.ProviderConfig{BaseURL: f.server.URL, NoAuth: true},
		Provider: "deepai-free",
		Body:     []byte(body),
		IsStream: stream,
	}
	return req, httptest.NewRecorder()
}

func TestForwardDeepAIJSON(t *testing.T) {
	f := newDeepaiFakeServer(t, "Hello there", http.StatusOK)
	req, rec := deepaiTestRequest(t, f, `{"model":"deepai-free/deepseek-v4.1-flash","messages":[{"role":"user","content":"hi"}]}`, false)
	if err := ForwardDeepAI(rec, req); err != nil {
		t.Fatalf("execute: %v", err)
	}
	if rec.Code != http.StatusOK {
		t.Fatalf("status = %d, body = %s", rec.Code, rec.Body.String())
	}
	if f.lastReq == nil || f.lastReq.URL.Path != "/hacking_is_a_serious_crime" {
		t.Fatalf("path = %v", f.lastReq.URL)
	}
	if got := f.lastReq.Header.Get("Content-Type"); !strings.HasPrefix(got, "application/x-www-form-urlencoded") {
		t.Errorf("content-type = %q", got)
	}
	if got := f.lastReq.Header.Get("api-key"); !strings.HasPrefix(got, "tryit-") {
		t.Errorf("api-key = %q, want tryit- prefix", got)
	}
	if got := f.lastReq.Header.Get("Referer"); got != "https://deepai.org/chat" {
		t.Errorf("referer = %q", got)
	}
	if got := f.lastForm.Get("chat_style"); got != "chat" {
		t.Errorf("chat_style = %q", got)
	}
	if got := f.lastForm.Get("model"); got != "deepseek-v4.1-flash" {
		t.Errorf("model = %q", got)
	}
	if got := f.lastForm.Get("session_uuid"); got == "" {
		t.Errorf("session_uuid empty")
	}
	var history []map[string]string
	if err := json.Unmarshal([]byte(f.lastForm.Get("chatHistory")), &history); err != nil {
		t.Fatalf("chatHistory: %v", err)
	}
	if len(history) != 1 || history[0]["content"] != "hi" {
		t.Errorf("chatHistory = %+v", history)
	}

	var completion struct {
		ID      string `json:"id"`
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
			PromptTokens     int  `json:"prompt_tokens"`
			CompletionTokens int  `json:"completion_tokens"`
			Estimated        bool `json:"estimated"`
		} `json:"usage"`
	}
	if err := json.Unmarshal(rec.Body.Bytes(), &completion); err != nil {
		t.Fatalf("unmarshal completion: %v (%s)", err, rec.Body.String())
	}
	if completion.Object != "chat.completion" || completion.Model != "deepseek-v4.1-flash" {
		t.Errorf("completion = %+v", completion)
	}
	if len(completion.Choices) != 1 || completion.Choices[0].Message.Content != "Hello there" || completion.Choices[0].FinishReason != "stop" {
		t.Errorf("choices = %+v", completion.Choices)
	}
	if !completion.Usage.Estimated || completion.Usage.CompletionTokens <= 0 {
		t.Errorf("usage = %+v", completion.Usage)
	}
}

func TestForwardDeepAIStream(t *testing.T) {
	f := newDeepaiFakeServer(t, "streamed answer", http.StatusOK)
	req, rec := deepaiTestRequest(t, f, `{"model":"deepai-free/standard","messages":[{"role":"user","content":"hi"}],"stream":true}`, true)
	if err := ForwardDeepAI(rec, req); err != nil {
		t.Fatalf("execute: %v", err)
	}
	body := rec.Body.String()
	if !strings.Contains(body, `"content":"streamed answer"`) {
		t.Errorf("stream body missing content: %s", body)
	}
	if !strings.Contains(body, `"finish_reason":"stop"`) {
		t.Errorf("stream body missing stop: %s", body)
	}
	if !strings.HasSuffix(strings.TrimSpace(body), "data: [DONE]") {
		t.Errorf("stream body must end with exactly one [DONE]: %s", body)
	}
	if strings.Count(body, "data: [DONE]") != 1 {
		t.Errorf("stream body has %d [DONE] lines: %s", strings.Count(body, "data: [DONE]"), body)
	}
}

func TestForwardDeepAIToolCalls(t *testing.T) {
	reply := "Sure — calling it now.\n```tool_call\n{\"name\": \"list_files\", \"arguments\": {\"path\": \".\"}}\n```"
	f := newDeepaiFakeServer(t, reply, http.StatusOK)
	body := `{"model":"deepai-free/deepseek-v4.1-flash","messages":[{"role":"user","content":"list files"}],"tools":[{"type":"function","function":{"name":"list_files","description":"list","parameters":{"type":"object","properties":{}}}}]}`
	req, rec := deepaiTestRequest(t, f, body, false)
	if err := ForwardDeepAI(rec, req); err != nil {
		t.Fatalf("execute: %v", err)
	}
	var completion struct {
		Choices []struct {
			Message struct {
				Content   *string `json:"content"`
				ToolCalls []struct {
					ID       string `json:"id"`
					Type     string `json:"type"`
					Function struct {
						Name      string `json:"name"`
						Arguments string `json:"arguments"`
					} `json:"function"`
				} `json:"tool_calls"`
			} `json:"message"`
			FinishReason string `json:"finish_reason"`
		} `json:"choices"`
	}
	if err := json.Unmarshal(rec.Body.Bytes(), &completion); err != nil {
		t.Fatalf("unmarshal: %v (%s)", err, rec.Body.String())
	}
	if len(completion.Choices) != 1 || completion.Choices[0].FinishReason != "tool_calls" {
		t.Fatalf("choices = %+v", completion.Choices)
	}
	msg := completion.Choices[0].Message
	if len(msg.ToolCalls) != 1 || msg.ToolCalls[0].Function.Name != "list_files" {
		t.Fatalf("tool_calls = %+v", msg.ToolCalls)
	}
	if msg.ToolCalls[0].Function.Arguments != `{"path":"."}` {
		t.Errorf("arguments = %q", msg.ToolCalls[0].Function.Arguments)
	}
	// The fence is stripped from the visible content.
	if msg.Content != nil && strings.Contains(*msg.Content, "tool_call") {
		t.Errorf("content still carries the fence: %q", *msg.Content)
	}
	// The folded prompt carried the tool protocol upstream.
	if !strings.Contains(f.lastForm.Get("chatHistory"), "[System instruction]: You have access to tools") {
		t.Errorf("chatHistory lacks tool instructions: %s", f.lastForm.Get("chatHistory"))
	}
}

func TestForwardDeepAIUpstreamError(t *testing.T) {
	// 400, not 502: proxy.DoRequest retries retryable statuses, so a 502
	// fake would burn ~9s of backoff before the executor sees it. The
	// assertion is the same — a non-2xx upstream becomes an UpstreamError
	// carrying that status — and the retry behaviour belongs to the
	// transport, not this executor.
	f := newDeepaiFakeServer(t, "upstream unhappy", http.StatusBadRequest)
	req, rec := deepaiTestRequest(t, f, `{"model":"deepai-free/standard","messages":[{"role":"user","content":"hi"}]}`, false)
	err := ForwardDeepAI(rec, req)
	if err == nil {
		t.Fatalf("expected an error for a 400 upstream, got status %d", rec.Code)
	}
	var upErr *proxy.UpstreamError
	if !errors.As(err, &upErr) || upErr.StatusCode != http.StatusBadRequest {
		t.Errorf("error = %v, want UpstreamError 400", err)
	}
}
