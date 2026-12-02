// 9RouterX — port and modifications by https://github.com/yanstd888/ — https://t.me/aiclub_id
// ZRouterX — fork of 9RouterX by yanstd888 (https://github.com/yanstd888/9routerx), maintained by zaiyin (https://github.com/zaiyin/zrouterx)
package executor

import (
	"bytes"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"strconv"
	"strings"
	"zrouterx/proxy/internal/constants"

	"zrouterx/proxy/internal/proxy"
)

type responsesEnvelope struct {
	Type              string          `json:"type"`
	Object            string          `json:"object"`
	ID                string          `json:"id"`
	Model             string          `json:"model"`
	Created           json.RawMessage `json:"created_at"`
	Status            string          `json:"status"`
	Output            []responsesItem `json:"output"`
	Usage             json.RawMessage `json:"usage"`
	Error             json.RawMessage `json:"error"`
	IncompleteDetails struct {
		Reason string `json:"reason"`
	} `json:"incomplete_details"`
}

type responsesItem struct {
	ID        string                 `json:"id"`
	Type      string                 `json:"type"`
	Role      string                 `json:"role"`
	Name      string                 `json:"name"`
	CallID    string                 `json:"call_id"`
	Arguments string                 `json:"arguments"`
	Input     json.RawMessage        `json:"input"`
	Content   []responsesContentPart `json:"content"`
	Summary   []responsesContentPart `json:"summary"`
}

type responsesContentPart struct {
	Type    string `json:"type"`
	Text    string `json:"text"`
	Refusal string `json:"refusal"`
}

type chatToolCall struct {
	ID       string           `json:"id,omitempty"`
	Type     string           `json:"type"`
	Function chatFunctionCall `json:"function"`
}

type chatFunctionCall struct {
	Name      string `json:"name,omitempty"`
	Arguments string `json:"arguments"`
}

type chatResponseMessage struct {
	Role             string         `json:"role"`
	Content          *string        `json:"content"`
	ReasoningContent string         `json:"reasoning_content,omitempty"`
	Refusal          string         `json:"refusal,omitempty"`
	ToolCalls        []chatToolCall `json:"tool_calls,omitempty"`
}

type chatResponseChoice struct {
	Index        int                 `json:"index"`
	Message      chatResponseMessage `json:"message"`
	FinishReason string              `json:"finish_reason"`
}

type chatResponse struct {
	ID      string               `json:"id"`
	Object  string               `json:"object"`
	Created int64                `json:"created"`
	Model   string               `json:"model"`
	Choices []chatResponseChoice `json:"choices"`
	Usage   json.RawMessage      `json:"usage,omitempty"`
}

// ResponsesToChatJSON translates one completed Responses object into Chat Completions JSON.
func ResponsesToChatJSON(body []byte) ([]byte, error) {
	var root responsesEnvelope
	if err := json.Unmarshal(body, &root); err != nil {
		return nil, fmt.Errorf("decode Responses JSON: %w", err)
	}
	if err := responsesEnvelopeError(body, root, root.Type, root.Status); err != nil {
		return nil, err
	}
	if root.Type != "response" && root.Object != "response" {
		return nil, proxy.UpstreamFailure(http.StatusBadGateway, "upstream returned a non-Response JSON envelope")
	}
	if root.Status != "" && root.Status != "completed" {
		return nil, proxy.UpstreamFailure(http.StatusBadGateway, "Responses object is not completed: "+root.Status)
	}

	message := chatResponseMessage{Role: "assistant"}
	var text strings.Builder
	var reasoning strings.Builder
	var refusal strings.Builder
	for _, item := range root.Output {
		switch item.Type {
		case "message":
			for _, part := range item.Content {
				switch part.Type {
				case "output_text", "text":
					text.WriteString(part.Text)
				case "refusal":
					if part.Refusal != "" {
						refusal.WriteString(part.Refusal)
					} else {
						refusal.WriteString(part.Text)
					}
				}
			}
		case "reasoning":
			// Summary is represented through message.content parts in Responses; raw
			// reasoning payload is intentionally not interpreted by this adapter.
		case "function_call", "custom_tool_call":
			args := item.Arguments
			if item.Type == "custom_tool_call" && len(item.Input) > 0 {
				args = customToolArguments(item.Input)
			}
			message.ToolCalls = append(message.ToolCalls, chatToolCall{
				ID: item.CallID, Type: "function",
				Function: chatFunctionCall{Name: item.Name, Arguments: args},
			})
		}
	}
	if text.Len() > 0 {
		value := text.String()
		message.Content = &value
	}
	if reasoning.Len() > 0 {
		message.ReasoningContent = reasoning.String()
	}
	if refusal.Len() > 0 {
		message.Refusal = refusal.String()
	}

	finish := "stop"
	if len(message.ToolCalls) > 0 {
		finish = "tool_calls"
	}
	if root.Status == "incomplete" {
		finish = incompleteFinishReason(root.IncompleteDetails.Reason)
	}
	out := chatResponse{
		ID: root.ID, Object: "chat.completion", Created: rawInt64(root.Created), Model: root.Model,
		Choices: []chatResponseChoice{{Index: 0, Message: message, FinishReason: finish}},
		Usage:   chatUsage(root.Usage),
	}
	if out.ID == "" {
		out.ID = "chatcmpl-responses"
	}
	encoded, err := json.Marshal(out)
	if err != nil {
		return nil, fmt.Errorf("encode Chat response: %w", err)
	}
	return encoded, nil
}

func customToolArguments(input json.RawMessage) string {
	var text string
	if json.Unmarshal(input, &text) == nil {
		encoded, _ := json.Marshal(map[string]string{"input": text})
		return string(encoded)
	}
	return string(input)
}

func incompleteFinishReason(reason string) string {
	switch reason {
	case "max_output_tokens":
		return "length"
	case "content_filter":
		return "content_filter"
	default:
		return "incomplete"
	}
}

// chatUsage maps Responses count names while retaining unrecognized usage fields verbatim.
func chatUsage(raw json.RawMessage) json.RawMessage {
	if len(raw) == 0 || bytes.Equal(bytes.TrimSpace(raw), []byte("null")) {
		return nil
	}
	var fields map[string]json.RawMessage
	if json.Unmarshal(raw, &fields) != nil {
		return raw
	}
	if v := fields["input_tokens"]; len(v) > 0 {
		fields["prompt_tokens"] = v
		delete(fields, "input_tokens")
	}
	if v := fields["output_tokens"]; len(v) > 0 {
		fields["completion_tokens"] = v
		delete(fields, "output_tokens")
	}
	if v := fields["input_tokens_details"]; len(v) > 0 {
		fields["prompt_tokens_details"] = v
		delete(fields, "input_tokens_details")
	}
	if v := fields["output_tokens_details"]; len(v) > 0 {
		fields["completion_tokens_details"] = v
		delete(fields, "output_tokens_details")
	}
	encoded, err := json.Marshal(fields)
	if err != nil {
		return raw
	}
	return encoded
}

func rawInt64(raw json.RawMessage) int64 {
	var value int64
	_ = json.Unmarshal(raw, &value)
	return value
}

func responsesEnvelopeError(raw []byte, root responsesEnvelope, eventType, status string) error {
	if len(root.Error) > 0 && !bytes.Equal(bytes.TrimSpace(root.Error), []byte("null")) {
		return responsesUpstreamError(root.Error)
	}
	if eventType == "error" || eventType == "response.failed" || eventType == "response.cancelled" || status == "failed" || status == "cancelled" {
		if len(root.Error) > 0 {
			return responsesUpstreamError(root.Error)
		}
		return responsesUpstreamError(raw)
	}
	return nil
}

func responsesUpstreamError(raw []byte) *proxy.UpstreamError {
	body := bytes.TrimSpace(raw)
	if len(body) == 0 {
		body = []byte(`{"message":"upstream Responses request failed"}`)
	}
	if !bytes.Contains(body, []byte(`"error"`)) {
		body, _ = json.Marshal(map[string]json.RawMessage{"error": append(json.RawMessage(nil), body...)})
	}
	status := http.StatusBadGateway
	var candidate struct {
		Status json.RawMessage `json:"status"`
		Code   json.RawMessage `json:"code"`
	}
	var envelope struct {
		Error json.RawMessage `json:"error"`
	}
	if json.Unmarshal(body, &envelope) == nil && len(envelope.Error) > 0 {
		_ = json.Unmarshal(envelope.Error, &candidate)
	}
	for _, value := range []json.RawMessage{candidate.Status, candidate.Code} {
		var n int
		if json.Unmarshal(value, &n) == nil && n >= 400 && n < 600 {
			status = n
			break
		}
		var s string
		if json.Unmarshal(value, &s) == nil {
			if n, err := strconv.Atoi(s); err == nil && n >= 400 && n < 600 {
				status = n
				break
			}
		}
	}
	return &proxy.UpstreamError{StatusCode: status, Body: body}
}

// WriteResponsesAsChat adapts Responses JSON or SSE to the client's Chat wire.
func WriteResponsesAsChat(w http.ResponseWriter, req *Request, upstream io.Reader) error {
	head := sniffStreamHead(upstream)
	replayed := io.MultiReader(bytes.NewReader(head), upstream)
	if proxy.LooksLikeSSE(head) {
		return handleCodexStream(w, req, replayed)
	}
	body, err := io.ReadAll(io.LimitReader(replayed, constants.MaxUpstreamBodyBytes+1))
	if err != nil {
		return fmt.Errorf("read Responses reply: %w", err)
	}
	if int64(len(body)) > constants.MaxUpstreamBodyBytes {
		return proxy.UpstreamFailure(http.StatusBadGateway, "Responses reply exceeds body limit")
	}
	converted, err := ResponsesToChatJSON(body)
	if err != nil {
		return err
	}
	return jsonResponse(req.Ctx, w, bytes.NewReader(converted), req.TranslateResp, req.ResponseBuf)
}
