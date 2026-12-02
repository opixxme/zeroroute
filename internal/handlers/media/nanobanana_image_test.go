// 9RouterX — ported & modified by https://github.com/yanstd888/ — https://t.me/aiclub_id
// ZRouterX — fork of 9RouterX by yanstd888 (https://github.com/yanstd888/9routerx), maintained by zaiyin (https://github.com/zaiyin/zrouterx)
package media

import (
	json "encoding/json/v2"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"zrouterx/proxy/internal/db"
	"zrouterx/proxy/internal/providers"
)

func nanoBananaTestHandler(t *testing.T, base string, apiKey string) *MediaHandler {
	t.Helper()
	orig, ok := providers.KnownProviders["nanobanana"]
	if !ok {
		t.Fatal("nanobanana config missing")
	}
	cfg := orig
	cfg.BaseURL = base + "/v1/chat/completions"
	cfg.ImageURL = base + "/api/v1/nanobanana/generate"
	providers.KnownProviders["nanobanana"] = cfg
	t.Cleanup(func() { providers.KnownProviders["nanobanana"] = orig })

	database, cleanup := setupMultimodalTestDB(t)
	t.Cleanup(cleanup)
	data, _ := json.Marshal(map[string]any{"apiKey": apiKey})
	if apiKey == "" {
		data, _ = json.Marshal(map[string]any{})
	}
	if _, err := database.Exec(`INSERT INTO providerConnections (id, provider, authType, name, priority, isActive, data, createdAt, updatedAt) VALUES
		('conn-nb', 'nanobanana', 'apikey', 'NanoBanana Test', 1, 1, ?, '2026-07-18T00:00:00Z', '2026-07-18T00:00:00Z')`, string(data)); err != nil {
		t.Fatalf("seed connection: %v", err)
	}
	return newTestMediaHandler(db.NewRepo(database))
}

func nanoBananaFastPoll(t *testing.T) {
	t.Helper()
	oldInterval, oldDeadline := nanoBananaPollInterval, nanoBananaPollDeadline
	nanoBananaPollInterval, nanoBananaPollDeadline = 5*time.Millisecond, 5*time.Second
	t.Cleanup(func() { nanoBananaPollInterval, nanoBananaPollDeadline = oldInterval, oldDeadline })
}

func nanoBananaPost(t *testing.T, h *MediaHandler, payload string) *httptest.ResponseRecorder {
	t.Helper()
	req := httptest.NewRequest(http.MethodPost, "/v1/images/generations", strings.NewReader(payload))
	req.Header.Set("Content-Type", "application/json")
	rec := httptest.NewRecorder()
	h.HandleImages(rec, req)
	return rec
}

func TestNanoBananaImageSize(t *testing.T) {
	for _, tc := range []struct{ in, want string }{
		{"1024x1024", "1:1"},
		{"1024x1792", "9:16"},
		{"1792x1024", "16:9"},
		{"1024x1536", "2:3"},
		{"1536x1024", "3:2"},
		{"auto", "1:1"},
		{"", "1:1"},
		{"512x512", "1:1"},
	} {
		if got := nanoBananaImageSize(tc.in); got != tc.want {
			t.Errorf("nanoBananaImageSize(%q) = %q, want %q", tc.in, got, tc.want)
		}
	}
}

func TestNanoBananaEndpoints(t *testing.T) {
	cfg := &providers.ProviderConfig{
		BaseURL:  "https://api.nanobananaapi.ai/v1/chat/completions",
		ImageURL: "https://api.nanobananaapi.ai/api/v1/nanobanana/generate",
	}
	gen, poll := nanoBananaEndpoints(cfg, nil)
	if gen != "https://api.nanobananaapi.ai/api/v1/nanobanana/generate" {
		t.Errorf("generate = %q", gen)
	}
	if poll != "https://api.nanobananaapi.ai/api/v1/nanobanana/record-info" {
		t.Errorf("poll = %q", poll)
	}
	if gen, poll := nanoBananaEndpoints(nil, nil); gen != nanoBananaGenerateURL || poll != nanoBananaPollURL {
		t.Errorf("defaults = %q, %q", gen, poll)
	}
}

func TestHandleImages_NanoBananaSubmitPoll(t *testing.T) {
	nanoBananaFastPoll(t)
	var mu sync.Mutex
	var submitBody map[string]any
	var submitAuth string
	var polls atomic.Int32

	upstream := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		switch r.URL.Path {
		case "/api/v1/nanobanana/generate":
			mu.Lock()
			submitAuth = r.Header.Get("Authorization")
			_ = json.UnmarshalRead(r.Body, &submitBody)
			mu.Unlock()
			_, _ = w.Write([]byte(`{"code":200,"msg":"success","data":{"taskId":"task-1"}}`))
		case "/api/v1/nanobanana/record-info":
			if r.URL.Query().Get("taskId") != "task-1" {
				t.Errorf("poll taskId = %q, want task-1", r.URL.Query().Get("taskId"))
			}
			if n := polls.Add(1); n == 1 {
				_, _ = w.Write([]byte(`{"code":200,"data":{"successFlag":0}}`))
			} else {
				_, _ = w.Write([]byte(`{"code":200,"data":{"successFlag":1,"response":{"resultImageUrl":"https://cdn.example.com/cat.png"}}}`))
			}
		default:
			t.Errorf("unexpected upstream path %s", r.URL.Path)
			w.WriteHeader(http.StatusNotFound)
		}
	}))
	defer upstream.Close()

	h := nanoBananaTestHandler(t, upstream.URL, "nb-secret-key")
	rec := nanoBananaPost(t, h, `{"model":"nb/nanobanana-flash","prompt":"A cute cat wearing a hat","n":1,"size":"1024x1024"}`)

	if rec.Code != http.StatusOK {
		t.Fatalf("expected 200, got %d: %s", rec.Code, rec.Body.String())
	}
	var resp struct {
		Created int64 `json:"created"`
		Data    []struct {
			URL           string `json:"url"`
			RevisedPrompt string `json:"revised_prompt"`
		} `json:"data"`
	}
	if err := json.Unmarshal(rec.Body.Bytes(), &resp); err != nil {
		t.Fatalf("parse response: %v", err)
	}
	if len(resp.Data) != 1 || resp.Data[0].URL != "https://cdn.example.com/cat.png" {
		t.Fatalf("expected result image URL, got %+v", resp.Data)
	}
	if resp.Data[0].RevisedPrompt != "A cute cat wearing a hat" {
		t.Errorf("revised_prompt = %q", resp.Data[0].RevisedPrompt)
	}

	mu.Lock()
	defer mu.Unlock()
	if submitAuth != "Bearer nb-secret-key" {
		t.Errorf("submit Authorization = %q, want Bearer nb-secret-key", submitAuth)
	}
	if submitBody["prompt"] != "A cute cat wearing a hat" {
		t.Errorf("submit prompt = %v", submitBody["prompt"])
	}
	if submitBody["type"] != "TEXTTOIAMGE" {
		t.Errorf("submit type = %v, want TEXTTOIAMGE (upstream spelling)", submitBody["type"])
	}
	if submitBody["numImages"] != float64(1) {
		t.Errorf("submit numImages = %v, want 1", submitBody["numImages"])
	}
	if submitBody["image_size"] != "1:1" {
		t.Errorf("submit image_size = %v, want 1:1", submitBody["image_size"])
	}
	if submitBody["callBackUrl"] != "https://localhost/callback" {
		t.Errorf("submit callBackUrl = %v", submitBody["callBackUrl"])
	}
	if polls.Load() < 2 {
		t.Errorf("expected at least 2 polls (pending then done), got %d", polls.Load())
	}
}

func TestHandleImages_NanoBananaImageToImage(t *testing.T) {
	nanoBananaFastPoll(t)
	var submitBody map[string]any

	upstream := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		if r.URL.Path == "/api/v1/nanobanana/generate" {
			_ = json.UnmarshalRead(r.Body, &submitBody)
			_, _ = w.Write([]byte(`{"code":200,"msg":"success","data":{"taskId":"task-2"}}`))
			return
		}
		_, _ = w.Write([]byte(`{"code":200,"data":{"successFlag":1,"response":{"originImageUrl":"https://cdn.example.com/cat2.png"}}}`))
	}))
	defer upstream.Close()

	h := nanoBananaTestHandler(t, upstream.URL, "nb-secret-key")
	rec := nanoBananaPost(t, h, `{"model":"nanobanana/nanobanana-flash","prompt":"same cat, red hat","image":"https://example.com/cat.png"}`)

	if rec.Code != http.StatusOK {
		t.Fatalf("expected 200, got %d: %s", rec.Code, rec.Body.String())
	}
	if submitBody["type"] != "IMAGETOIAMGE" {
		t.Errorf("submit type = %v, want IMAGETOIAMGE (upstream spelling)", submitBody["type"])
	}
	urls, _ := submitBody["imageUrls"].([]any)
	if len(urls) != 1 || urls[0] != "https://example.com/cat.png" {
		t.Errorf("submit imageUrls = %v", submitBody["imageUrls"])
	}
	if !strings.Contains(rec.Body.String(), "cat2.png") {
		t.Errorf("expected originImageUrl fallback in response, got %s", rec.Body.String())
	}
}

func TestHandleImages_NanoBananaNoAPIKey(t *testing.T) {
	// Upstream parity: a keyless connection is forwarded unauthenticated
	// to the generate endpoint (no Authorization header anywhere) and the
	// vendor's own auth error surfaces as 502 — never a local fail-fast.
	nanoBananaFastPoll(t)
	var mu sync.Mutex
	var submitAuth, pollAuth string
	var reached bool

	upstream := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		mu.Lock()
		reached = true
		if r.URL.Path == "/api/v1/nanobanana/generate" {
			submitAuth = r.Header.Get("Authorization")
		} else {
			pollAuth = r.Header.Get("Authorization")
		}
		mu.Unlock()
		_, _ = w.Write([]byte(`{"code":401,"msg":"Unauthorized – Authentication failed. Please check that your Authorization and Content-Type headers are correctly set."}`))
	}))
	defer upstream.Close()

	h := nanoBananaTestHandler(t, upstream.URL, "")
	rec := nanoBananaPost(t, h, `{"model":"nb/nanobanana-flash","prompt":"A cute cat wearing a hat","n":1}`)

	mu.Lock()
	defer mu.Unlock()
	if !reached {
		t.Fatalf("request never reached the upstream (local fail-fast?) — got status %d: %s", rec.Code, rec.Body.String())
	}
	if submitAuth != "" {
		t.Errorf("submit Authorization = %q, want empty without a key", submitAuth)
	}
	if pollAuth != "" {
		t.Errorf("poll Authorization = %q, want empty without a key", pollAuth)
	}
	if rec.Code != http.StatusBadGateway {
		t.Fatalf("expected upstream auth error as 502, got %d: %s", rec.Code, rec.Body.String())
	}
	if !strings.Contains(rec.Body.String(), "Unauthorized") {
		t.Errorf("expected vendor auth message to surface, got %s", rec.Body.String())
	}
	if strings.Contains(rec.Body.String(), "no API key") || strings.Contains(rec.Body.String(), "has no API key") {
		t.Errorf("local fail-fast error leaked into the response: %s", rec.Body.String())
	}
}

func TestHandleImages_NanoBananaPollFailure(t *testing.T) {
	nanoBananaFastPoll(t)
	upstream := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		if r.URL.Path == "/api/v1/nanobanana/generate" {
			_, _ = w.Write([]byte(`{"code":200,"msg":"success","data":{"taskId":"task-3"}}`))
			return
		}
		_, _ = w.Write([]byte(`{"code":200,"data":{"successFlag":2,"errorMessage":"content policy violation"}}`))
	}))
	defer upstream.Close()

	h := nanoBananaTestHandler(t, upstream.URL, "nb-secret-key")
	rec := nanoBananaPost(t, h, `{"model":"nb/nanobanana-flash","prompt":"A cute cat wearing a hat"}`)

	if rec.Code != http.StatusBadGateway {
		t.Fatalf("expected 502, got %d: %s", rec.Code, rec.Body.String())
	}
	if !strings.Contains(rec.Body.String(), "content policy violation") {
		t.Errorf("expected vendor error message, got %s", rec.Body.String())
	}
}
