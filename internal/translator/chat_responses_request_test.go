package translator

import (
	"bytes"
	"encoding/json"
	"fmt"
	"reflect"
	"strings"
	"testing"
)

func TestChatToResponsesRequest(t *testing.T) {
	tests := []struct {
		name  string
		input string
		want  string
	}{
		{
			name: "bridge preserves exact model ordinary fields and explicit zero settings",
			input: `{"model":"vendor/o5-custom-high","messages":[{"role":"user","content":"hi"}],
				"stream":false,"store":true,"temperature":0,"top_p":0,"service_tier":"fast",
				"prompt_cache_key":"cache-1","parallel_tool_calls":false,"metadata":{"n":9007199254740993}}`,
			want: `{"model":"vendor/o5-custom-high","input":[{"type":"message","role":"user",
				"content":[{"type":"input_text","text":"hi"}]}],"instructions":"","stream":true,"store":false,
				"temperature":0,"top_p":0,"service_tier":"fast","prompt_cache_key":"cache-1",
				"parallel_tool_calls":false,"metadata":{"n":9007199254740993}}`,
		},
		{
			name: "first developer instructions only and mixed image content",
			input: `{"model":"unchanged","messages":[
				{"role":"developer","content":[{"type":"text","text":"first"},{"content":"second"},{"text":"","content":"ignored"},{"other":true}]}, 
				{"role":"system","content":"ignored"},
				{"role":"user","id":"msg_user","content":[{"type":"text","text":"look"},
				{"type":"image_url","image_url":{"url":"data:image/png;base64,AA==","detail":"high"}},
				{"type":"image_url","image_url":"https://example.invalid/image.png"},
				{"type":"input_image","file_id":"file-1","detail":"low","extra":true}]},
				{"role":"assistant","id":"msg_assistant","content":[{"type":"text","text":"seen"}]}]}`,
			want: `{"model":"unchanged","instructions":"first\nsecond","stream":true,"store":false,"input":[
				{"type":"message","role":"user","id":"msg_user","content":[{"type":"input_text","text":"look"},
				{"type":"input_image","image_url":"data:image/png;base64,AA==","detail":"high"},
				{"type":"input_image","image_url":"https://example.invalid/image.png","detail":"auto"},
				{"type":"input_image","file_id":"file-1","detail":"low","extra":true}]},
				{"type":"message","role":"assistant","id":"msg_assistant","content":[{"type":"output_text","text":"seen"}]}]}`,
		},
		{
			name:  "empty first instructions are not replaced by later system",
			input: `{"messages":[{"role":"system","content":{"text":"not text"}},{"role":"developer","content":"later"}]}`,
			want:  `{"instructions":"","input":[],"stream":true,"store":false}`,
		},
		{
			name: "nested tools flatten without schema policy and named choice maps",
			input: `{"messages":[],"tools":[{"type":"function","function":{"name":" lookup ","description":"find",
				"parameters":{"type":"object","properties":{"key":{"type":"string","pattern":"\\p{L}+"}},"custom":true},
				"strict":false,"extra":{"preserve":1}}},{"type":"function","function":{"name":"   "}},
				{"type":"function","name":"flat","parameters":{"type":"object"}},
				{"type":"web_search_preview","search_context_size":"low"}],
				"tool_choice":{"type":"function","function":{"name":"lookup"}}}`,
			want: `{"instructions":"","input":[],"stream":true,"store":false,"tools":[
				{"type":"function","name":"lookup","description":"find",
				"parameters":{"type":"object","properties":{"key":{"type":"string","pattern":"\\p{L}+"}},"custom":true},
				"strict":false,"extra":{"preserve":1}},
				{"type":"function","name":"flat","parameters":{"type":"object"}},
				{"type":"web_search_preview","search_context_size":"low"}],"tool_choice":{"type":"function","name":"lookup"}}`,
		},
		{
			name: "reasoning and message IDs survive before calls and outputs",
			input: `{"messages":[{"role":"assistant","id":"msg_1","reasoning_id":"rs_1","reasoning_content":"plan",
				"encrypted_content":"secret","content":"calling","tool_calls":[{"id":"call_abc","type":"function",
				"function":{"name":" lookup ","arguments":{"key":9007199254740993}}},
				{"id":"skip","function":{"name":" ","arguments":"{}"}}]},
				{"role":"tool","id":"output_1","tool_call_id":"call_abc","content":[{"type":"text","text":"ok"},{"code":2}]}]}`,
			want: `{"instructions":"","stream":true,"store":false,"input":[
				{"type":"reasoning","id":"rs_1","summary":[{"type":"summary_text","text":"plan"}],"encrypted_content":"secret"},
				{"type":"message","role":"assistant","id":"msg_1","content":[{"type":"output_text","text":"calling"}]},
				{"type":"function_call","call_id":"call_abc","name":"lookup","arguments":"{\"key\":9007199254740993}"},
				{"type":"function_call_output","id":"output_1","call_id":"call_abc","output":"ok{\"code\":2}"}]}`,
		},
		{
			name: "standalone and nested reasoning preserve IDs and opaque encrypted content",
			input: `{"messages":[{"type":"reasoning","id":"rs_native","summary":[{"type":"summary_text","text":"before"}],
				"encrypted_content":"native-blob"},{"role":"assistant","id":"msg_native","content":"first"},
				{"role":"assistant","id":"msg_nested","reasoning":{"id":"rs_nested","summary":[{"type":"summary_text","text":"nested"}],
				"encrypted_content":"nested-blob"},"content":"second"}]}`,
			want: `{"instructions":"","stream":true,"store":false,"input":[
				{"type":"reasoning","id":"rs_native","summary":[{"type":"summary_text","text":"before"}],"encrypted_content":"native-blob"},
				{"type":"message","role":"assistant","id":"msg_native","content":[{"type":"output_text","text":"first"}]},
				{"type":"reasoning","id":"rs_nested","summary":[{"type":"summary_text","text":"nested"}],"encrypted_content":"nested-blob"},
				{"type":"message","role":"assistant","id":"msg_nested","content":[{"type":"output_text","text":"second"}]}]}`,
		},
		{
			name: "reasoning effort normalizes without model policy and retains ordinary fields",
			input: `{"model":"o5-high","messages":[],"reasoning":{"effort":"low","summary":"detailed"},
				"reasoning_effort":"max","service_tier":null,"prompt_cache_key":null,"frequency_penalty":0.5}`,
			want: `{"model":"o5-high","instructions":"","input":[],"stream":true,"store":false,
				"reasoning":{"effort":"max","summary":"auto"},"service_tier":null,"prompt_cache_key":null,"frequency_penalty":0.5}`,
		},
		{
			name: "reasoning config without effort alias passes opaque fields",
			input: `{"messages":[],"reasoning":{"effort":"low","summary":"detailed","custom":9007199254740993},
				"tool_choice":"required"}`,
			want: `{"instructions":"","input":[],"stream":true,"store":false,
				"reasoning":{"effort":"low","summary":"detailed","custom":9007199254740993},"tool_choice":"required"}`,
		},
		{
			name: "unknown message blocks become text and empty assistant tool turn omits message",
			input: `{"messages":[{"role":"user","content":[{"type":"custom","content":{"n":1}},{"type":"custom","flag":true}]},
				{"role":"assistant","content":null,"tool_calls":[{"id":"call_1","function":{"name":"run"}}]}]}`,
			want: `{"instructions":"","stream":true,"store":false,"input":[{"type":"message","role":"user","content":[
				{"type":"input_text","text":"{\"n\":1}"},{"type":"input_text","text":"{\"type\":\"custom\",\"flag\":true}"}]},
				{"type":"function_call","call_id":"call_1","name":"run","arguments":"{}"}]}`,
		},
		{
			name: "structured output maps text format and retains text settings",
			input: `{"messages":[],"response_format":{"type":"json_schema","json_schema":{"name":"answer","strict":false,
				"schema":{"type":"object","properties":{"ok":{"type":"boolean"}}}}},"text":{"verbosity":"low"}}`,
			want: `{"instructions":"","input":[],"stream":true,"store":false,"text":{"verbosity":"low","format":{
				"type":"json_schema","name":"answer","strict":false,"schema":{"type":"object","properties":{"ok":{"type":"boolean"}}}}}}`,
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			got, err := ChatToResponsesRequest([]byte(tt.input))
			if err != nil {
				t.Fatalf("ChatToResponsesRequest: %v", err)
			}
			assertChatResponsesJSON(t, got, []byte(tt.want))
		})
	}
}

func TestChatToResponsesRequestTokenPrecedence(t *testing.T) {
	tests := []struct {
		name, fields string
		want         string
	}{
		{"output wins and one is not clamped", `"max_output_tokens":1,"max_completion_tokens":2,"max_tokens":3`, "1"},
		{"completion wins", `"max_completion_tokens":1,"max_tokens":3`, "1"},
		{"legacy maps", `"max_tokens":1`, "1"},
		{"explicit zero wins", `"max_output_tokens":0,"max_tokens":3`, "0"},
		{"explicit null wins", `"max_output_tokens":null,"max_tokens":3`, "null"},
		{"absent stays absent", `"model":"m"`, ""},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			got, err := ChatToResponsesRequest([]byte(`{"messages":[],` + tt.fields + `}`))
			if err != nil {
				t.Fatal(err)
			}
			var fields map[string]json.RawMessage
			if err := json.Unmarshal(got, &fields); err != nil {
				t.Fatal(err)
			}
			if string(fields["max_output_tokens"]) != tt.want {
				t.Errorf("max_output_tokens = %s, want %s", fields["max_output_tokens"], tt.want)
			}
			for _, key := range []string{"max_tokens", "max_completion_tokens"} {
				if _, present := fields[key]; present {
					t.Errorf("legacy field %s remains in %s", key, got)
				}
			}
		})
	}
}

func TestChatToResponsesRequestReasoningAliases(t *testing.T) {
	tests := []struct {
		name, fields, summary, encrypted, id string
	}{
		{"normalized reasoning string", `"reasoning":"normalized"`, "normalized", "", ""},
		{"encrypted alias", `"reasoning_encrypted_content":"alias"`, "", "alias", ""},
		{"encrypted object", `"reasoning":{"id":"rs_obj","encrypted_content":"nested"}`, "", "nested", "rs_obj"},
		{"details fallback", `"reasoning_details":[{"id":"rs_detail","text":"one"},{"content":"two"}]`, "one\ntwo", "", "rs_detail"},
		{"preferred fields win", `"reasoning_content":"first","reasoning":"second","encrypted_content":"first-enc","reasoning_encrypted_content":"second-enc"`, "first", "first-enc", ""},
		{"blank content uses alias", `"reasoning_content":"  ","reasoning":"fallback"`, "fallback", "", ""},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			body := `{"messages":[{"role":"assistant","content":null,` + tt.fields + `}]}`
			got, err := ChatToResponsesRequest([]byte(body))
			if err != nil {
				t.Fatal(err)
			}
			var response struct {
				Input []struct {
					Type, ID         string
					Summary          []ResponsesSummary `json:"summary"`
					EncryptedContent string             `json:"encrypted_content"`
				} `json:"input"`
			}
			if err := json.Unmarshal(got, &response); err != nil {
				t.Fatal(err)
			}
			if len(response.Input) != 1 {
				t.Fatalf("expected only reasoning item, got %s", got)
			}
			item := response.Input[0]
			if item.Type != "reasoning" || item.ID != tt.id || item.EncryptedContent != tt.encrypted {
				t.Errorf("reasoning metadata = %+v", item)
			}
			if text := joinNonEmptyText(item.Summary); text != tt.summary {
				t.Errorf("summary = %q, want %q", text, tt.summary)
			}
		})
	}
}

func TestChatToResponsesRequestToolCoercion(t *testing.T) {
	tests := []struct {
		name, arguments, content, wantArguments, wantOutput string
	}{
		{"JSON string stays single encoded", `"{ \"x\": 1 }"`, `"done"`, `{ "x": 1 }`, "done"},
		{"object encodes once", `{"x":1}`, `{"ok":true}`, `{"x":1}`, `{"ok":true}`},
		{"partial arguments fall back", `"{partial"`, `null`, "{}", ""},
		{"empty arguments", `""`, `[]`, "{}", ""},
		{"null arguments", `null`, `42`, "{}", "42"},
		{"array arguments and output", `[1,2]`, `[{"text":"a"},{"text":"b"},{"value":3}]`, "[1,2]", `ab{"value":3}`},
		{"scalar arguments and output", `false`, `false`, "false", "false"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			body := fmt.Sprintf(`{"messages":[{"role":"assistant","content":null,"tool_calls":[
				{"id":"call_exact","function":{"name":"run","arguments":%s}}]},
				{"role":"tool","tool_call_id":"call_exact","content":%s}]}`, tt.arguments, tt.content)
			got, err := ChatToResponsesRequest([]byte(body))
			if err != nil {
				t.Fatal(err)
			}
			var response struct {
				Input []struct {
					Type      string `json:"type"`
					CallID    string `json:"call_id"`
					Arguments string `json:"arguments"`
					Output    string `json:"output"`
				} `json:"input"`
			}
			if err := json.Unmarshal(got, &response); err != nil {
				t.Fatal(err)
			}
			if len(response.Input) != 2 {
				t.Fatalf("expected call and output without empty assistant message, got %s", got)
			}
			call, output := response.Input[0], response.Input[1]
			if call.CallID != "call_exact" || output.CallID != call.CallID {
				t.Errorf("call IDs lost: %s", got)
			}
			if call.Arguments != tt.wantArguments || output.Output != tt.wantOutput {
				t.Errorf("arguments = %q; output = %q; want %q, %q", call.Arguments, output.Output, tt.wantArguments, tt.wantOutput)
			}
		})
	}
}

func TestChatToResponsesRequestStableCallIDs(t *testing.T) {
	longID := strings.Repeat("x", 80)
	body := fmt.Sprintf(`{"messages":[{"role":"assistant","tool_calls":[
		{"function":{"name":"first"}},{"id":"call_0","function":{"name":"second"}},
		{"id":%q,"function":{"name":"third"}}]},
		{"role":"tool","content":"first"},{"role":"tool","tool_call_id":"call_0","content":"second"},
		{"role":"tool","tool_call_id":%q,"content":"third"}]}`, longID, longID)
	first, err := ChatToResponsesRequest([]byte(body))
	if err != nil {
		t.Fatal(err)
	}
	second, err := ChatToResponsesRequest([]byte(body))
	if err != nil {
		t.Fatal(err)
	}
	if !bytes.Equal(first, second) {
		t.Fatalf("translation is not deterministic:\n%s\n%s", first, second)
	}
	var response struct {
		Input []struct {
			CallID string `json:"call_id"`
		} `json:"input"`
	}
	if err := json.Unmarshal(first, &response); err != nil {
		t.Fatal(err)
	}
	if len(response.Input) != 6 {
		t.Fatalf("expected three calls and outputs: %s", first)
	}
	for index, want := range []string{"call_1", "call_0", longID[:64]} {
		if response.Input[index].CallID != want || response.Input[index+3].CallID != want {
			t.Errorf("call/output pair %d did not preserve ID %q: %s", index, want, first)
		}
	}
}

func TestChatToResponsesRequestNativeAndInvalid(t *testing.T) {
	for _, input := range []string{
		` { "model":"vendor/model-high", "input":[], "stream":false, "store":true, "unknown":{"n":1}, "max_tokens":1 } `,
		`{"input":"hi","future_native_field":true,"tools":{"not":"Chat tools"}}`,
		`{"input":null,"messages":"do not parse native"}`,
	} {
		t.Run("native "+input, func(t *testing.T) {
			got, err := ChatToResponsesRequest([]byte(input))
			if err != nil || string(got) != input {
				t.Fatalf("native body changed: %s; error: %v", got, err)
			}
		})
	}
	for _, input := range []string{`{`, `null`, `[]`, `{"messages":{}}`, `{"messages":[{"role":"user","content":12}]}`, `{"tools":[{"type":"function","function":12}]}`} {
		t.Run("invalid "+input, func(t *testing.T) {
			if got, err := ChatToResponsesRequest([]byte(input)); err == nil || got != nil {
				t.Fatalf("expected error and nil body, got %s, %v", got, err)
			}
		})
	}
}

func assertChatResponsesJSON(t *testing.T, got, want []byte) {
	t.Helper()
	decode := func(raw []byte) any {
		decoder := json.NewDecoder(bytes.NewReader(raw))
		decoder.UseNumber()
		var value any
		if err := decoder.Decode(&value); err != nil {
			t.Fatalf("invalid JSON %s: %v", raw, err)
		}
		return value
	}
	if !reflect.DeepEqual(decode(got), decode(want)) {
		t.Errorf("ChatToResponsesRequest:\n got %s\nwant %s", got, want)
	}
}
