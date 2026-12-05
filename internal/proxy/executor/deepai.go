// ZRouterX — DeepAI Free chat executor (port(serenhope) open-sse/executors/deepai.js
// at 7c60ead, with the shared tool-folding bridge from
// open-sse/executors/webCookieToolBridge.js at the same pin).
//
// The upstream is a public chat endpoint behind a per-request MD5 signature —
// no account, email or captcha. The request is a form post to
// /hacking_is_a_serious_crime carrying the model, a random session UUID and
// the transcript as chatHistory; the answer comes back as plain text, which
// this executor wraps as an OpenAI chat completion (JSON or SSE).
//
// Serenhope removed this provider 2026-11-30 (3af7e4f) without a stated
// reason, so upstream liveness is unverified: a real call may already be dead
// upstream, and only a live request can tell. The endpoint is text-only — no
// vision, search or reasoning — and tool calling works through prompt-folding
// (the shared web-cookie bridge): the tool schemas are written into the
// prompt and a fenced ```tool_call block in the reply is parsed back into
// standard tool_calls. A request without tools behaves exactly like a plain
// chat turn.
package executor

import (
	"bytes"
	"context"
	"crypto/md5"
	"crypto/rand"
	"encoding/hex"
	"errors"
	"fmt"
	"io"
	"math/big"
	"net/http"
	"net/url"
	"strings"
	"time"

	json "encoding/json/v2"

	"github.com/google/uuid"

	"zrouterx/proxy/internal/proxy"
	"zrouterx/proxy/internal/translator"
)

// DeepAI Free chat endpoint and signature constants, matching serenhope's
// deepai.js: the api-key is tryit-<11 random digits>-<third>, where each
// link is the reversed hex MD5 of the browser UA plus the previous link,
// salted once with the fixed sentence below.
const (
	deepaiEndpoint      = "https://api.deepai.org/hacking_is_a_serious_crime"
	deepaiSignatureSalt = "hackers_become_a_little_stinkier_every_time_they_hack"
	deepaiBrowserUA     = "Mozilla/5.0 (Windows NT 10.0; Win64; x64) AppleWebKit/537.36 (KHTML, like Gecko) Chrome/130.0.0.0 Safari/537.36"
	deepaiDefaultModel  = "standard"
)

// deepaiMD5Reversed is md5Reversed from deepai.js: the hex MD5 digest with
// its characters reversed.
func deepaiMD5Reversed(value string) string {
	sum := md5.Sum([]byte(value))
	hexed := hex.EncodeToString(sum[:])
	runes := []rune(hexed)
	for i, j := 0, len(runes)-1; i < j; i, j = i+1, j-1 {
		runes[i], runes[j] = runes[j], runes[i]
	}
	return string(runes)
}

// deepaiBuildAPIKey mints one per-request signature. The 11 digits come from
// crypto/rand; a failure there fails the request rather than reusing a
// predictable key.
func deepaiBuildAPIKey() (string, error) {
	n, err := rand.Int(rand.Reader, big.NewInt(90000000000))
	if err != nil {
		return "", fmt.Errorf("deepai signature random: %w", err)
	}
	digits := fmt.Sprintf("%d", 10000000000+n.Int64())
	first := deepaiMD5Reversed(deepaiBrowserUA + digits + deepaiSignatureSalt)
	second := deepaiMD5Reversed(deepaiBrowserUA + first)
	third := deepaiMD5Reversed(deepaiBrowserUA + second)
	return "tryit-" + digits + "-" + third, nil
}

// deepaiChatRequest is the OpenAI-shaped request the executor reads. Tools
// and tool_choice stay untyped (any) because the bridge consumes them that
// way; messages are the typed translator shape so the transcript folding can
// read tool_calls and content blocks.
type deepaiChatRequest struct {
	Model      string                     `json:"model"`
	Messages   []translator.OpenAIMessage `json:"messages"`
	Tools      []any                      `json:"tools"`
	Functions  []any                      `json:"functions"`
	ToolChoice any                        `json:"tool_choice"`
}

// deepaiHasTools reports whether the request asks for tool calling, in the
// bridge's sense: a non-empty tools array, or the legacy functions array.
func deepaiHasTools(body deepaiChatRequest) bool {
	return len(body.Tools) > 0 || len(body.Functions) > 0
}

// deepaiContentText flattens one message's content to plain text (string
// passes through; content blocks contribute their text parts; anything else
// is empty). The endpoint is text-only, so image parts are dropped here
// rather than sent upstream.
func deepaiContentText(content any) string {
	switch v := content.(type) {
	case nil:
		return ""
	case string:
		return v
	case []any:
		var parts []string
		for _, raw := range v {
			switch p := raw.(type) {
			case string:
				if p != "" {
					parts = append(parts, p)
				}
			case map[string]any:
				if text, _ := p["text"].(string); text != "" {
					parts = append(parts, text)
				}
			}
		}
		return strings.Join(parts, "\n")
	case map[string]any:
		text, _ := v["text"].(string)
		return text
	default:
		return ""
	}
}

// deepaiToolResultLine marks a tool result the way the shared bridge does, so
// a model that reads the transcript knows where a result ends.
func deepaiToolResultLine(text, name string) string {
	if name == "" {
		name = "tool"
	}
	return fmt.Sprintf("%s %s: %s %s", ToolResultMarker, name, text, ToolResultMarker)
}

// deepaiBuildChatHistory folds the request into DeepAI's chatHistory shape —
// a port of buildChatHistory in deepai.js. A client that sent tools gets the
// shared tool protocol (schema, transcript turns, tail reminder) written
// into the first turn, and its assistant tool_calls / tool results are
// flattened to prose, because the upstream only understands user/assistant
// text. System turns are folded into the first turn's head. Without tools
// the history is the plain transcript, so a no-tool request behaves exactly
// like a plain chat turn.
func deepaiBuildChatHistory(body deepaiChatRequest) []map[string]string {
	toolMode := deepaiHasTools(body)
	var instructions, reminder string
	if toolMode {
		instructions = BuildWebCookieToolInstructions(body.Tools, body.ToolChoice, "fenced")
		rule := ParseToolChoiceRule(body.ToolChoice)
		reminder = BuildWebCookieToolReminder("fenced", rule)
	}

	history := make([]map[string]string, 0, len(body.Messages)+1)
	var systemParts []string
	for _, message := range body.Messages {
		switch message.Role {
		case "tool":
			text := deepaiContentText(message.Content)
			if text == "" {
				continue
			}
			// The typed message carries no tool name (translator.OpenAIMessage
			// has none), so the marker names the generic channel, the same
			// way the Go bridge's transcript renderer does.
			history = append(history, map[string]string{
				"role":    "user",
				"content": deepaiToolResultLine(text, "") + "\n\nThis is the result of the tool call you just made. If it answers the request, reply with the final answer in plain text and no tool_call block; call a tool again only if something is still missing.",
			})
		case "assistant":
			if len(message.ToolCalls) > 0 {
				text := deepaiContentText(message.Content)
				var blocks []string
				for _, tc := range message.ToolCalls {
					args := tc.Function.Arguments
					if strings.TrimSpace(args) == "" {
						args = "{}"
					}
					blocks = append(blocks, fmt.Sprintf("%s\n{\"name\": %s, \"arguments\": %s}\n%s",
						ToolFenceOpen, quoteJSON(tc.Function.Name), args, ToolFenceClose))
				}
				content := strings.Join(blocks, "\n")
				if text != "" {
					content = text + "\n" + content
				}
				history = append(history, map[string]string{"role": "assistant", "content": content})
				continue
			}
			text := deepaiContentText(message.Content)
			if text == "" {
				continue
			}
			history = append(history, map[string]string{"role": "assistant", "content": text})
		case "system":
			text := deepaiContentText(message.Content)
			if text != "" {
				systemParts = append(systemParts, text)
			}
		case "user":
			text := deepaiContentText(message.Content)
			if text == "" {
				continue
			}
			history = append(history, map[string]string{"role": "user", "content": text})
		default:
			text := deepaiContentText(message.Content)
			if text == "" {
				continue
			}
			history = append(history, map[string]string{"role": "user", "content": text})
		}
	}

	if instructions != "" {
		if len(history) > 0 {
			history[0]["content"] = instructions + "\n\n" + history[0]["content"]
		} else {
			history = append(history, map[string]string{"role": "user", "content": instructions})
		}
	}
	if reminder != "" {
		lastIsToolResult := len(history) > 0 && strings.Contains(history[len(history)-1]["content"], ToolResultMarker)
		if !lastIsToolResult {
			appended := false
			for i := len(history) - 1; i >= 0; i-- {
				if history[i]["role"] == "user" {
					history[i]["content"] = history[i]["content"] + "\n\n" + reminder
					appended = true
					break
				}
			}
			if !appended {
				history = append(history, map[string]string{"role": "user", "content": reminder})
			}
		}
	}
	if len(systemParts) > 0 {
		joined := strings.Join(systemParts, "\n\n")
		if len(history) > 0 {
			history[0]["content"] = joined + "\n\n" + history[0]["content"]
		} else {
			history = append(history, map[string]string{"role": "user", "content": joined})
		}
	}
	if len(history) == 0 {
		history = append(history, map[string]string{"role": "user", "content": "Hello"})
	}
	return history
}

// quoteJSON renders a string as a JSON string literal.
func quoteJSON(s string) string {
	encoded, _ := json.Marshal(s)
	return string(encoded)
}

// deepaiModel strips the provider prefix the caller may have typed
// ("deepai-free/deepseek-v4.1-flash") and falls back to the default model
// when the request names none.
func deepaiModel(requested string, body deepaiChatRequest) string {
	raw := strings.TrimSpace(requested)
	if raw == "" {
		raw = strings.TrimSpace(body.Model)
	}
	raw = strings.TrimPrefix(raw, "deepai-free/")
	if raw == "" {
		return deepaiDefaultModel
	}
	return raw
}

// deepaiUsage estimates the token counts the way serenhope does: the prompt
// from the text the client sent (messages plus tool definitions), the
// completion from the answer text plus any recovered tool calls, on the
// repo's four-characters-per-token convention with the CJK adjustment.
func deepaiUsage(body deepaiChatRequest, content string, calls []WebCookieToolCall) map[string]any {
	var promptParts []string
	for _, m := range body.Messages {
		if text := deepaiContentText(m.Content); text != "" {
			promptParts = append(promptParts, text)
		}
	}
	if len(body.Tools) > 0 {
		if encoded, err := json.Marshal(body.Tools); err == nil {
			promptParts = append(promptParts, string(encoded))
		}
	}
	promptTokens := geminiWebEstimateTokens(strings.Join(promptParts, "\n"))
	outputText := content
	if len(calls) > 0 {
		if encoded, err := json.Marshal(calls); err == nil {
			outputText = content + string(encoded)
		}
	}
	completionTokens := geminiWebEstimateTokens(outputText)
	return map[string]any{
		"prompt_tokens":     promptTokens,
		"completion_tokens": completionTokens,
		"total_tokens":      promptTokens + completionTokens,
		"estimated":         true,
	}
}

// deepaiEndpointFor resolves the chat endpoint from the provider's BaseURL
// (host root, "https://api.deepai.org" in the registry) so a connection-level
// baseUrl override — and a test fake — is honoured; an empty base falls back
// to the fixed upstream endpoint.
func deepaiEndpointFor(base string) string {
	base = strings.TrimRight(strings.TrimSpace(base), "/")
	if base == "" {
		return deepaiEndpoint
	}
	return base + "/hacking_is_a_serious_crime"
}

// deepaiGuard applies the same SSRF dispatch guard the other web executors
// use (syntxGuard): the endpoint is a fixed https URL, so the guard only
// ever rejects a deployment that forbids egress to it.
func deepaiGuard(ctx context.Context, endpoint string) (context.Context, error) {
	allowLocal := proxy.AllowPrivateProviderURLs() || proxy.IsPrivateNetworkingAllowed() || proxy.IsLoopbackAllowed(ctx)
	if err := proxy.AssertDispatchURLAllowed(endpoint, allowLocal); err != nil {
		return ctx, proxy.UpstreamFailure(http.StatusBadRequest, "DeepAI endpoint blocked by SSRF guard")
	}
	if allowLocal {
		ctx = proxy.WithAllowLoopback(ctx)
	}
	return ctx, nil
}

// ForwardDeepAI is the executor for deepai-free. It posts the folded
// transcript as a form, reads the plain-text answer whole (the upstream
// never streams), and wraps it as an OpenAI completion — JSON, or SSE
// frames when the client asked to stream.
func ForwardDeepAI(w http.ResponseWriter, req *Request) error {
	if req.Config == nil {
		return proxy.UpstreamFailure(http.StatusBadGateway, "DeepAI provider config missing")
	}
	ctx := reqCtx(req)
	body := req.Body
	if req.ClaudeClient {
		converted, err := translator.TranslateClaudeToOpenAI(body)
		if err != nil {
			return proxy.UpstreamFailure(http.StatusBadRequest, "translate Claude request: "+err.Error())
		}
		body = converted
	}
	if translator.IsResponsesClient(ctx) {
		converted, err := translator.ResponsesToChatRequest(body)
		if err != nil {
			return proxy.UpstreamFailure(http.StatusBadRequest, "translate Responses request: "+err.Error())
		}
		body = converted.Body
		ctx = translator.WithResponsesBridge(ctx)
	}
	req.Ctx = ctx

	var parsed deepaiChatRequest
	if err := json.Unmarshal(body, &parsed); err != nil {
		return proxy.UpstreamFailure(http.StatusBadRequest, "parse DeepAI request: "+err.Error())
	}
	model := deepaiModel(req.ModelName, parsed)
	history := deepaiBuildChatHistory(parsed)
	historyJSON, err := json.Marshal(history)
	if err != nil {
		return proxy.UpstreamFailure(http.StatusBadGateway, "encode DeepAI chat history")
	}

	apiKey, err := deepaiBuildAPIKey()
	if err != nil {
		return proxy.UpstreamFailure(http.StatusBadGateway, err.Error())
	}
	form := url.Values{
		"chat_style":   {"chat"},
		"model":        {model},
		"session_uuid": {uuid.NewString()},
		"chatHistory":  {string(historyJSON)},
	}
	headers := map[string]string{
		"Content-Type": "application/x-www-form-urlencoded",
		"User-Agent":   deepaiBrowserUA,
		"api-key":      apiKey,
		"Referer":      "https://deepai.org/chat",
		"Origin":       "https://deepai.org",
		"Accept":       "*/*",
	}

	ctx, err = deepaiGuard(ctx, deepaiEndpointFor(req.Config.BaseURL))
	if err != nil {
		return err
	}
	client := req.Client
	if client == nil {
		client = http.DefaultClient
	}
	resp, err := proxy.DoRequest(ctx, client, http.MethodPost, deepaiEndpointFor(req.Config.BaseURL), headers, []byte(form.Encode()))
	if err != nil {
		// DoRequest already turns a non-200 upstream into an UpstreamError
		// carrying its status: pass it through untouched so the fallback
		// chain classifies a 401/403/429/5xx by the real code instead of a
		// collapsed 502. Only a transport failure becomes "connect failed".
		var upErr *proxy.UpstreamError
		if errors.As(err, &upErr) {
			return upErr
		}
		return proxy.UpstreamFailure(http.StatusBadGateway, "DeepAI connect failed")
	}
	defer func() { _ = resp.Body.Close() }()
	raw, err := io.ReadAll(io.LimitReader(resp.Body, 10<<20))
	if err != nil {
		return proxy.UpstreamFailure(http.StatusBadGateway, "read DeepAI response")
	}
	// DoRequest only returns a response on HTTP 200 — any other status
	// arrives above as an UpstreamError — so the body here is the answer.
	text := strings.TrimSpace(string(raw))

	id := fmt.Sprintf("chatcmpl-%s", randomHexID(12))
	created := time.Now().Unix()
	toolMode := deepaiHasTools(parsed)
	content, calls := text, []WebCookieToolCall(nil)
	if toolMode {
		content, calls = ParseWebCookieToolCallReply(text)
	}
	usage := deepaiUsage(parsed, content, calls)

	if req.IsStream {
		return execSSEStream(w, strings.NewReader(deepaiFrames(content, calls, id, model, created, usage)), req)
	}
	return jsonResponse(req.Ctx, w, bytes.NewReader(deepaiCompletion(content, calls, id, model, created, usage)), req.TranslateResp, req.ResponseBuf)
}

// randomHexID returns n random bytes as hex, for completion ids.
func randomHexID(n int) string {
	buf := make([]byte, n)
	if _, err := rand.Read(buf); err != nil {
		return fmt.Sprintf("%x", time.Now().UnixNano())
	}
	return hex.EncodeToString(buf)
}

// deepaiChunk renders one SSE data frame.
func deepaiChunk(id, model string, delta map[string]any, finishReason string, usage map[string]any, created int64) string {
	choice := map[string]any{"index": 0, "delta": delta}
	if finishReason != "" {
		choice["finish_reason"] = finishReason
	} else {
		choice["finish_reason"] = nil
	}
	chunk := map[string]any{
		"id": id, "object": "chat.completion.chunk", "created": created, "model": model,
		"choices": []any{choice},
	}
	if usage != nil {
		chunk["usage"] = usage
	}
	encoded, _ := json.Marshal(chunk)
	return "data: " + string(encoded) + "\n\n"
}

// deepaiFrames renders the whole answer as SSE frames, mirroring serenhope's
// streamResponse: one content chunk, one chunk per recovered tool call, a
// finish chunk, then exactly one [DONE].
func deepaiFrames(content string, calls []WebCookieToolCall, id, model string, created int64, usage map[string]any) string {
	var out strings.Builder
	if content != "" {
		out.WriteString(deepaiChunk(id, model, map[string]any{"role": "assistant", "content": content}, "", nil, created))
	}
	if len(calls) > 0 {
		for i, call := range calls {
			args, _ := json.Marshal(call.Arguments)
			out.WriteString(deepaiChunk(id, model, map[string]any{
				"tool_calls": []any{map[string]any{
					"index": i,
					"id":    GenerateWebCookieToolCallID(),
					"type":  "function",
					"function": map[string]any{
						"name":      call.Name,
						"arguments": string(args),
					},
				}},
			}, "", nil, created))
		}
		out.WriteString(deepaiChunk(id, model, map[string]any{}, "tool_calls", nil, created))
	} else {
		out.WriteString(deepaiChunk(id, model, map[string]any{}, "stop", usage, created))
	}
	out.WriteString("data: [DONE]\n\n")
	return out.String()
}

// deepaiCompletion renders the non-stream OpenAI completion, mirroring
// serenhope's jsonResponse: content is null when the reply carried only
// tool calls, tool_calls carry call_<name>_<base36> ids, and the finish
// reason follows the calls.
func deepaiCompletion(content string, calls []WebCookieToolCall, id, model string, created int64, usage map[string]any) []byte {
	var contentValue any
	if content != "" {
		contentValue = content
	}
	message := map[string]any{"role": "assistant", "content": contentValue}
	finishReason := "stop"
	if len(calls) > 0 {
		var toolCalls []any
		for _, call := range calls {
			args, _ := json.Marshal(call.Arguments)
			toolCalls = append(toolCalls, map[string]any{
				"id":   GenerateWebCookieToolCallID(),
				"type": "function",
				"function": map[string]any{
					"name":      call.Name,
					"arguments": string(args),
				},
			})
		}
		message["tool_calls"] = toolCalls
		finishReason = "tool_calls"
	}
	completion := map[string]any{
		"id": id, "object": "chat.completion", "created": created, "model": model,
		"choices": []any{map[string]any{
			"index": 0, "message": message, "finish_reason": finishReason,
		}},
		"usage": usage,
	}
	encoded, _ := json.Marshal(completion)
	return encoded
}
