//go:build integration

// 9RouterX — source port and modifications by https://github.com/yanstd888/ — https://t.me/aiclub_id
// ZRouterX — fork of 9RouterX by yanstd888 (https://github.com/yanstd888/9routerx), maintained by zaiyin (https://github.com/zaiyin/zrouterx)
package integration

import (
	"encoding/json"
	"fmt"
	"net/http"
	"strings"
	"testing"

	_ "zrouterx/proxy/internal/testnet"
)

type compatibleResponsesStreamToolCall struct {
	Index    int    `json:"index"`
	ID       string `json:"id"`
	Type     string `json:"type"`
	Function struct {
		Name      string `json:"name"`
		Arguments string `json:"arguments"`
	} `json:"function"`
}

type compatibleResponsesStreamMessage struct {
	Role             string                              `json:"role"`
	Content          string                              `json:"content"`
	ReasoningContent string                              `json:"reasoning_content"`
	ToolCalls        []compatibleResponsesStreamToolCall `json:"tool_calls"`
}

type compatibleResponsesStreamUsage struct {
	PromptTokens     int `json:"prompt_tokens"`
	CompletionTokens int `json:"completion_tokens"`
	TotalTokens      int `json:"total_tokens"`
	PromptDetails    struct {
		CachedTokens int `json:"cached_tokens"`
	} `json:"prompt_tokens_details"`
	CompletionDetails struct {
		ReasoningTokens int `json:"reasoning_tokens"`
	} `json:"completion_tokens_details"`
}

type compatibleResponsesStreamReply struct {
	Object  string `json:"object"`
	Choices []struct {
		Delta        compatibleResponsesStreamMessage `json:"delta"`
		Message      compatibleResponsesStreamMessage `json:"message"`
		FinishReason *string                          `json:"finish_reason"`
	} `json:"choices"`
	Usage *compatibleResponsesStreamUsage `json:"usage"`
}

func compatibleResponsesToolHistoryBody(model string, stream bool) string {
	return fmt.Sprintf(`{"model":%q,"stream":%t,"max_tokens":128,"messages":[
		{"role":"system","content":"Answer from retrieved documents."},
		{"role":"user","content":"Find the Go memory model."},
		{"role":"assistant","content":null,"tool_calls":[{"id":"call_history_1","type":"function","function":{"name":"lookup","arguments":"{\"path\":\"/docs\"}"}}]},
		{"role":"tool","tool_call_id":"call_history_1","content":"Found document."},
		{"role":"user","content":"Summarize the document."}],
		"tools":[{"type":"function","function":{"name":"lookup","description":"Find document","parameters":{"type":"object","properties":{"path":{"type":"string"}}}}}]}`, model, stream)
}

func compatibleResponsesSSEResponder(body string) http.HandlerFunc {
	return func(w http.ResponseWriter, _ *http.Request) {
		w.Header().Set("Content-Type", "text/event-stream")
		w.Header().Set("Cache-Control", "no-cache")
		w.WriteHeader(http.StatusOK)
		_, _ = w.Write([]byte(body))
		if flusher, ok := w.(http.Flusher); ok {
			flusher.Flush()
		}
	}
}

func assertCompatibleResponsesToolRequest(t *testing.T, req RecordedRequest, model string) {
	t.Helper()
	if req.Method != http.MethodPost || req.Path != "/v1/responses" {
		t.Errorf("upstream route = %s %s, want POST /v1/responses", req.Method, req.Path)
	}
	if got := req.Model(t); got != model {
		t.Errorf("upstream model = %q, want %q", got, model)
	}
	var payload struct {
		Instructions    string          `json:"instructions"`
		MaxOutputTokens int             `json:"max_output_tokens"`
		Messages        json.RawMessage `json:"messages"`
		MaxTokens       json.RawMessage `json:"max_tokens"`
		Tools           []struct {
			Type        string          `json:"type"`
			Name        string          `json:"name"`
			Description string          `json:"description"`
			Function    json.RawMessage `json:"function"`
			Parameters  struct {
				Type       string `json:"type"`
				Properties map[string]struct {
					Type string `json:"type"`
				} `json:"properties"`
			} `json:"parameters"`
		} `json:"tools"`
		Input []struct {
			Type    string `json:"type"`
			Role    string `json:"role"`
			Content []struct {
				Type string `json:"type"`
				Text string `json:"text"`
			} `json:"content"`
			CallID    string `json:"call_id"`
			Name      string `json:"name"`
			Arguments string `json:"arguments"`
			Output    string `json:"output"`
		} `json:"input"`
	}
	if err := json.Unmarshal(req.Body, &payload); err != nil {
		t.Fatalf("decode upstream Responses request: %v", err)
	}
	if payload.Instructions != "Answer from retrieved documents." || payload.MaxOutputTokens != 128 {
		t.Errorf("instructions/max_output_tokens = %q/%d, want mapped system prompt/128", payload.Instructions, payload.MaxOutputTokens)
	}
	if len(payload.Messages) != 0 || len(payload.MaxTokens) != 0 {
		t.Errorf("Chat-only fields leaked upstream: messages=%s max_tokens=%s", payload.Messages, payload.MaxTokens)
	}
	if len(payload.Tools) != 1 {
		t.Fatalf("Responses tools count = %d, want 1", len(payload.Tools))
	}
	tool := payload.Tools[0]
	if tool.Type != "function" || tool.Name != "lookup" || tool.Description != "Find document" || len(tool.Function) != 0 ||
		tool.Parameters.Type != "object" || tool.Parameters.Properties["path"].Type != "string" {
		t.Errorf("Responses tool = %+v, want flattened lookup function with schema", tool)
	}
	if len(payload.Input) != 4 {
		t.Fatalf("Responses input = %+v, want user/call/output/user history", payload.Input)
	}
	for _, index := range []int{0, 3} {
		item := payload.Input[index]
		wantText := "Find the Go memory model."
		if index == 3 {
			wantText = "Summarize the document."
		}
		if item.Type != "message" || item.Role != "user" || len(item.Content) != 1 ||
			item.Content[0].Type != "input_text" || item.Content[0].Text != wantText {
			t.Errorf("Responses input[%d] = %+v, want user input_text %q", index, item, wantText)
		}
	}
	call, output := payload.Input[1], payload.Input[2]
	if call.Type != "function_call" || call.CallID != "call_history_1" || call.Name != "lookup" || call.Arguments != `{"path":"/docs"}` {
		t.Errorf("Responses history call = %+v, want lookup with original call_id and arguments", call)
	}
	if output.Type != "function_call_output" || output.CallID != call.CallID || output.Output != "Found document." {
		t.Errorf("Responses history output = %+v, want result correlated with %q", output, call.CallID)
	}
}

func assertCompatibleResponsesStreamUsage(t *testing.T, usage *compatibleResponsesStreamUsage) {
	t.Helper()
	if usage == nil {
		t.Fatal("Chat usage missing")
	}
	if usage.PromptTokens != 50 || usage.CompletionTokens != 25 || usage.TotalTokens != 75 ||
		usage.PromptDetails.CachedTokens != 30 || usage.CompletionDetails.ReasoningTokens != 10 {
		t.Errorf("Chat usage = %+v, want prompt/completion/total/cached/reasoning = 50/25/75/30/10", usage)
	}
}

func assertCompatibleResponsesStreamMessage(t *testing.T, message compatibleResponsesStreamMessage) {
	t.Helper()
	if message.Content != "streamed text reply" || message.ReasoningContent != "thinking step" {
		t.Errorf("Chat content/reasoning = %q/%q, want streamed text reply/thinking step", message.Content, message.ReasoningContent)
	}
	if len(message.ToolCalls) != 1 {
		t.Fatalf("Chat tool_calls = %+v, want one read_file call", message.ToolCalls)
	}
	call := message.ToolCalls[0]
	if call.ID != "call_99" || call.Type != "function" || call.Function.Name != "read_file" || call.Function.Arguments != `{"path":"/foo"}` {
		t.Errorf("Chat tool call = %+v, want original call_99/read_file/arguments exactly once", call)
	}
}

func assertCompatibleResponsesChatStream(t *testing.T, res *Result) {
	t.Helper()
	payloads := sseDataLines(t, res.Body)
	if len(payloads) == 0 || payloads[len(payloads)-1] != "[DONE]" {
		t.Fatalf("Chat stream missing terminal [DONE]: %q", truncate(res.Body))
	}
	message := compatibleResponsesStreamMessage{ToolCalls: make([]compatibleResponsesStreamToolCall, 1)}
	var usage *compatibleResponsesStreamUsage
	finishes := 0
	for index, payload := range payloads {
		if payload == "[DONE]" {
			if index != len(payloads)-1 {
				t.Error("Chat stream emitted data after [DONE]")
			}
			continue
		}
		var chunk compatibleResponsesStreamReply
		if err := json.Unmarshal([]byte(payload), &chunk); err != nil {
			t.Fatalf("decode Chat SSE frame %q: %v", payload, err)
		}
		if chunk.Object != "chat.completion.chunk" {
			t.Errorf("stream object = %q, want chat.completion.chunk", chunk.Object)
		}
		if chunk.Usage != nil {
			usage = chunk.Usage
		}
		for _, choice := range chunk.Choices {
			message.Content += choice.Delta.Content
			message.ReasoningContent += choice.Delta.ReasoningContent
			for _, delta := range choice.Delta.ToolCalls {
				if delta.Index != 0 {
					t.Errorf("tool delta index = %d, want 0", delta.Index)
				}
				call := &message.ToolCalls[0]
				if delta.ID != "" {
					if delta.ID != "call_99" {
						t.Errorf("tool delta id = %q, want call_99", delta.ID)
					}
					call.ID = delta.ID
				}
				if delta.Type != "" {
					call.Type = delta.Type
				}
				call.Function.Name += delta.Function.Name
				call.Function.Arguments += delta.Function.Arguments
			}
			if choice.FinishReason != nil {
				finishes++
				if *choice.FinishReason != "tool_calls" {
					t.Errorf("finish_reason = %q, want tool_calls", *choice.FinishReason)
				}
			}
		}
	}
	if finishes != 1 {
		t.Errorf("finish frames = %d, want 1", finishes)
	}
	assertCompatibleResponsesStreamMessage(t, message)
	assertCompatibleResponsesStreamUsage(t, usage)
}

func assertCompatibleResponsesFoldedStream(t *testing.T, res *Result) {
	t.Helper()
	var reply compatibleResponsesStreamReply
	res.Decode(t, &reply)
	if reply.Object != "chat.completion" {
		t.Errorf("object = %q, want chat.completion", reply.Object)
	}
	if len(reply.Choices) != 1 {
		t.Fatalf("choices count = %d, want 1", len(reply.Choices))
	}
	choice := reply.Choices[0]
	if choice.Message.Role != "assistant" {
		t.Errorf("message role = %q, want assistant", choice.Message.Role)
	}
	if choice.FinishReason == nil || *choice.FinishReason != "tool_calls" {
		t.Errorf("finish_reason = %v, want tool_calls", choice.FinishReason)
	}
	assertCompatibleResponsesStreamMessage(t, choice.Message)
	assertCompatibleResponsesStreamUsage(t, reply.Usage)
}

func TestCompatibleResponsesStream(t *testing.T) {
	const (
		model = "stream-model"
		// Upstream Responses SSE stream covering text deltas, reasoning/thinking, function tool calls,
		// usage with cache/reasoning details, finish_reason: tool_calls, and completion response.
		upstreamSSE = `data: {"type":"response.created","sequence_number":1,"response":{"id":"resp-123","object":"response","created_at":1700000000,"status":"in_progress","background":false,"error":null,"output":[]}}` + "\n\n" +
			`data: {"type":"response.reasoning_summary_text.delta","item_id":"rs_resp-123_0","output_index":0,"summary_index":0,"delta":"thinking step"}` + "\n\n" +
			`data: {"type":"response.output_text.delta","item_id":"msg_resp-123_0","output_index":0,"content_index":0,"delta":"streamed text reply"}` + "\n\n" +
			`data: {"type":"response.output_item.added","output_index":1,"item":{"id":"fc_call_99","type":"function_call","call_id":"call_99","name":"read_file","arguments":""}}` + "\n\n" +
			`data: {"type":"response.function_call_arguments.delta","item_id":"fc_call_99","output_index":1,"delta":"{\"path\":\"/foo\"}"}` + "\n\n" +
			`data: {"type":"response.output_item.done","output_index":1,"item":{"id":"fc_call_99","type":"function_call","call_id":"call_99","name":"read_file","arguments":"{\"path\":\"/foo\"}"}}` + "\n\n" +
			`data: {"type":"response.completed","response":{"id":"resp-123","object":"response","created_at":1700000000,"status":"completed","output":[],"usage":{"input_tokens":50,"output_tokens":25,"total_tokens":75,"input_tokens_details":{"cached_tokens":30},"output_tokens_details":{"reasoning_tokens":10}}}}` + "\n\n" +
			`data: [DONE]` + "\n\n"

		// Native Responses SSE stream (should be passed through opaquely without Chat conversion).
		nativeResponsesSSE = `data: {"type":"response.created","response":{"id":"native-resp"}}` + "\n\n" +
			`data: {"type":"response.output_text.delta","delta":"native chunk"}` + "\n\n" +
			`data: [DONE]` + "\n\n"
	)

	tests := []struct {
		name          string
		path          string
		body          any
		responder     http.HandlerFunc
		check         func(*testing.T, *Result)
		checkUpstream func(*testing.T, RecordedRequest)
	}{
		{
			name:      "chat_sse_deltas_and_usage",
			path:      "/v1/chat/completions",
			body:      compatibleResponsesToolHistoryBody("responses-contract/"+model, true),
			responder: compatibleResponsesSSEResponder(upstreamSSE),
			check: assertCompatibleResponsesChatStream,
			checkUpstream: func(t *testing.T, req RecordedRequest) {
				assertCompatibleResponsesToolRequest(t, req, model)
			},
		},
		{
			name:      "non_streaming_sse_folding",
			path:      "/v1/chat/completions",
			body:      compatibleResponsesToolHistoryBody("responses-contract/"+model, false),
			responder: compatibleResponsesSSEResponder(upstreamSSE),
			check: assertCompatibleResponsesFoldedStream,
			checkUpstream: func(t *testing.T, req RecordedRequest) {
				if req.Path != "/v1/responses" {
					t.Errorf("upstream path = %q, want /v1/responses", req.Path)
				}
			},
		},
		{
			name:      "native_responses_sse_passthrough",
			path:      "/v1/responses",
			body:      `{"model":"responses-contract/` + model + `","input":"hello","stream":true}`,
			responder: compatibleResponsesSSEResponder(nativeResponsesSSE),
			check: func(t *testing.T, res *Result) {
				if res.Status != http.StatusOK {
					t.Fatalf("status = %d, want 200: %s", res.Status, truncate(res.Body))
				}
				bodyStr := string(res.Body)
				if !strings.Contains(bodyStr, "native-resp") || !strings.Contains(bodyStr, "native chunk") {
					t.Errorf("native Responses SSE was modified or converted: %q", truncate(res.Body))
				}
			},
			checkUpstream: func(t *testing.T, req RecordedRequest) {
				if req.Path != "/v1/responses" {
					t.Errorf("upstream path = %q, want /v1/responses", req.Path)
				}
			},
		},
		{
			name: "upstream_http_error",
			path: "/v1/chat/completions",
			body: ChatBody("responses-contract/"+model, true),
			responder: JSONResponder(http.StatusTooManyRequests,
				`{"error":{"message":"responses backend overloaded","type":"rate_limit_error","code":"rate_limit_exceeded"}}`),
			check: func(t *testing.T, res *Result) {
				if res.Status != http.StatusTooManyRequests {
					t.Fatalf("status = %d, want 429: %s", res.Status, truncate(res.Body))
				}
				if msg := res.ErrorMessage(t); !strings.Contains(msg, "responses backend overloaded") {
					t.Errorf("error message = %q, want upstream wording", msg)
				}
			},
			checkUpstream: func(t *testing.T, req RecordedRequest) {
				if req.Path != "/v1/responses" {
					t.Errorf("upstream path = %q, want /v1/responses", req.Path)
				}
			},
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			env := newEnv(t)
			up := env.NewUpstream(t, tt.responder)
			addCompatibleResponsesContractNode(t, env, up)

			res := env.Post(t, tt.path, tt.body)
			if count := up.Count(); count != 1 {
				t.Fatalf("upstream request count = %d, want 1 (gateway status %d)", count, res.Status)
			}
			tt.checkUpstream(t, up.Last(t))
			tt.check(t, res)
		})
	}
}
