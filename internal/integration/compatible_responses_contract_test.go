//go:build integration

// 9RouterX — source port and modifications by https://github.com/yanstd888/ — https://t.me/aiclub_id
// ZRouterX — fork of 9RouterX by yanstd888 (https://github.com/yanstd888/9routerx), maintained by zaiyin (https://github.com/zaiyin/zrouterx)
package integration

import (
	"bytes"
	"encoding/json"
	"net/http"
	"reflect"
	"testing"

	_ "zrouterx/proxy/internal/testnet"
)

// Stored apiType must override a legacy -chat- node ID, as pinned upstream by
// tests/unit/openai-compatible-apitype-resolution.test.js. Picking /responses
// alone is insufficient: both sides of the proxy must speak the right contract.
func TestCompatibleResponsesUpstreamContract(t *testing.T) {
	const (
		model = "contract-model"
		reply = `{"id":"resp-contract","object":"response","created_at":1700000000,"status":"completed","model":"contract-model","output":[{"id":"msg-contract","type":"message","status":"completed","role":"assistant","content":[{"type":"output_text","text":"offline contract reply","annotations":[]}]}],"usage":{"input_tokens":11,"output_tokens":7,"total_tokens":18},"metadata":{"fixture":"offline-contract"}}`
	)
	tests := []struct {
		name   string
		path   string
		body   any
		prompt string
		check  func(*testing.T, *Result)
	}{
		{
			name:   "chat_json",
			path:   "/v1/chat/completions",
			body:   ChatBody("responses-contract/"+model, false),
			prompt: "Summarize the Go memory model.",
			check:  assertCompatibleResponsesChatReply,
		},
		{
			name:   "dashboard_probe",
			path:   "/api/models/test",
			body:   map[string]string{"model": "responses-contract/" + model},
			prompt: "hi",
			check: func(t *testing.T, res *Result) {
				var verdict struct {
					OK    bool   `json:"ok"`
					Error string `json:"error"`
				}
				res.Decode(t, &verdict)
				if !verdict.OK {
					t.Errorf("dashboard probe ok = false, error = %q; want true", verdict.Error)
				}
			},
		},
		{
			name:   "native_responses_control",
			path:   "/v1/responses",
			body:   `{"model":"responses-contract/contract-model","input":"Summarize the Go memory model.","stream":false}`,
			prompt: "Summarize the Go memory model.",
			check: func(t *testing.T, res *Result) {
				// Compare the entire opaque object, including extension fields,
				// without constraining JSON key order or insignificant whitespace.
				var got, want any
				res.Decode(t, &got)
				if err := json.Unmarshal([]byte(reply), &want); err != nil {
					t.Fatalf("decode Responses fixture: %v", err)
				}
				if !reflect.DeepEqual(got, want) {
					t.Errorf("native Responses body = %s, want original upstream object", res.Body)
				}
			},
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			env := newEnv(t)
			// Return a known success even for a malformed request so request-
			// and response-translation failures remain independently visible.
			up := env.NewUpstream(t, JSONResponder(http.StatusOK, reply))
			addCompatibleResponsesContractNode(t, env, up)

			res := env.Post(t, tt.path, tt.body)
			if count := up.Count(); count != 1 {
				t.Fatalf("upstream request count = %d, want 1 (gateway status %d)", count, res.Status)
			}
			last := up.Last(t)
			if last.Method != http.MethodPost || last.Path != "/v1/responses" {
				t.Errorf("upstream route = %s %s, want POST /v1/responses", last.Method, last.Path)
			}
			if got := last.Model(t); got != model {
				t.Errorf("upstream model = %q, want %q", got, model)
			}
			var sent struct {
				Input    json.RawMessage `json:"input"`
				Messages json.RawMessage `json:"messages"`
			}
			if err := json.Unmarshal(last.Body, &sent); err != nil {
				t.Fatalf("decode upstream request: %v", err)
			}
			if len(sent.Input) == 0 || !bytes.Contains(sent.Input, []byte(tt.prompt)) {
				t.Errorf("upstream input = %q, want populated Responses input containing %q", sent.Input, tt.prompt)
			}
			if len(sent.Messages) != 0 {
				t.Errorf("upstream messages = %s, want field absent", sent.Messages)
			}
			// Do not constrain the upstream stream flag: a gateway may fold
			// Responses SSE for a non-streaming client.
			if res.Status != http.StatusOK {
				t.Fatalf("gateway status = %d, want 200: %s", res.Status, truncate(res.Body))
			}
			tt.check(t, res)
		})
	}
}

func addCompatibleResponsesContractNode(t *testing.T, env *Env, up *Upstream) {
	t.Helper()
	const (
		provider = "openai-compatible-chat-contract"
		connID   = "conn-responses-contract"
	)
	base := up.URL + "/v1"
	nodeData := `{"prefix":"responses-contract","apiType":"responses","baseUrl":"` + base + `"}`
	if _, err := env.Repo.CreateProviderNode(provider, "openai-compatible", "Responses Contract", nodeData); err != nil {
		t.Fatalf("create Responses node: %v", err)
	}
	env.AddConnection(t, connID, provider, "Responses Contract", up, "sk-offline-fixture")
	// AddConnection defaults to a complete /chat/completions route. Replace it
	// with the API root on both rows; native Responses resolves the node first.
	data := `{"apiKey":"sk-offline-fixture","baseUrl":"` + base + `","providerSpecificData":` + nodeData + `}`
	if err := env.Repo.UpdateConnectionData(connID, data); err != nil {
		t.Fatalf("configure Responses connection: %v", err)
	}
	stored, err := env.Repo.GetProviderConnectionByID(connID)
	if err != nil || stored == nil {
		t.Fatalf("read Responses connection: row present = %t, error = %v", stored != nil, err)
	}
	var config struct {
		BaseURL              string `json:"baseUrl"`
		ProviderSpecificData struct {
			BaseURL string `json:"baseUrl"`
			APIType string `json:"apiType"`
		} `json:"providerSpecificData"`
	}
	if err := json.Unmarshal([]byte(stored.Data), &config); err != nil {
		t.Fatalf("decode stored Responses connection: %v", err)
	}
	if config.BaseURL != base || config.ProviderSpecificData.BaseURL != base || config.ProviderSpecificData.APIType != "responses" {
		t.Fatal("Responses connection did not retain fake API root and stored apiType")
	}
}

func assertCompatibleResponsesChatReply(t *testing.T, res *Result) {
	t.Helper()
	var completion struct {
		Object  string `json:"object"`
		Choices []struct {
			Message struct {
				Role    string `json:"role"`
				Content string `json:"content"`
			} `json:"message"`
			FinishReason string `json:"finish_reason"`
		} `json:"choices"`
	}
	res.Decode(t, &completion)
	if completion.Object != "chat.completion" {
		t.Errorf("client object = %q, want chat.completion", completion.Object)
	}
	if len(completion.Choices) != 1 {
		t.Fatalf("client choices count = %d, want 1", len(completion.Choices))
	}
	choice := completion.Choices[0]
	if choice.Message.Role != "assistant" || choice.Message.Content != "offline contract reply" || choice.FinishReason != "stop" {
		t.Errorf("client choice = %+v, want assistant reply with finish_reason stop", choice)
	}
}
