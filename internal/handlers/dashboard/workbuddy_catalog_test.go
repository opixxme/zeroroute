// 9RouterX — derived from the work of https://github.com/yanstd888/ — port and modifications by the maintainers — https://t.me/aiclub_id
package dashboard

import (
	"context"
	"io"
	"net/http"
	"net/http/httptest"
	"testing"

	"9routerx/proxy/internal/providers"
)

// workbuddyLiveProbe redirects the live-catalogue fetch at a fixture server for
// the duration of a test, so the sync branch and the parser can be pinned
// without touching the real service.
func workbuddyLiveProbe(t *testing.T, body string, status int, gotHeaders *http.Header) func() {
	t.Helper()
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if gotHeaders != nil {
			*gotHeaders = r.Header.Clone()
		}
		w.WriteHeader(status)
		_, _ = w.Write([]byte(body))
	}))
	origURL, origFn := workbuddyConfigURL, workbuddyCatalogFetchFn
	workbuddyConfigURL = srv.URL
	workbuddyCatalogFetchFn = func(ctx context.Context, url, token string) ([]byte, int, error) {
		req, err := http.NewRequestWithContext(ctx, http.MethodGet, url, nil)
		if err != nil {
			return nil, 0, err
		}
		workbuddyClientHeaders(req, token)
		resp, err := http.DefaultClient.Do(req)
		if err != nil {
			return nil, 0, err
		}
		defer func() { _ = resp.Body.Close() }()
		raw, err := io.ReadAll(resp.Body)
		return raw, resp.StatusCode, err
	}
	t.Cleanup(func() {
		srv.Close()
		workbuddyConfigURL, workbuddyCatalogFetchFn = origURL, origFn
	})
	return srv.Close
}

// TestIsWorkbuddyFamily pins the provider-id match the sync branch keys on.
func TestIsWorkbuddyFamily(t *testing.T) {
	for _, id := range []string{"workbuddy", "WorkBuddy", " workbuddy "} {
		if !isWorkbuddyFamily(id) {
			t.Errorf("isWorkbuddyFamily(%q) = false, want true", id)
		}
	}
	for _, id := range []string{"codebuddy-cn", "codebuddy-intl", "cbcn", "cbai", "openai"} {
		if isWorkbuddyFamily(id) {
			t.Errorf("isWorkbuddyFamily(%q) = true, want false; WorkBuddy must not inherit the CodeBuddy family", id)
		}
	}
}

// TestParseWorkbuddyConfig_ArrayForm pins the array response shape: the live
// authenticated catalogue answers with data.models as an array.
func TestParseWorkbuddyConfig_ArrayForm(t *testing.T) {
	body := `{"code":0,"data":{"models":[
		{"id":"claude-sonnet-4.5","name":"Claude Sonnet 4.5"},
		{"id":"gpt-5.4","name":"GPT 5.4"}
	]}}`
	items := parseWorkbuddyConfig(body)
	if len(items) != 2 {
		t.Fatalf("array form parsed %d models, want 2", len(items))
	}
	if items[0]["id"] != "claude-sonnet-4.5" {
		t.Errorf("first model id = %v, want claude-sonnet-4.5", items[0]["id"])
	}
	if items[0]["name"] != "Claude Sonnet 4.5" {
		t.Errorf("first model name = %v, want Claude Sonnet 4.5", items[0]["name"])
	}
}

// TestParseWorkbuddyConfig_ObjectMapForm pins the object-map response shape:
// the same catalogue also answers keyed by id, which a models[] decoder alone
// drops silently.
func TestParseWorkbuddyConfig_ObjectMapForm(t *testing.T) {
	body := `{"code":0,"data":{"models":{
		"claude-sonnet-4.5":{"name":"Claude Sonnet 4.5"},
		"gpt-5.4":{"model":"gpt-5.4","name":"GPT 5.4"}
	}}}`
	items := parseWorkbuddyConfig(body)
	if len(items) != 2 {
		t.Fatalf("object-map form parsed %d models, want 2", len(items))
	}
	want := map[string]bool{"claude-sonnet-4.5": true, "gpt-5.4": true}
	for _, item := range items {
		id, _ := item["id"].(string)
		if !want[id] {
			t.Errorf("object-map form produced unexpected id %q", id)
		}
	}
}

// TestParseWorkbuddyConfig_FiltersMediaOnly pins that the media surfaces the
// service also lists are not offered as chat rows: a model a chat-completions
// client can never call is a row that fails on first use.
func TestParseWorkbuddyConfig_FiltersMediaOnly(t *testing.T) {
	body := `{"code":0,"data":{"models":[
		{"id":"claude-sonnet-4.5","name":"Claude Sonnet 4.5"},
		{"id":"image-generator","name":"Image Generator"},
		{"id":"tts-preview","name":"TTS Preview"},
		{"id":"video-generator","name":"Video Generator"}
	]}}`
	items := parseWorkbuddyConfig(body)
	if len(items) != 1 {
		t.Fatalf("parsed %d models, want only the chat model", len(items))
	}
	if id, _ := items[0]["id"].(string); id != "claude-sonnet-4.5" {
		t.Errorf("kept model %q, want the chat model only", id)
	}
}

// TestFetchWorkbuddyModels_SendsClientHeaders pins that the sync call carries
// the full client header profile: the service answers 200 with models:null for
// a request without them, so a profile-less fetch would look like an empty
// catalogue instead of a rejection.
func TestFetchWorkbuddyModels_SendsClientHeaders(t *testing.T) {
	var got http.Header
	defer workbuddyLiveProbe(t, `{"code":0,"data":{"models":null}}`, http.StatusOK, &got)()
	_, _ = fetchWorkbuddyModels(context.Background(), "workbuddy", `{"accessToken":"tok-1"}`)
	if got == nil {
		t.Fatal("no request reached the fixture")
	}
	want := map[string]string{
		"User-Agent":       "WorkBuddy/5.5.6",
		"X-Product":        "SaaS",
		"X-IDE-Type":       "WorkBuddy",
		"X-IDE-Name":       "WorkBuddy",
		"X-IDE-Version":    "5.5.6",
		"X-Requested-With": "XMLHttpRequest",
		"X-Domain":         "www.workbuddy.ai",
		"Authorization":    "Bearer tok-1",
	}
	for k, v := range want {
		if got.Get(k) != v {
			t.Errorf("header %s = %q, want %q", k, got.Get(k), v)
		}
	}
}

// TestFetchWorkbuddyModels_NoTokenIsAnError pins that a connection without a
// credential fails loudly instead of surfacing the null catalogue the service
// sends back for an unauthenticated request: "sync returned nothing" is a dead
// end for the operator, an explicit 401 is a fixable one.
func TestFetchWorkbuddyModels_NoTokenIsAnError(t *testing.T) {
	defer workbuddyLiveProbe(t, `{"code":0,"data":{"models":null}}`, http.StatusOK, nil)()
	if _, err := fetchWorkbuddyModels(context.Background(), "workbuddy", `{}`); err == nil {
		t.Error("fetchWorkbuddyModels succeeded with no stored credential")
	}
}

// TestFetchWorkbuddyModels_UpstreamErrorSurfaces pins that an upstream failure
// is reported, not swallowed into an empty list.
func TestFetchWorkbuddyModels_UpstreamErrorSurfaces(t *testing.T) {
	defer workbuddyLiveProbe(t, `{"code":401,"message":"unauthorized"}`, http.StatusOK, nil)()
	_, err := fetchWorkbuddyModels(context.Background(), "workbuddy", `{"accessToken":"bad"}`)
	if err == nil {
		t.Error("a rejecting upstream was reported as success")
	}
}

// TestWorkbuddyStaticHeaders_Complete pins W-3: the chat lane carries the full
// client profile, not only the sync path does.
func TestWorkbuddyStaticHeaders_Complete(t *testing.T) {
	p, ok := providers.KnownProviders["workbuddy"]
	if !ok {
		t.Fatal("workbuddy provider config missing")
	}
	for k, v := range map[string]string{
		"User-Agent":       "WorkBuddy/5.5.6",
		"X-Product":        "SaaS",
		"X-IDE-Type":       "WorkBuddy",
		"X-IDE-Name":       "WorkBuddy",
		"X-IDE-Version":    "5.5.6",
		"X-Requested-With": "XMLHttpRequest",
		"X-Domain":         "www.workbuddy.ai",
	} {
		if p.StaticHeaders[k] != v {
			t.Errorf("StaticHeaders[%s] = %q, want %q", k, p.StaticHeaders[k], v)
		}
	}
}

// TestFetchWorkbuddyModels_UsesLiveConfigEndpoint pins that the sync reads the
// live authenticated catalogue rather than a /models URL built by appending to
// the chat BaseURL — the 404 the generic branch produced.
func TestFetchWorkbuddyModels_UsesLiveConfigEndpoint(t *testing.T) {
	defer workbuddyLiveProbe(t, `{"code":0,"data":{"models":[{"id":"claude-sonnet-4.5","name":"Claude Sonnet 4.5"}]}}`, http.StatusOK, nil)()
	items, err := fetchWorkbuddyModels(context.Background(), "workbuddy", `{"accessToken":"tok-1"}`)
	if err != nil {
		t.Fatalf("fetchWorkbuddyModels: %v", err)
	}
	if len(items) != 1 || items[0]["id"] != "claude-sonnet-4.5" {
		t.Fatalf("models = %v, want the single chat model from the fixture", items)
	}
}
