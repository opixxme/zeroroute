// 9RouterX — this file is part of a port maintained by https://github.com/yanstd888/ — https://t.me/aiclub_id
// ZRouterX — fork of 9RouterX by yanstd888 (https://github.com/yanstd888/9routerx), maintained by zaiyin (https://github.com/zaiyin/zrouterx)
package chat

import (
	"strconv"
	"strings"
	"testing"
)

func loopDetectBody(messages string) []byte {
	return []byte(`{"model":"test","messages":[` + messages + `]}`)
}

func loopToolMsg(name, args string) string {
	// arguments travels as a JSON-encoded string on the wire, not a raw object.
	return `{"role":"assistant","tool_calls":[{"function":{"name":"` + name + `","arguments":` + strconv.Quote(args) + `}}]}`
}

func loopTextMsg(text string) string {
	return `{"role":"assistant","content":"` + text + `"}`
}

func TestDetectRequestLoopSequence(t *testing.T) {
	tests := []struct {
		name     string
		messages string
		wantHint string
	}{
		{
			name: "alternating pair repeats",
			messages: strings.Join([]string{
				loopToolMsg("fetchA", `{"x":1}`),
				loopToolMsg("fetchB", `{"y":2}`),
				loopToolMsg("fetchA", `{"x":1}`),
				loopToolMsg("fetchB", `{"y":2}`),
			}, ","),
			wantHint: LoopSequenceHint,
		},
		{
			name: "three-call cycle repeats",
			messages: strings.Join([]string{
				loopToolMsg("a", `{}`),
				loopToolMsg("b", `{}`),
				loopToolMsg("c", `{}`),
				loopToolMsg("a", `{}`),
				loopToolMsg("b", `{}`),
				loopToolMsg("c", `{}`),
			}, ","),
			wantHint: LoopSequenceHint,
		},
		{
			name: "same args in different key order still repeat",
			messages: strings.Join([]string{
				loopToolMsg("read", `{"b":1,"a":2}`),
				loopToolMsg("write", `{}`),
				loopToolMsg("read", `{"a":2,"b":1}`),
				loopToolMsg("write", `{}`),
			}, ","),
			wantHint: LoopSequenceHint,
		},
		{
			name: "different args break the sequence",
			messages: strings.Join([]string{
				loopToolMsg("fetchA", `{"x":1}`),
				loopToolMsg("fetchB", `{"y":2}`),
				loopToolMsg("fetchA", `{"x":9}`),
				loopToolMsg("fetchB", `{"y":2}`),
			}, ","),
			wantHint: "",
		},
		{
			name: "single call repeated is the watchdog's job, not a sequence",
			messages: strings.Join([]string{
				loopToolMsg("fetchA", `{"x":1}`),
				loopToolMsg("fetchA", `{"x":1}`),
				loopToolMsg("fetchA", `{"x":1}`),
			}, ","),
			wantHint: "",
		},
		{
			name:     "normal varied history",
			messages: strings.Join([]string{loopToolMsg("a", `{}`), loopToolMsg("b", `{}`), loopToolMsg("c", `{}`)}, ","),
			wantHint: "",
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			if got := detectRequestLoop(loopDetectBody(tt.messages)); got != tt.wantHint {
				t.Errorf("detectRequestLoop() = %q, want %q", got, tt.wantHint)
			}
		})
	}
}

func TestDetectRequestLoopClaudeShape(t *testing.T) {
	// Claude-format tool_use blocks alternate the same way OpenAI tool_calls do.
	body := []byte(`{"model":"test","messages":[
		{"role":"assistant","content":[{"type":"tool_use","name":"read","input":{"path":"a"}}]},
		{"role":"assistant","content":[{"type":"tool_use","name":"write","input":{}}]},
		{"role":"assistant","content":[{"type":"tool_use","name":"read","input":{"path":"a"}}]},
		{"role":"assistant","content":[{"type":"tool_use","name":"write","input":{}}]}
	]}`)
	if got := detectRequestLoop(body); got != LoopSequenceHint {
		t.Errorf("detectRequestLoop() = %q, want %q", got, LoopSequenceHint)
	}
}

func TestDetectRequestLoopText(t *testing.T) {
	tests := []struct {
		name     string
		messages string
		wantHint string
	}{
		{
			name: "same response three times",
			messages: strings.Join([]string{
				loopTextMsg("Subagent gagal. Saya cek langsung file kuncinya sekarang."),
				loopTextMsg("Subagent gagal. Saya cek langsung file kuncinya sekarang."),
				loopTextMsg("Subagent gagal. Saya cek langsung file kuncinya sekarang."),
			}, ","),
			wantHint: LoopTextMessageHint,
		},
		{
			name: "same planning sentence across different messages",
			messages: strings.Join([]string{
				loopTextMsg("I need to read the key files to understand the layout. Let me start with the config."),
				loopTextMsg("I need to read the key files to understand the layout. The config is next."),
				loopTextMsg("I need to read the key files to understand the layout. Then I will decide."),
			}, ","),
			wantHint: LoopTextSentenceHint,
		},
		{
			name: "two repeats are not a loop yet",
			messages: strings.Join([]string{
				loopTextMsg("Subagent gagal. Saya cek langsung file kuncinya sekarang."),
				loopTextMsg("Subagent gagal. Saya cek langsung file kuncinya sekarang."),
			}, ","),
			wantHint: "",
		},
		{
			name: "short repeats are agreement, not a loop",
			messages: strings.Join([]string{
				loopTextMsg("Yes, noted."),
				loopTextMsg("Yes, noted."),
				loopTextMsg("Yes, noted."),
			}, ","),
			wantHint: "",
		},
		{
			name: "varied planning text passes",
			messages: strings.Join([]string{
				loopTextMsg("I will read the config first to see the current setup."),
				loopTextMsg("The config looks fine, so I will check the logs next."),
				loopTextMsg("Logs show a timeout, so I will retry with a longer window."),
			}, ","),
			wantHint: "",
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			if got := detectRequestLoop(loopDetectBody(tt.messages)); got != tt.wantHint {
				t.Errorf("detectRequestLoop() = %q, want %q", got, tt.wantHint)
			}
		})
	}
}

func TestDetectRequestLoopFailOpen(t *testing.T) {
	for _, body := range []string{
		``,
		`not json`,
		`{"model":"test"}`,
		`{"model":"test","messages":[]}`,
		`{"model":"test","input":[{"role":"user","content":"hi"}]}`,
	} {
		if got := detectRequestLoop([]byte(body)); got != "" {
			t.Errorf("detectRequestLoop(%q) = %q, want empty (fail-open)", body, got)
		}
	}
}
