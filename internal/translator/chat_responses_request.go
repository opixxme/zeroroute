package translator

import (
	"bytes"
	"encoding/json"
	"fmt"
	"strings"
)

// ChatToResponsesRequest converts Chat Completions requests to Responses.
// Native input bodies pass through byte-for-byte; caller policy stays intact.
// Contract: decolua/9router at 5ae63d2, request/openai-responses.js:255-462.
func ChatToResponsesRequest(body []byte) ([]byte, error) {
	var fields map[string]json.RawMessage
	if err := json.Unmarshal(body, &fields); err != nil {
		return nil, fmt.Errorf("translator.ChatToResponsesRequest: %w", err)
	}
	if fields == nil {
		return nil, fmt.Errorf("translator.ChatToResponsesRequest: expected JSON object")
	}
	if _, native := fields[responsesEnvelopeKeyInput]; native {
		return body, nil
	}
	messages, exists := fields["messages"]
	if !exists || len(bytes.TrimSpace(messages)) == 0 || bytes.TrimSpace(messages)[0] != '[' {
		return nil, fmt.Errorf("translator.ChatToResponsesRequest: expected messages array")
	}

	var request chatResponsesRequest
	if err := json.Unmarshal(body, &request); err != nil {
		return nil, fmt.Errorf("translator.ChatToResponsesRequest: %w", err)
	}
	input, instructions, err := chatResponsesHistory(request.Messages)
	if err != nil {
		return nil, fmt.Errorf("translator.ChatToResponsesRequest: %w", err)
	}
	out := make(map[string]json.RawMessage)
	for _, key := range []string{"model", "metadata", "user", "parallel_tool_calls", "tool_choice", "temperature", "top_p", "service_tier", "prompt_cache_key", "include", "reasoning", "text", "frequency_penalty"} {
		if value, ok := fields[key]; ok {
			out[key] = value
		}
	}
	out["input"], err = json.Marshal(input)
	if err != nil {
		return nil, fmt.Errorf("translator.ChatToResponsesRequest input: %w", err)
	}
	out["instructions"], _ = json.Marshal(instructions)
	out["stream"] = json.RawMessage("true")
	out["store"] = json.RawMessage("false")
	if err := chatResponsesOptions(out, request, fields); err != nil {
		return nil, fmt.Errorf("translator.ChatToResponsesRequest options: %w", err)
	}
	encoded, err := json.Marshal(out)
	if err != nil {
		return nil, fmt.Errorf("translator.ChatToResponsesRequest encode: %w", err)
	}
	return encoded, nil
}

type chatResponsesRequest struct {
	Model           string                 `json:"model"`
	Messages        []chatResponsesMessage `json:"messages"`
	Tools           []json.RawMessage      `json:"tools"`
	ToolChoice      json.RawMessage        `json:"tool_choice"`
	ResponseFormat  json.RawMessage        `json:"response_format"`
	ReasoningEffort json.RawMessage        `json:"reasoning_effort"`
}

type chatResponsesMessage struct {
	ID                        *string                 `json:"id"`
	Type                      string                  `json:"type"`
	Role                      string                  `json:"role"`
	Content                   json.RawMessage         `json:"content"`
	Summary                   json.RawMessage         `json:"summary"`
	ReasoningID               string                  `json:"reasoning_id"`
	ReasoningContent          string                  `json:"reasoning_content"`
	Reasoning                 json.RawMessage         `json:"reasoning"`
	ReasoningDetails          []chatResponsesDetail   `json:"reasoning_details"`
	EncryptedContent          string                  `json:"encrypted_content"`
	ReasoningEncryptedContent string                  `json:"reasoning_encrypted_content"`
	ToolCallID                string                  `json:"tool_call_id"`
	ToolCalls                 []chatResponsesToolCall `json:"tool_calls"`
}

type chatResponsesDetail struct {
	ID      string `json:"id"`
	Text    string `json:"text"`
	Content string `json:"content"`
}

type chatResponsesToolCall struct {
	ID       *string `json:"id"`
	Function struct {
		Name      string          `json:"name"`
		Arguments json.RawMessage `json:"arguments"`
	} `json:"function"`
}

type chatResponsesItem struct {
	Type             string            `json:"type"`
	ID               *string           `json:"id,omitempty"`
	Role             string            `json:"role,omitempty"`
	Content          []json.RawMessage `json:"content,omitempty"`
	Summary          json.RawMessage   `json:"summary,omitempty"`
	EncryptedContent string            `json:"encrypted_content,omitempty"`
	CallID           *string           `json:"call_id,omitempty"`
	Name             *string           `json:"name,omitempty"`
	Arguments        *string           `json:"arguments,omitempty"`
	Output           *string           `json:"output,omitempty"`
}

func chatResponsesHistory(messages []chatResponsesMessage) ([]chatResponsesItem, string, error) {
	items := make([]chatResponsesItem, 0, len(messages))
	instructions, hasInstructions := "", false
	callIDs := newChatResponsesCallIDs(messages)
	for index, message := range messages {
		if message.Type == responsesItemReasoning {
			items = append(items, chatResponsesItem{Type: responsesItemReasoning, ID: message.ID,
				Summary: message.Summary, EncryptedContent: message.EncryptedContent})
			continue
		}
		switch message.Role {
		case roleSystem, "developer":
			text := chatResponsesInstructions(message.Content)
			if !hasInstructions {
				instructions = text
				hasInstructions = true
			}
		case roleUser, responsesAssistantRole:
			converted, err := chatResponsesTurn(message, callIDs)
			if err != nil {
				return nil, "", fmt.Errorf("message %d: %w", index, err)
			}
			items = append(items, converted...)
		case roleTool:
			output := chatResponsesOutput(message.Content)
			callID := callIDs.output(message.ToolCallID)
			items = append(items, chatResponsesItem{Type: responsesItemFunctionCallOutput,
				ID: message.ID, CallID: &callID, Output: &output})
		}
	}
	return items, instructions, nil
}

func chatResponsesTurn(message chatResponsesMessage, callIDs *chatResponsesCallIDs) ([]chatResponsesItem, error) {
	items := make([]chatResponsesItem, 0, len(message.ToolCalls)+2)
	if message.Role == responsesAssistantRole {
		if reasoning := chatResponsesReasoning(message); reasoning != nil {
			items = append(items, *reasoning)
		}
	}
	content, err := chatResponsesContent(message.Content, message.Role)
	if err != nil {
		return nil, err
	}
	if len(content) > 0 {
		items = append(items, chatResponsesItem{Type: responsesItemMessage, ID: message.ID,
			Role: message.Role, Content: content})
	}
	if message.Role != responsesAssistantRole {
		return items, nil
	}
	for _, call := range message.ToolCalls {
		name := chatResponsesLimit(strings.TrimSpace(call.Function.Name), 128)
		if name == "" {
			continue
		}
		arguments := chatResponsesArguments(call.Function.Arguments)
		rawCallID := ""
		if call.ID != nil {
			rawCallID = *call.ID
		}
		callID := callIDs.call(rawCallID)
		items = append(items, chatResponsesItem{Type: responsesItemFunctionCall,
			CallID: &callID, Name: stringPointer(name), Arguments: &arguments})
	}
	return items, nil
}

func chatResponsesOptions(fields map[string]json.RawMessage, request chatResponsesRequest, source map[string]json.RawMessage) error {
	for _, key := range []string{"max_output_tokens", "max_completion_tokens", "max_tokens"} {
		if value, exists := source[key]; exists {
			fields["max_output_tokens"] = value
			break
		}
	}
	if len(request.ReasoningEffort) > 0 {
		value, err := json.Marshal(struct {
			Effort  json.RawMessage `json:"effort"`
			Summary string          `json:"summary"`
		}{request.ReasoningEffort, "auto"})
		if err != nil {
			return fmt.Errorf("reasoning: %w", err)
		}
		fields["reasoning"] = value
		delete(fields, "reasoning_effort")
	}
	if err := chatResponsesTools(fields, request); err != nil {
		return err
	}
	return chatResponsesTextFormat(fields, request.ResponseFormat)
}

func chatResponsesTools(fields map[string]json.RawMessage, request chatResponsesRequest) error {
	if request.Tools != nil {
		tools := make([]json.RawMessage, 0, len(request.Tools))
		for _, raw := range request.Tools {
			tool, err := chatResponsesFlattenFunction(raw)
			if err != nil {
				return err
			}
			if tool != nil {
				tools = append(tools, tool)
			}
		}
		encoded, err := json.Marshal(tools)
		if err != nil {
			return fmt.Errorf("tools: %w", err)
		}
		fields["tools"] = encoded
	}
	if len(request.ToolChoice) == 0 || bytes.TrimSpace(request.ToolChoice)[0] != '{' {
		return nil
	}
	choice, err := chatResponsesFlattenFunction(request.ToolChoice)
	if err != nil {
		return err
	}
	if choice != nil {
		fields["tool_choice"] = choice
	}
	return nil
}

// Flatten only the Chat function wrapper. Schemas, strict flags, hosted tools,
// and already-flat tools stay opaque: no provider schema repair or sanitization.
func chatResponsesFlattenFunction(raw json.RawMessage) (json.RawMessage, error) {
	var tool struct {
		Type     string          `json:"type"`
		Function json.RawMessage `json:"function"`
	}
	if err := json.Unmarshal(raw, &tool); err != nil {
		return nil, fmt.Errorf("tool: %w", err)
	}
	if tool.Type != openaiBlockFunction || !chatResponsesPresent(tool.Function) {
		return raw, nil
	}
	var function struct {
		Name string `json:"name"`
	}
	if err := json.Unmarshal(tool.Function, &function); err != nil {
		return nil, fmt.Errorf("tool function: %w", err)
	}
	name := chatResponsesLimit(strings.TrimSpace(function.Name), 128)
	if name == "" {
		return nil, nil
	}
	var fields map[string]json.RawMessage
	if err := json.Unmarshal(tool.Function, &fields); err != nil {
		return nil, fmt.Errorf("tool function fields: %w", err)
	}
	fields["type"] = json.RawMessage(`"function"`)
	fields["name"], _ = json.Marshal(name)
	out, err := json.Marshal(fields)
	if err != nil {
		return nil, fmt.Errorf("tool function encode: %w", err)
	}
	return out, nil
}

func chatResponsesTextFormat(fields map[string]json.RawMessage, raw json.RawMessage) error {
	if !chatResponsesPresent(raw) {
		return nil
	}
	var format struct {
		Type       string          `json:"type"`
		JSONSchema json.RawMessage `json:"json_schema"`
	}
	if err := json.Unmarshal(raw, &format); err != nil {
		return fmt.Errorf("response_format: %w", err)
	}
	converted := raw
	switch format.Type {
	case "text", "json_object":
	case "json_schema":
		var schema map[string]json.RawMessage
		if err := json.Unmarshal(format.JSONSchema, &schema); err != nil {
			return fmt.Errorf("response_format.json_schema: %w", err)
		}
		if schema == nil {
			return nil
		}
		schema["type"] = json.RawMessage(`"json_schema"`)
		var err error
		converted, err = json.Marshal(schema)
		if err != nil {
			return fmt.Errorf("response_format encode: %w", err)
		}
	default:
		return nil
	}
	text := make(map[string]json.RawMessage)
	if chatResponsesPresent(fields["text"]) {
		if err := json.Unmarshal(fields["text"], &text); err != nil {
			return fmt.Errorf("text: %w", err)
		}
	}
	text["format"] = converted
	encoded, err := json.Marshal(text)
	if err != nil {
		return fmt.Errorf("text encode: %w", err)
	}
	fields["text"] = encoded
	delete(fields, "response_format")
	return nil
}

func stringPointer(value string) *string { return &value }
