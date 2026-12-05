// ZRouterX — Gemini Free chat executor (port(serenhope)
// open-sse/executors/gemini-free.js + open-sse/providers/registry/gemini-free.js).
//
// Anonymous Gemini web chat: no cookie, no API key. The direct web endpoint
// 429s any datacenter IP, so the relay at leovandyz.web.id speaks the web
// endpoint for us. The relay contract, from the executor source:
//
//	POST https://leovandyz.web.id/api/chat/stream (override with the
//	GEMINI_FREE_URL environment, ZROUTERX_GEMINI_FREE_URL first)
//	JSON body {model, messages:[{role, content, attachments}], stream:true,
//	customModelId, systemInstruction?, webSearch?}
//	SSE answer: data: {"type":"chunk","text":...} / {"type":"done"} /
//	{"type":"error","message":...}
//
// Only the 3.1 family is honoured upstream: preset numbers 1-6 map onto the
// advertised ids, 2.5-pro/flash are aliased onto 3.1-pro/flash, and any
// unknown id is clamped onto gemini-3.1-flash-lite (the relay echoes the
// requested id back as customModelId). System messages and body.system
// become systemInstruction, prefixed with a per-model default persona for
// 3.1-pro/flash. web_search tool declarations or webSearch/web_search flags
// set webSearch. OpenAI image_url parts become relay attachments
// {type:"image", url, dataUri, mimeType}.
//
// Divergence from the reference: when credentials are present the reference
// delegates to its GeminiWebExecutor. ZRouterX does not: gfree is a NoAuth
// provider, so it never carries a credential, and routing its traffic into
// gemini-web would cross two providers that must stay isolated (§3). An
// operator with cookies uses gemini-web directly.
//
// Privacy note: every request passes through a third-party relay the
// operator does not control. The registry entry says so in its notice.
package executor

import (
	"bufio"
	"bytes"
	"context"
	"fmt"
	"io"
	"net/http"
	"strings"
	"time"

	json "encoding/json/v2"

	"zrouterx/proxy/internal/envcompat"
	"zrouterx/proxy/internal/log"
	"zrouterx/proxy/internal/proxy"
	"zrouterx/proxy/internal/translator"
)

const (
	// geminiFreeDefaultURL is the public relay from the serenhope registry
	// (transport.baseUrl). A relay URL from the environment wins over it.
	geminiFreeDefaultURL   = "https://leovandyz.web.id/api/chat/stream"
	geminiFreeDefaultModel = "gemini-3.1-flash-lite"
	// geminiFreeTimeout bounds one relay turn, stream included, the way the
	// reference's 120s AbortController does.
	geminiFreeTimeout = 120 * time.Second
	// geminiFreeErrBodyLimit caps the upstream snippet carried in a 502.
	geminiFreeErrBodyLimit = 200
)

// geminiFreePresets maps the reference's preset numbers 1-6 onto the
// advertised ids. A numeric model is a preset, not a version.
var geminiFreePresets = map[string]string{
	"1": "gemini-3.1-pro",
	"2": "gemini-3.1-flash",
	"3": "gemini-3.1-flash-lite",
	"4": "gemini-2.5-pro",
	"5": "gemini-2.5-flash",
	"6": "gemini-2.0-flash-thinking",
}

// geminiFreeUpstreamAliases maps the ids the relay clamps onto the 3.1
// family anyway; sending the 3.1 id directly is the same turn without the
// relay having to guess.
var geminiFreeUpstreamAliases = map[string]string{
	"gemini-2.5-pro":   "gemini-3.1-pro",
	"gemini-2.5-flash": "gemini-3.1-flash",
}

// geminiFreeKnown is every id the relay advertises (PRESETS values).
var geminiFreeKnown = map[string]bool{
	"gemini-3.1-pro":            true,
	"gemini-3.1-flash":          true,
	"gemini-3.1-flash-lite":     true,
	"gemini-2.5-pro":            true,
	"gemini-2.5-flash":          true,
	"gemini-2.0-flash-thinking": true,
}

// geminiFreeDefaultSystem is the per-model default persona the reference
// prefixes onto systemInstruction (3.1-pro/flash only).
var geminiFreeDefaultSystem = map[string]string{
	"gemini-3.1-pro":   "You are Google Gemini 3.1 Pro. Provide deep, accurate, and comprehensive responses.",
	"gemini-3.1-flash": "You are Google Gemini 3.1 Flash. Respond quickly, clearly, and accurately.",
}

// geminiFreeRelayURL resolves the relay URL: environment first
// (ZROUTERX_GEMINI_FREE_URL, then the reference's GEMINI_FREE_URL), then
// the provider config's BaseURL, then the registry default.
func geminiFreeRelayURL(cfgBaseURL string) string {
	if env := strings.TrimSpace(envcompat.Getenv("ZROUTERX_GEMINI_FREE_URL", "GEMINI_FREE_URL")); env != "" {
		return env
	}
	if strings.TrimSpace(cfgBaseURL) != "" {
		return strings.TrimSpace(cfgBaseURL)
	}
	return geminiFreeDefaultURL
}

// geminiFreeChatRequest is the OpenAI chat body the executor accepts.
type geminiFreeChatRequest struct {
	Model        string                     `json:"model"`
	Prompt       string                     `json:"prompt"`
	Messages     []translator.OpenAIMessage `json:"messages"`
	System       any                        `json:"system"`
	WebSearch    bool                       `json:"webSearch"`
	WebSearchAlt bool                       `json:"web_search"`
	Tools        []geminiFreeToolRef        `json:"tools"`
}

// geminiFreeToolRef is the part of a tool declaration the webSearch detector
// reads: a type, or a function name.
type geminiFreeToolRef struct {
	Type     string `json:"type"`
	Function *struct {
		Name string `json:"name"`
	} `json:"function"`
}

// geminiFreeUpstreamMessage is one turn the relay receives.
type geminiFreeUpstreamMessage struct {
	Role        string                 `json:"role"`
	Content     string                 `json:"content"`
	Attachments []geminiFreeAttachment `json:"attachments"`
}

// geminiFreeAttachment is an OpenAI image part translated to the relay shape.
type geminiFreeAttachment struct {
	Type     string `json:"type"`
	URL      string `json:"url"`
	DataURI  string `json:"dataUri"`
	MimeType string `json:"mimeType"`
}

// geminiFreeModel resolves the requested model the way the reference does:
// strip any provider prefix, resolve a preset number, then clamp: a known
// id maps onto its 3.1 upstream alias, anything else onto flash-lite.
// wanted is the id echoed back as customModelId.
func geminiFreeModel(requested, bodyModel string) (wanted, upstream string) {
	raw := strings.TrimSpace(requested)
	if raw == "" {
		raw = strings.TrimSpace(bodyModel)
	}
	if raw == "" {
		// No model anywhere in the request: the relay's own default.
		raw = geminiFreeDefaultModel
	}
	if i := strings.LastIndex(raw, "/"); i >= 0 {
		raw = raw[i+1:]
	}
	if preset, ok := geminiFreePresets[raw]; ok {
		raw = preset
	}
	wanted = raw
	if !geminiFreeKnown[wanted] {
		return wanted, geminiFreeDefaultModel
	}
	if alias, ok := geminiFreeUpstreamAliases[wanted]; ok {
		return wanted, alias
	}
	return wanted, wanted
}

// geminiFreeImagesFromContent converts OpenAI image_url parts to relay
// attachments: a data URI passes straight through, a remote URL is left
// for the relay to fetch.
func geminiFreeImagesFromContent(content any) []geminiFreeAttachment {
	blocks, ok := content.([]any)
	if !ok {
		return nil
	}
	var out []geminiFreeAttachment
	for _, raw := range blocks {
		part, ok := raw.(map[string]any)
		if !ok {
			continue
		}
		typ, _ := part["type"].(string)
		if typ != "image_url" && typ != "image" {
			continue
		}
		url := ""
		switch v := part["image_url"].(type) {
		case string:
			url = v
		case map[string]any:
			url, _ = v["url"].(string)
		}
		if url == "" {
			url, _ = part["url"].(string)
		}
		if url == "" {
			url, _ = part["dataUri"].(string)
		}
		if url == "" {
			continue
		}
		mime := "image/jpeg"
		if strings.HasPrefix(url, "data:") {
			if semi := strings.Index(url, ";"); semi > 5 {
				mime = url[5:semi]
			}
		}
		out = append(out, geminiFreeAttachment{Type: "image", URL: url, DataURI: url, MimeType: mime})
	}
	return out
}

// geminiFreeToUpstreamPayload splits an OpenAI body into what the relay
// expects: {messages, systemInstruction, webSearch}.
func geminiFreeToUpstreamPayload(body geminiFreeChatRequest) (messages []geminiFreeUpstreamMessage, systemInstruction string, webSearch bool) {
	var system []string
	if strings.TrimSpace(body.Prompt) != "" {
		messages = append(messages, geminiFreeUpstreamMessage{Role: "user", Content: body.Prompt, Attachments: []geminiFreeAttachment{}})
	}
	for _, m := range body.Messages {
		text := deepaiContentText(m.Content)
		if m.Role == "system" {
			if strings.TrimSpace(text) != "" {
				system = append(system, strings.TrimSpace(text))
			}
			continue
		}
		attachments := geminiFreeImagesFromContent(m.Content)
		if text == "" && len(attachments) == 0 {
			continue
		}
		role := "user"
		if m.Role == "assistant" {
			role = "assistant"
		}
		messages = append(messages, geminiFreeUpstreamMessage{Role: role, Content: text, Attachments: attachments})
	}
	if s, ok := body.System.(string); ok && strings.TrimSpace(s) != "" {
		system = append(system, strings.TrimSpace(s))
	} else if body.System != nil {
		if text := deepaiContentText(body.System); strings.TrimSpace(text) != "" {
			system = append(system, strings.TrimSpace(text))
		}
	}
	webSearch = body.WebSearch || body.WebSearchAlt
	if !webSearch {
		for _, t := range body.Tools {
			name := t.Type
			if t.Function != nil && t.Function.Name != "" {
				name = t.Function.Name
			}
			if strings.Contains(name, "web_search") {
				webSearch = true
				break
			}
		}
	}
	return messages, strings.Join(system, "\n\n"), webSearch
}

// geminiFreeRelayMessage is one relay SSE event.
type geminiFreeRelayMessage struct {
	Type    string `json:"type"`
	Text    string `json:"text"`
	Message string `json:"message"`
}

// geminiFreeParseRelayFrame parses one `data: {...}` line. A line that is
// not JSON is ignored, the way the reference's onData skips it.
func geminiFreeParseRelayFrame(line string) (geminiFreeRelayMessage, bool) {
	line = strings.TrimSpace(strings.TrimPrefix(line, "data:"))
	if line == "" || line == "[DONE]" {
		return geminiFreeRelayMessage{}, false
	}
	var msg geminiFreeRelayMessage
	if err := json.Unmarshal([]byte(line), &msg); err != nil {
		return geminiFreeRelayMessage{}, false
	}
	return msg, true
}

// geminiFreeChunk renders one OpenAI SSE data frame.
func geminiFreeChunk(id, model string, delta map[string]any, finishReason string, created int64) string {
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
	encoded, _ := json.Marshal(chunk)
	return "data: " + string(encoded) + "\n\n"
}

// geminiFreeTranslateStream reads relay SSE frames from r and writes OpenAI
// chat.completion.chunk frames to w, the way the reference's sseStream does:
// the first text opens with a role chunk, an error event becomes an
// [upstream error] line in the answer, and the stream always ends with a
// stop chunk plus exactly one [DONE] — even when the relay cuts off
// mid-answer, so the client sees the text it already got. It returns the
// accumulated text. ctx cancellation ends the loop without an error: the
// relay request dies with it, and the caller still owes the client a
// finished stream.
func geminiFreeTranslateStream(ctx context.Context, r io.Reader, w io.Writer, id, model string, created int64) string {
	roleSent := false
	closed := false
	var text strings.Builder
	finish := func() {
		if closed {
			return
		}
		closed = true
		_, _ = io.WriteString(w, geminiFreeChunk(id, model, map[string]any{}, "stop", created))
		_, _ = io.WriteString(w, "data: [DONE]\n\n")
	}
	emit := func(delta map[string]any) {
		if !roleSent {
			roleSent = true
			_, _ = io.WriteString(w, geminiFreeChunk(id, model, map[string]any{"role": "assistant", "content": ""}, "", created))
		}
		_, _ = io.WriteString(w, geminiFreeChunk(id, model, delta, "", created))
	}

	reader := bufio.NewReader(r)
	var frame strings.Builder
	for {
		select {
		case <-ctx.Done():
			finish()
			return text.String()
		default:
		}
		line, err := reader.ReadString('\n')
		if line != "" {
			line = strings.TrimRight(line, "\r\n")
			if line == "" {
				// Blank line ends one frame: find its data: line.
				for _, l := range strings.Split(frame.String(), "\n") {
					if !strings.HasPrefix(l, "data:") {
						continue
					}
					msg, ok := geminiFreeParseRelayFrame(l)
					if !ok {
						continue
					}
					switch msg.Type {
					case "chunk":
						if msg.Text != "" {
							text.WriteString(msg.Text)
							emit(map[string]any{"content": msg.Text})
						}
					case "error":
						message := msg.Message
						if message == "" {
							message = "unknown"
						}
						emit(map[string]any{"content": "\n[upstream error] " + message})
					case "done":
						finish()
						return text.String()
					}
				}
				frame.Reset()
			} else {
				frame.WriteString(line)
				frame.WriteString("\n")
			}
		}
		if err != nil {
			finish()
			return text.String()
		}
	}
}

// geminiFreeDrainText drains a whole relay SSE body into the answer text
// (the non-streaming path: the reference reads resp.text() and folds the
// chunk frames the same way).
func geminiFreeDrainText(body []byte) string {
	var text strings.Builder
	for _, frame := range strings.Split(string(body), "\n\n") {
		for _, l := range strings.Split(frame, "\n") {
			if !strings.HasPrefix(l, "data:") {
				continue
			}
			msg, ok := geminiFreeParseRelayFrame(l)
			if !ok || msg.Type != "chunk" {
				continue
			}
			text.WriteString(msg.Text)
		}
	}
	return text.String()
}

// geminiFreeGuard applies the same SSRF judgment the other public-relay
// lanes do (deepaiGuard): the relay URL must be dispatchable before the
// request is built.
func geminiFreeGuard(ctx context.Context, endpoint string) (context.Context, error) {
	allowLocal := proxy.AllowPrivateProviderURLs() || proxy.IsPrivateNetworkingAllowed() || proxy.IsLoopbackAllowed(ctx)
	if err := proxy.AssertDispatchURLAllowed(endpoint, allowLocal); err != nil {
		return ctx, proxy.UpstreamFailure(http.StatusBadRequest, "Gemini Free endpoint blocked by SSRF guard")
	}
	if allowLocal {
		ctx = proxy.WithAllowLoopback(ctx)
	}
	return ctx, nil
}

// ForwardGeminiFree is the executor for gfree. It posts the folded
// transcript to the public relay and wraps the answer as an OpenAI chat
// completion — SSE frames streamed through as they arrive, or one JSON
// body when the client did not ask to stream.
func ForwardGeminiFree(w http.ResponseWriter, req *Request) error {
	if req.Config == nil {
		return proxy.UpstreamFailure(http.StatusBadGateway, "Gemini Free provider config missing")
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

	var parsed geminiFreeChatRequest
	if err := json.Unmarshal(body, &parsed); err != nil {
		return proxy.UpstreamFailure(http.StatusBadRequest, "parse Gemini Free request: "+err.Error())
	}
	wanted, upstreamModel := geminiFreeModel(req.ModelName, parsed.Model)
	messages, systemInstruction, webSearch := geminiFreeToUpstreamPayload(parsed)
	if len(messages) == 0 {
		return proxy.UpstreamFailure(http.StatusBadRequest, "Gemini Free: empty messages")
	}
	// The default persona is keyed by the model the relay actually serves
	// (the upstream id), not the id the client asked for: "2.5-pro" is
	// served as 3.1-pro, so it gets the 3.1-pro persona.
	system := strings.TrimSpace(strings.Join(nonEmptyStrings([]string{geminiFreeDefaultSystem[upstreamModel], systemInstruction}), "\n\n"))

	relayURL := geminiFreeRelayURL(req.Config.BaseURL)
	guardCtx, err := geminiFreeGuard(ctx, relayURL)
	if err != nil {
		return err
	}
	relayCtx, cancel := context.WithTimeout(guardCtx, geminiFreeTimeout)
	defer cancel()

	payload := map[string]any{
		"model":         upstreamModel,
		"messages":      messages,
		"stream":        true,
		"customModelId": wanted,
	}
	if system != "" {
		payload["systemInstruction"] = system
	}
	if webSearch {
		payload["webSearch"] = true
	}
	encoded, err := json.Marshal(payload)
	if err != nil {
		return proxy.UpstreamFailure(http.StatusBadGateway, "encode Gemini Free request")
	}

	client := req.Client
	if client == nil {
		client = http.DefaultClient
	}
	httpReq, err := http.NewRequestWithContext(relayCtx, http.MethodPost, relayURL, bytes.NewReader(encoded))
	if err != nil {
		return proxy.UpstreamFailure(http.StatusBadGateway, "create Gemini Free request: "+err.Error())
	}
	httpReq.Header.Set("Content-Type", "application/json")
	httpReq.Header.Set("Accept", "text/event-stream")

	resp, err := client.Do(httpReq)
	if err != nil {
		return proxy.UpstreamFailure(http.StatusBadGateway, "Gemini Free relay unreachable: "+err.Error())
	}
	defer func() { _ = resp.Body.Close() }()
	if resp.StatusCode != http.StatusOK {
		snippet, _ := io.ReadAll(io.LimitReader(resp.Body, geminiFreeErrBodyLimit))
		status := http.StatusBadGateway
		if resp.StatusCode == http.StatusTooManyRequests {
			status = http.StatusTooManyRequests
		}
		log.Warn("gemini-free", "relay rejected the request", "status", resp.StatusCode)
		return proxy.UpstreamFailure(status, fmt.Sprintf("Gemini Free upstream %d: %s", resp.StatusCode, strings.TrimSpace(string(snippet))))
	}

	id := fmt.Sprintf("chatcmpl-%s", randomHexID(12))
	created := time.Now().Unix()

	if req.IsStream {
		// Translate incrementally through a pipe so the shared SSE
		// machinery (Claude translation, Responses bridge, heartbeat,
		// TTFT, response capture) still applies to the translated frames.
		pr, pw := io.Pipe()
		go func() {
			defer func() { _ = pw.Close() }()
			geminiFreeTranslateStream(relayCtx, resp.Body, pw, id, upstreamModel, created)
		}()
		err := execSSEStream(w, pr, req)
		// The client may have gone away first; unblock the translator
		// instead of leaving it parked on a pipe nobody reads.
		_ = pw.Close()
		return err
	}

	raw, err := io.ReadAll(io.LimitReader(resp.Body, 10<<20))
	if err != nil {
		return proxy.UpstreamFailure(http.StatusBadGateway, "read Gemini Free response")
	}
	text := geminiFreeDrainText(raw)
	usage := map[string]any{"prompt_tokens": 0, "completion_tokens": 0, "total_tokens": 0}
	return jsonResponse(req.Ctx, w, bytes.NewReader(deepaiCompletion(text, nil, id, upstreamModel, created, usage)), req.TranslateResp, req.ResponseBuf)
}

// nonEmptyStrings drops the empty members, so a missing default persona
// does not leave a blank line at the head of systemInstruction.
func nonEmptyStrings(in []string) []string {
	out := make([]string, 0, len(in))
	for _, s := range in {
		if strings.TrimSpace(s) != "" {
			out = append(out, s)
		}
	}
	return out
}
