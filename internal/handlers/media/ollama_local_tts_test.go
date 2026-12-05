// 9RouterX — source port and modifications by https://github.com/yanstd888/ — https://t.me/aiclub_id
// ZRouterX — fork of 9RouterX by yanstd888 (https://github.com/yanstd888/9routerx), maintained by zaiyin (https://github.com/zaiyin/zrouterx)
package media

import (
	"encoding/base64"
	json "encoding/json/v2"
	"net"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync"
	"testing"

	"zrouterx/proxy/internal/db"
	"zrouterx/proxy/internal/handlers/chat"
	"zrouterx/proxy/internal/providers"
)

// ollamaStub is a fake Ollama server: it records speech requests and answers
// them from a scripted queue (status + body per call), plus a scripted
// /api/tags answer for the model-discovery fallback.
type ollamaStub struct {
	server     *httptest.Server
	mu         sync.Mutex
	speechSeen []map[string]any
	speechSeq  []ollamaSpeechAnswer
	tagsSeq    []string
	tagsCalls  int
}

type ollamaSpeechAnswer struct {
	status int
	body   []byte
}

func newOllamaStub(t *testing.T, speechSeq []ollamaSpeechAnswer, tagsSeq []string) *ollamaStub {
	t.Helper()
	stub := &ollamaStub{speechSeq: speechSeq, tagsSeq: tagsSeq}
	stub.server = httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch r.URL.Path {
		case "/v1/audio/speech":
			var payload map[string]any
			_ = json.UnmarshalRead(r.Body, &payload)
			stub.mu.Lock()
			stub.speechSeen = append(stub.speechSeen, payload)
			idx := len(stub.speechSeen) - 1
			stub.mu.Unlock()
			ans := ollamaSpeechAnswer{status: http.StatusOK, body: []byte("fake-wav-bytes")}
			if idx < len(stub.speechSeq) {
				ans = stub.speechSeq[idx]
			}
			w.WriteHeader(ans.status)
			_, _ = w.Write(ans.body)
		case "/api/tags":
			stub.mu.Lock()
			stub.tagsCalls++
			stub.mu.Unlock()
			models := make([]map[string]any, 0, len(stub.tagsSeq))
			for _, name := range stub.tagsSeq {
				models = append(models, map[string]any{"name": name})
			}
			raw, _ := json.Marshal(map[string]any{"models": models})
			w.Header().Set("Content-Type", "application/json")
			_, _ = w.Write(raw)
		default:
			w.WriteHeader(http.StatusNotFound)
		}
	}))
	t.Cleanup(stub.server.Close)
	return stub
}

// newOllamaLocalHandler builds a media handler whose Ollama calls land on stub.
// With withConn a connection carrying the stub host is stored; without one the
// keyless path (registry default host) is used.
func newOllamaLocalHandler(t *testing.T, stub *ollamaStub, withConn bool) *MediaHandler {
	t.Helper()
	return newOllamaLocalHandlerHost(t, stub.server.URL, withConn)
}

// newOllamaLocalHandlerHost is newOllamaLocalHandler with an explicit host, so
// a test can point the stored connection at a dead address.
func newOllamaLocalHandlerHost(t *testing.T, host string, withConn bool) *MediaHandler {
	t.Helper()
	database, cleanup := setupMultimodalTestDB(t)
	t.Cleanup(cleanup)
	repo := db.NewRepo(database)
	if withConn {
		data, _ := json.Marshal(map[string]any{"baseUrl": host})
		if _, err := database.Exec(`INSERT INTO providerConnections (id, provider, authType, name, priority, isActive, data, createdAt, updatedAt) VALUES
			('conn-ollama-local-1', 'ollama-local', 'apikey', 'Ollama Local', 1, 1, ?, '2026-11-27T00:00:00Z', '2026-11-27T00:00:00Z')`, string(data)); err != nil {
			t.Fatalf("seed connection: %v", err)
		}
	}
	chatH := chat.NewChatHandler(repo, nil)
	return NewMediaHandler(repo, nil, chatH)
}

func runOllamaLocalTTS(t *testing.T, h *MediaHandler, model, voice, respFmt string) *httptest.ResponseRecorder {
	t.Helper()
	body := `{"model":"` + model + `","input":"Hello world","voice":"` + voice + `","response_format":"` + respFmt + `"}`
	req := httptest.NewRequest(http.MethodPost, "/v1/audio/speech", strings.NewReader(body))
	req.Header.Set("Content-Type", "application/json")
	rec := httptest.NewRecorder()
	h.handleOllamaLocalTTS(rec, req, []byte(body), &chat.ModelInfo{Provider: "ollama-local", Model: strings.TrimPrefix(model, "ollama-local/")}, "Hello world", voice, respFmt)
	return rec
}

func TestOllamaLocalSplitModelVoice(t *testing.T) {
	tests := []struct {
		model, voice string
		wantModel    string
		wantVoice    string
	}{
		{"phonon", "", "phonon", "default"},
		{"phonon:multilingual", "alice", "phonon:multilingual", "alice"},
		{"phonon:en", "alloy", "phonon:en", "default"},
		{"phonon/zira", "", "phonon", "zira"},
		{"phonon:fr/zira", "bob", "phonon:fr", "bob"},
		{"", "", "phonon", "default"},
	}
	for _, tt := range tests {
		gotModel, gotVoice := ollamaLocalSplitModelVoice(tt.model, tt.voice)
		if gotModel != tt.wantModel || gotVoice != tt.wantVoice {
			t.Errorf("ollamaLocalSplitModelVoice(%q, %q) = (%q, %q), want (%q, %q)", tt.model, tt.voice, gotModel, gotVoice, tt.wantModel, tt.wantVoice)
		}
	}
}

func TestOllamaLocalNormalizeHost(t *testing.T) {
	tests := []struct {
		in   string
		want string
	}{
		{"http://192.168.1.10:11434", "http://192.168.1.10:11434"},
		{"http://192.168.1.10:11434/", "http://192.168.1.10:11434"},
		{"http://192.168.1.10:11434/v1/chat/completions", "http://192.168.1.10:11434"},
		{"http://192.168.1.10:11434/v1/audio/speech", "http://192.168.1.10:11434"},
		{"http://192.168.1.10:11434/v1/systemone", "http://192.168.1.10:11434"},
		{"", ""},
		{"not-a-url", ""},
	}
	for _, tt := range tests {
		if got := ollamaLocalNormalizeHost(tt.in); got != tt.want {
			t.Errorf("ollamaLocalNormalizeHost(%q) = %q, want %q", tt.in, got, tt.want)
		}
	}
}

func TestOllamaLocalTTSURL_Precedence(t *testing.T) {
	cfg := providers.KnownProviders["ollama-local"]
	if cfg.TTSURL != ollamaLocalDefaultTTSURL {
		t.Errorf("registry TTSURL = %q, want %q", cfg.TTSURL, ollamaLocalDefaultTTSURL)
	}
	// No connection: the registry TTSURL.
	if got := ollamaLocalTTSURL(nil, &cfg); got != ollamaLocalDefaultTTSURL {
		t.Errorf("ollamaLocalTTSURL(nil) = %q", got)
	}
	// A connection host (chat-style or bare) wins over the registry TTSURL.
	for _, base := range []string{"http://10.0.0.2:11434/v1/chat/completions", "http://10.0.0.2:11434"} {
		got := ollamaLocalTTSURL(&chat.ConnectionData{BaseURL: base}, &cfg)
		if got != "http://10.0.0.2:11434/v1/audio/speech" {
			t.Errorf("ollamaLocalTTSURL(%q) = %q", base, got)
		}
	}
	// Nil config falls back to the default.
	if got := ollamaLocalTTSURL(nil, nil); got != ollamaLocalDefaultTTSURL {
		t.Errorf("ollamaLocalTTSURL(nil, nil) = %q", got)
	}
}

// Formats other than pcm are normalised to wav; the request carries the
// normalised format and the default voice.
func TestOllamaLocalTTS_HappyPathNormalizesToWav(t *testing.T) {
	stub := newOllamaStub(t, nil, nil)
	h := newOllamaLocalHandler(t, stub, true)
	rec := runOllamaLocalTTS(t, h, "ollama-local/phonon:en", "", "mp3")
	if rec.Code != http.StatusOK {
		t.Fatalf("status %d: %s", rec.Code, rec.Body.String())
	}
	if ct := rec.Header().Get("Content-Type"); ct != "audio/wav" {
		t.Errorf("Content-Type = %q, want audio/wav", ct)
	}
	if rec.Body.String() != "fake-wav-bytes" {
		t.Errorf("body = %q", rec.Body.String())
	}
	if len(stub.speechSeen) != 1 {
		t.Fatalf("upstream calls = %d, want 1", len(stub.speechSeen))
	}
	seen := stub.speechSeen[0]
	if seen["model"] != "phonon:en" || seen["input"] != "Hello world" || seen["voice"] != "default" || seen["response_format"] != "wav" {
		t.Errorf("upstream payload = %v, want model phonon:en, voice default, response_format wav", seen)
	}
}

func TestOllamaLocalTTS_PcmPassthrough(t *testing.T) {
	stub := newOllamaStub(t, nil, nil)
	h := newOllamaLocalHandler(t, stub, true)
	rec := runOllamaLocalTTS(t, h, "ollama-local/phonon", "zira", "pcm")
	if rec.Code != http.StatusOK {
		t.Fatalf("status %d: %s", rec.Code, rec.Body.String())
	}
	if ct := rec.Header().Get("Content-Type"); ct != "audio/pcm" {
		t.Errorf("Content-Type = %q, want audio/pcm", ct)
	}
	if seen := stub.speechSeen[0]; seen["response_format"] != "pcm" || seen["voice"] != "zira" {
		t.Errorf("upstream payload = %v, want pcm with voice zira", seen)
	}
}

// response_format=json always asks Ollama for wav and answers the dashboard's
// {"format","audio"} envelope.
func TestOllamaLocalTTS_JsonEnvelope(t *testing.T) {
	stub := newOllamaStub(t, nil, nil)
	h := newOllamaLocalHandler(t, stub, true)
	rec := runOllamaLocalTTS(t, h, "ollama-local/phonon", "", "json")
	if rec.Code != http.StatusOK {
		t.Fatalf("status %d: %s", rec.Code, rec.Body.String())
	}
	if ct := rec.Header().Get("Content-Type"); ct != "application/json" {
		t.Errorf("Content-Type = %q, want application/json", ct)
	}
	var res map[string]any
	if err := json.Unmarshal(rec.Body.Bytes(), &res); err != nil {
		t.Fatalf("decode: %v", err)
	}
	audio, _ := base64.StdEncoding.DecodeString(res["audio"].(string))
	if res["format"] != "wav" || string(audio) != "fake-wav-bytes" {
		t.Errorf("response = %v", res)
	}
	if seen := stub.speechSeen[0]; seen["response_format"] != "wav" {
		t.Errorf("upstream payload = %v, want wav for the json envelope", seen)
	}
}

// A 404 on a phonon tag discovers the installed tag via /api/tags and
// retries once with it.
func TestOllamaLocalTTS_Model404DiscoversInstalledTag(t *testing.T) {
	stub := newOllamaStub(t, []ollamaSpeechAnswer{
		{status: http.StatusNotFound, body: []byte(`{"error":"model 'phonon:fr' not found"}`)},
		{status: http.StatusOK, body: []byte("fake-wav-bytes")},
	}, []string{"llama3.2", "phonon:multilingual"})
	h := newOllamaLocalHandler(t, stub, true)
	rec := runOllamaLocalTTS(t, h, "ollama-local/phonon:fr", "", "wav")
	if rec.Code != http.StatusOK {
		t.Fatalf("status %d: %s", rec.Code, rec.Body.String())
	}
	if len(stub.speechSeen) != 2 {
		t.Fatalf("upstream calls = %d, want 2", len(stub.speechSeen))
	}
	if stub.speechSeen[0]["model"] != "phonon:fr" || stub.speechSeen[1]["model"] != "phonon:multilingual" {
		t.Errorf("models tried = %v, want phonon:fr then phonon:multilingual", stub.speechSeen)
	}
	if stub.tagsCalls != 1 {
		t.Errorf("tags calls = %d, want 1", stub.tagsCalls)
	}
}

// A 400 naming a missing voice retries once with voice "default".
func TestOllamaLocalTTS_VoiceNotFoundRetriesDefault(t *testing.T) {
	stub := newOllamaStub(t, []ollamaSpeechAnswer{
		{status: http.StatusBadRequest, body: []byte(`{"error":"voice 'alice' not found"}`)},
		{status: http.StatusOK, body: []byte("fake-wav-bytes")},
	}, nil)
	h := newOllamaLocalHandler(t, stub, true)
	rec := runOllamaLocalTTS(t, h, "ollama-local/phonon", "alice", "wav")
	if rec.Code != http.StatusOK {
		t.Fatalf("status %d: %s", rec.Code, rec.Body.String())
	}
	if len(stub.speechSeen) != 2 {
		t.Fatalf("upstream calls = %d, want 2", len(stub.speechSeen))
	}
	if stub.speechSeen[0]["voice"] != "alice" || stub.speechSeen[1]["voice"] != "default" {
		t.Errorf("voices tried = %v, want alice then default", stub.speechSeen)
	}
}

// A dead Ollama answers 502 naming the host and how to fix it.
func TestOllamaLocalTTS_ConnectionRefused(t *testing.T) {
	ln, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatalf("listen: %v", err)
	}
	dead := "http://" + ln.Addr().String()
	_ = ln.Close()
	h := newOllamaLocalHandlerHost(t, dead, true)
	rec := runOllamaLocalTTS(t, h, "ollama-local/phonon", "", "wav")
	if rec.Code != http.StatusBadGateway {
		t.Fatalf("status %d: %s, want 502", rec.Code, rec.Body.String())
	}
	if !strings.Contains(rec.Body.String(), "Cannot connect to Ollama at "+dead) || !strings.Contains(rec.Body.String(), "ollama serve") {
		t.Errorf("body = %s, want the host and the 'ollama serve' hint", rec.Body.String())
	}
}

// forwardTTSRequest routes ollama-local/phonon to the dedicated handler.
func TestForwardTTSRequest_OllamaLocal(t *testing.T) {
	stub := newOllamaStub(t, nil, nil)
	h := newOllamaLocalHandler(t, stub, true)
	body := `{"model":"ollama-local/phonon:en","input":"Hi","voice":"","response_format":"mp3"}`
	req := httptest.NewRequest(http.MethodPost, "/v1/audio/speech", strings.NewReader(body))
	req.Header.Set("Content-Type", "application/json")
	rec := httptest.NewRecorder()
	h.forwardTTSRequest(rec, req, []byte(body))
	if rec.Code != http.StatusOK {
		t.Fatalf("status %d: %s", rec.Code, rec.Body.String())
	}
	if len(stub.speechSeen) != 1 || stub.speechSeen[0]["model"] != "phonon:en" {
		t.Fatalf("upstream = %v, want one call for phonon:en", stub.speechSeen)
	}
}
