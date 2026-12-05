// 9RouterX — this file is part of a port maintained by https://github.com/yanstd888/ — https://t.me/aiclub_id
// ZRouterX — fork of 9RouterX by yanstd888 (https://github.com/yanstd888/9routerx), maintained by zaiyin (https://github.com/zaiyin/zrouterx)
package chat

import (
	json "encoding/json/v2"
	"strings"
)

// Stateless request-side loop detection (port of VansRouter
// open-sse/utils/loopGuard.js, detectLoop).
//
// The session watchdog in tool_loop_watch.go only sees the RESPONSE side: it
// counts one tool-call signature repeating across turns for a session. What
// it cannot see is a loop already baked into the REQUEST history — an agent
// that alternates two calls (fetchA → fetchB → fetchA → fetchB) never repeats
// one signature twice in a row, and a model that restates its plan for six
// turns without ever calling a tool never produces a signature at all. Both
// burn tokens on every turn while making no progress.
//
// These detectors run on the request body before dispatch, so they need no
// cross-request state: the last 40 tool calls and the last 20 assistant
// messages are enough. A detection does not refuse anything — it returns a
// hint the caller injects as a system prompt (the "hint" behaviour), so the
// model gets one chance to break out itself. The break behaviour stays where
// it is, on the response-side watchdog.
//
// Fail-open throughout: an unparseable body, a missing messages array, or a
// shape the parser does not know simply means "no loop found".

const (
	loopDetectSequenceRepeatThreshold = 2  // same N-call sequence appearing >= this many times
	loopDetectMinSequenceLength       = 2  // shortest sequence worth detecting
	loopDetectMaxSequenceLength       = 6  // longest sequence (agent loops are tight cycles)
	loopDetectRecentToolWindow        = 40 // only the most recent tool calls
	loopDetectRecentTextWindow        = 20 // only the most recent assistant messages
	loopDetectTextMessageThreshold    = 3  // same normalized assistant message >= this many times
	loopDetectTextSentenceThreshold   = 3  // same sentence across assistant messages >= this many times
	loopDetectMinTextLength           = 12 // ignore fragments shorter than this
	loopDetectMaxTextSplitLength      = 4096
)

// LoopSequenceHint is the system-prompt hint injected when a tool-call
// sequence repeats.
const LoopSequenceHint = "You have repeated the same sequence of tool calls multiple times. This is a loop. STOP this pattern immediately. Summarize what you have already found or take a completely different approach."

// LoopTextMessageHint is the hint injected when the model repeats the same
// response without acting.
const LoopTextMessageHint = "You have repeated the same response multiple times without making progress. This is a text loop — you are NOT moving forward. STOP repeating yourself. Either call a tool to act, or give your final answer now with the information you already have."

// LoopTextSentenceHint is the hint injected when the model repeats the same
// planning sentence across messages without acting.
const LoopTextSentenceHint = "You keep repeating the same planning statement without acting on it. STOP planning in circles. Either execute a tool call NOW, or provide your final answer with current knowledge. Do not restate your plan again."

// loopDetectMessage is the wire shape the detectors read. Content is kept
// as any so both the OpenAI shape (a string, or an array of
// {type:"text",text} parts) and the Claude shape (an array of
// {type:"text"|"tool_use",...} blocks) can be read from the same struct.
type loopDetectMessage struct {
	Role      string `json:"role"`
	Content   any    `json:"content"`
	ToolCalls []struct {
		Function struct {
			Name      string `json:"name"`
			Arguments string `json:"arguments"`
		} `json:"function"`
	} `json:"tool_calls"`
}

// loopDetectContentBlock is one element of an array-shaped content field.
// Input stays as any so it can be re-marshalled canonically for hashing.
type loopDetectContentBlock struct {
	Type  string
	Text  string
	Name  string
	Input any
}

// canonicalArgsValue normalizes tool-call arguments for stable hashing: JSON
// object keys are sorted recursively, so {"b":1,"a":2} and {"a":2,"b":1} hash
// the same. A raw string is parsed as JSON first; unparseable input hashes
// as its raw string.
func canonicalArgsValue(v any) string {
	switch arg := v.(type) {
	case nil:
		return ""
	case string:
		trimmed := strings.TrimSpace(arg)
		if trimmed == "" {
			return ""
		}
		var parsed any
		if err := json.Unmarshal([]byte(trimmed), &parsed); err != nil {
			return trimmed
		}
		return canonicalArgsValue(parsed)
	default:
		out, err := json.Marshal(v, json.Deterministic(true))
		if err != nil {
			return ""
		}
		return string(out)
	}
}

// loopContentBlocks decodes an array-shaped content field into blocks;
// anything else yields no blocks.
func loopContentBlocks(content any) []loopDetectContentBlock {
	items, ok := content.([]any)
	if !ok {
		return nil
	}
	blocks := make([]loopDetectContentBlock, 0, len(items))
	for _, item := range items {
		m, ok := item.(map[string]any)
		if !ok {
			continue
		}
		text, _ := m["text"].(string)
		name, _ := m["name"].(string)
		typ, _ := m["type"].(string)
		blocks = append(blocks, loopDetectContentBlock{Type: typ, Text: text, Name: name, Input: m["input"]})
	}
	return blocks
}

// loopToolCallHashes extracts the ordered tool-call hashes from the most
// recent messages, oldest first, capped at loopDetectRecentToolWindow calls.
func loopToolCallHashes(messages []loopDetectMessage) []string {
	hashes := make([]string, 0, loopDetectRecentToolWindow)
	for i := len(messages) - 1; i >= 0 && len(hashes) < loopDetectRecentToolWindow; i-- {
		msg := messages[i]
		if msg.Role != "assistant" {
			continue
		}
		// OpenAI shape: message.tool_calls.
		for j := len(msg.ToolCalls) - 1; j >= 0; j-- {
			hashes = append([]string{msg.ToolCalls[j].Function.Name + "::" + canonicalArgsValue(msg.ToolCalls[j].Function.Arguments)}, hashes...)
			if len(hashes) >= loopDetectRecentToolWindow {
				break
			}
		}
		if len(hashes) >= loopDetectRecentToolWindow {
			break
		}
		// Claude shape: content blocks of type tool_use.
		blocks := loopContentBlocks(msg.Content)
		for j := len(blocks) - 1; j >= 0; j-- {
			if blocks[j].Type != "tool_use" || blocks[j].Name == "" {
				continue
			}
			hashes = append([]string{blocks[j].Name + "::" + canonicalArgsValue(blocks[j].Input)}, hashes...)
			if len(hashes) >= loopDetectRecentToolWindow {
				break
			}
		}
	}
	return hashes
}

// loopMessageText extracts the plain text of one message: a string content
// as-is, or the text parts of an array content joined with spaces. Tool-use
// blocks contribute no text.
func loopMessageText(msg loopDetectMessage) string {
	switch content := msg.Content.(type) {
	case nil:
		return ""
	case string:
		return content
	default:
		var parts []string
		for _, block := range loopContentBlocks(msg.Content) {
			if block.Type == "text" && block.Text != "" {
				parts = append(parts, block.Text)
			}
		}
		return strings.Join(parts, " ")
	}
}

// loopAssistantTexts extracts the texts of the most recent assistant
// messages, oldest first, capped at loopDetectRecentTextWindow entries.
// Short messages are dropped: a "yes" repeated three times is agreement,
// not a loop.
func loopAssistantTexts(messages []loopDetectMessage) []string {
	texts := make([]string, 0, loopDetectRecentTextWindow)
	for i := len(messages) - 1; i >= 0 && len(texts) < loopDetectRecentTextWindow; i-- {
		msg := messages[i]
		if msg.Role != "assistant" {
			continue
		}
		if text := loopMessageText(msg); len(text) >= loopDetectMinTextLength {
			texts = append([]string{text}, texts...)
		}
	}
	return texts
}

// normalizeLoopText lowercases, collapses whitespace and strips trailing
// sentence punctuation, so "I need to read the files." and "i need to read
// the files" compare equal.
func normalizeLoopText(text string) string {
	lowered := strings.ToLower(strings.Join(strings.Fields(text), " "))
	return strings.TrimRight(lowered, ".!?…")
}

// splitLoopSentences splits text into sentence-ish chunks on sentence
// delimiters (newlines included: planning text repeats one line at a time),
// dropping fragments too short to mean anything.
func splitLoopSentences(text string) []string {
	parts := strings.FieldsFunc(text, func(r rune) bool {
		return r == '\n' || r == '.' || r == '!' || r == '?' || r == '…'
	})
	out := make([]string, 0, len(parts))
	for _, part := range parts {
		if norm := normalizeLoopText(part); len(norm) >= loopDetectMinTextLength {
			out = append(out, norm)
		}
	}
	return out
}

// detectLoopSequence reports whether any sequence of N tool calls repeats
// inside seq, trying the longest sequences first. A sequence only counts
// when it appears at least loopDetectSequenceRepeatThreshold times in
// non-overlapping windows — one ABAB pair is a coincidence, two is a loop.
func detectLoopSequence(seq []string) bool {
	n := len(seq)
	maxLen := min(loopDetectMaxSequenceLength, n/2)
	for length := maxLen; length >= loopDetectMinSequenceLength; length-- {
		for start := 0; start <= n-length*2; start++ {
			pattern := seq[start : start+length]
			count := 0
			for pos := 0; pos+length <= n; {
				if equalStringSlice(seq[pos:pos+length], pattern) {
					count++
					pos += length
				} else {
					pos++
				}
			}
			if count >= loopDetectSequenceRepeatThreshold {
				return true
			}
		}
	}
	return false
}

func equalStringSlice(a, b []string) bool {
	if len(a) != len(b) {
		return false
	}
	for i := range a {
		if a[i] != b[i] {
			return false
		}
	}
	return true
}

// detectLoopTextRepeat scores assistant texts for the two text-loop shapes:
// the same whole message repeated, and the same sentence recurring across
// messages. It returns the hint for the first shape that fires, or "".
func detectLoopTextRepeat(texts []string) string {
	if len(texts) < loopDetectTextMessageThreshold {
		return ""
	}
	msgCounts := make(map[string]int, len(texts))
	for _, text := range texts {
		norm := normalizeLoopText(text)
		if len(norm) < loopDetectMinTextLength {
			continue
		}
		msgCounts[norm]++
		if msgCounts[norm] >= loopDetectTextMessageThreshold {
			return LoopTextMessageHint
		}
	}
	sentenceCounts := make(map[string]int)
	for _, text := range texts {
		if len(text) > loopDetectMaxTextSplitLength {
			continue // never split a code/diff dump into sentences
		}
		seen := make(map[string]bool)
		for _, sentence := range splitLoopSentences(text) {
			if seen[sentence] {
				continue
			}
			seen[sentence] = true
			sentenceCounts[sentence]++
			if sentenceCounts[sentence] >= loopDetectTextSentenceThreshold {
				return LoopTextSentenceHint
			}
		}
	}
	return ""
}

// detectRequestLoop scores a request body for loops already present in its
// history. It returns the hint to inject, or "" when nothing repeats. The
// body must carry a messages array; anything else (including the Responses
// API input shape) is not scored — fail-open, never a refusal.
func detectRequestLoop(body []byte) string {
	var req struct {
		Messages []loopDetectMessage `json:"messages"`
	}
	if err := json.Unmarshal(body, &req); err != nil || len(req.Messages) == 0 {
		return ""
	}
	if hashes := loopToolCallHashes(req.Messages); len(hashes) >= loopDetectSequenceRepeatThreshold && detectLoopSequence(hashes) {
		return LoopSequenceHint
	}
	if hint := detectLoopTextRepeat(loopAssistantTexts(req.Messages)); hint != "" {
		return hint
	}
	return ""
}
