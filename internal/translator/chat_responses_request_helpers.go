package translator

import (
	"bytes"
	"encoding/json"
	"fmt"
	"strings"
)

func chatResponsesPresent(raw json.RawMessage) bool {
	return len(raw) > 0 && !bytes.Equal(bytes.TrimSpace(raw), []byte("null"))
}

func chatResponsesString(raw json.RawMessage) string {
	var text string
	_ = json.Unmarshal(raw, &text)
	return text
}

func chatResponsesCompact(raw json.RawMessage) string {
	var compact bytes.Buffer
	if err := json.Compact(&compact, raw); err != nil {
		return string(raw)
	}
	return compact.String()
}

func chatResponsesInstructions(raw json.RawMessage) string {
	if bytes.HasPrefix(bytes.TrimSpace(raw), []byte(`"`)) {
		return chatResponsesString(raw)
	}
	var parts []map[string]json.RawMessage
	if json.Unmarshal(raw, &parts) != nil {
		return ""
	}
	texts := make([]string, 0, len(parts))
	for _, part := range parts {
		value, ok := part["text"]
		if !ok {
			value = part["content"]
		}
		if text := chatResponsesString(value); text != "" {
			texts = append(texts, text)
		}
	}
	return strings.Join(texts, "\n")
}

func chatResponsesTextPart(kind, text string) json.RawMessage {
	// Only strings are encoded, so Marshal cannot fail.
	out, _ := json.Marshal(struct {
		Type string `json:"type"`
		Text string `json:"text"`
	}{kind, text})
	return out
}

func chatResponsesContent(raw json.RawMessage, role string) ([]json.RawMessage, error) {
	if !chatResponsesPresent(raw) {
		return nil, nil
	}
	kind := responsesItemInputText
	if role == responsesAssistantRole {
		kind = responsesItemOutputText
	}
	if bytes.TrimSpace(raw)[0] == '"' {
		return []json.RawMessage{chatResponsesTextPart(kind, chatResponsesString(raw))}, nil
	}
	var parts []json.RawMessage
	if err := json.Unmarshal(raw, &parts); err != nil {
		return nil, fmt.Errorf("content: %w", err)
	}
	for index, rawPart := range parts {
		converted, err := chatResponsesContentPart(rawPart, kind)
		if err != nil {
			return nil, fmt.Errorf("content part %d: %w", index, err)
		}
		parts[index] = converted
	}
	return parts, nil
}

func chatResponsesContentPart(raw json.RawMessage, kind string) (json.RawMessage, error) {
	var part struct {
		Type     string          `json:"type"`
		Text     json.RawMessage `json:"text"`
		Content  json.RawMessage `json:"content"`
		ImageURL json.RawMessage `json:"image_url"`
	}
	if err := json.Unmarshal(raw, &part); err != nil {
		return nil, fmt.Errorf("content block: %w", err)
	}
	switch part.Type {
	case openaiBlockText:
		return chatResponsesTextPart(kind, chatResponsesString(part.Text)), nil
	case responsesItemInputImage:
		return raw, nil
	case openaiBlockImageURL:
		return chatResponsesImage(part.ImageURL)
	default:
		return chatResponsesTextPart(kind, chatResponsesBlockText(raw, part.Text, part.Content)), nil
	}
}

func chatResponsesImage(raw json.RawMessage) (json.RawMessage, error) {
	var image struct {
		URL    string `json:"url"`
		Detail string `json:"detail"`
	}
	if bytes.HasPrefix(bytes.TrimSpace(raw), []byte(`"`)) {
		image.URL = chatResponsesString(raw)
	} else if chatResponsesPresent(raw) {
		if err := json.Unmarshal(raw, &image); err != nil {
			return nil, fmt.Errorf("image_url: %w", err)
		}
	}
	if image.Detail == "" {
		image.Detail = "auto"
	}
	out, err := json.Marshal(struct {
		Type     string `json:"type"`
		ImageURL string `json:"image_url"`
		Detail   string `json:"detail"`
	}{responsesItemInputImage, image.URL, image.Detail})
	if err != nil {
		return nil, fmt.Errorf("image encode: %w", err)
	}
	return out, nil
}

func chatResponsesBlockText(raw json.RawMessage, candidates ...json.RawMessage) string {
	for _, candidate := range candidates {
		if !chatResponsesPresent(candidate) {
			continue
		}
		if bytes.TrimSpace(candidate)[0] == '"' {
			if text := chatResponsesString(candidate); text != "" {
				return text
			}
			continue
		}
		return chatResponsesCompact(candidate)
	}
	return chatResponsesCompact(raw)
}

func chatResponsesReasoning(message chatResponsesMessage) *chatResponsesItem {
	var nested struct {
		ID               string          `json:"id"`
		Summary          json.RawMessage `json:"summary"`
		EncryptedContent string          `json:"encrypted_content"`
	}
	// reasoning may instead be a string; only the object shape carries metadata.
	_ = json.Unmarshal(message.Reasoning, &nested)
	id := message.ReasoningID
	if id == "" {
		id = nested.ID
	}
	encrypted := message.EncryptedContent
	if encrypted == "" {
		encrypted = message.ReasoningEncryptedContent
	}
	if encrypted == "" {
		encrypted = nested.EncryptedContent
	}
	text := message.ReasoningContent
	if strings.TrimSpace(text) == "" {
		text = chatResponsesString(message.Reasoning)
	}
	if strings.TrimSpace(text) == "" {
		text = chatResponsesDetailText(message.ReasoningDetails)
	}
	if id == "" && len(message.ReasoningDetails) > 0 {
		id = message.ReasoningDetails[0].ID
	}
	summary := nested.Summary
	if text != "" {
		summary, _ = json.Marshal([]json.RawMessage{chatResponsesTextPart(responsesItemSummaryText, text)})
	}
	if encrypted == "" && !chatResponsesPresent(summary) && id == "" {
		return nil
	}
	if id != "" {
		return &chatResponsesItem{Type: responsesItemReasoning, ID: &id,
			Summary: summary, EncryptedContent: encrypted}
	}
	return &chatResponsesItem{Type: responsesItemReasoning,
		Summary: summary, EncryptedContent: encrypted}
}

func chatResponsesDetailText(details []chatResponsesDetail) string {
	texts := make([]string, 0, len(details))
	for _, detail := range details {
		text := detail.Text
		if text == "" {
			text = detail.Content
		}
		if text != "" {
			texts = append(texts, text)
		}
	}
	return strings.Join(texts, "\n")
}

func chatResponsesArguments(raw json.RawMessage) string {
	if !chatResponsesPresent(raw) {
		return "{}"
	}
	if bytes.TrimSpace(raw)[0] != '"' {
		return chatResponsesCompact(raw)
	}
	text := chatResponsesString(raw)
	if !json.Valid([]byte(text)) {
		return "{}"
	}
	return text
}

func chatResponsesOutput(raw json.RawMessage) string {
	if !chatResponsesPresent(raw) {
		return ""
	}
	switch bytes.TrimSpace(raw)[0] {
	case '"':
		return chatResponsesString(raw)
	case '[':
		var parts []json.RawMessage
		_ = json.Unmarshal(raw, &parts)
		var output strings.Builder
		for _, rawPart := range parts {
			var part struct {
				Text json.RawMessage `json:"text"`
			}
			_ = json.Unmarshal(rawPart, &part)
			if chatResponsesPresent(part.Text) {
				output.WriteString(chatResponsesOutput(part.Text))
			} else {
				output.WriteString(chatResponsesCompact(rawPart))
			}
		}
		return output.String()
	default:
		return chatResponsesCompact(raw)
	}
}

func chatResponsesLimit(value string, limit int) string {
	if len(value) <= limit {
		return value
	}
	runes := []rune(value)
	if len(runes) > limit {
		runes = runes[:limit]
	}
	return string(runes)
}

// IDs are request-local and deterministic. Reserve existing IDs first, then
// correlate missing tool-result IDs with pending calls in history order.
// This avoids timestamp races and preserves function_call/output pairing.
type chatResponsesCallIDs struct {
	used    map[string]bool
	pending []string
	next    int
}

func newChatResponsesCallIDs(messages []chatResponsesMessage) *chatResponsesCallIDs {
	ids := &chatResponsesCallIDs{used: make(map[string]bool)}
	for _, message := range messages {
		ids.used[chatResponsesLimit(message.ToolCallID, 64)] = true
		for _, call := range message.ToolCalls {
			if call.ID != nil && *call.ID != "" {
				ids.used[chatResponsesLimit(*call.ID, 64)] = true
			}
		}
	}
	return ids
}

func (ids *chatResponsesCallIDs) generate() string {
	for {
		id := fmt.Sprintf("call_%d", ids.next)
		ids.next++
		if !ids.used[id] {
			ids.used[id] = true
			return id
		}
	}
}

func (ids *chatResponsesCallIDs) call(raw string) string {
	id := chatResponsesLimit(raw, 64)
	if id == "" {
		id = ids.generate()
	}
	ids.pending = append(ids.pending, id)
	return id
}

func (ids *chatResponsesCallIDs) output(raw string) string {
	id := chatResponsesLimit(raw, 64)
	if id == "" && len(ids.pending) > 0 {
		id = ids.pending[0]
	}
	for index, pending := range ids.pending {
		if pending == id {
			copy(ids.pending[index:], ids.pending[index+1:])
			ids.pending[len(ids.pending)-1] = ""
			ids.pending = ids.pending[:len(ids.pending)-1]
			break
		}
	}
	if id == "" {
		id = ids.generate()
	}
	return id
}
