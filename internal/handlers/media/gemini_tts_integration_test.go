package media

import (
	"bytes"
	"encoding/base64"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"zrouterx/proxy/internal/db"
)

func TestGeminiTTSNativeEndpoint(t *testing.T) {
	for _, tc := range []struct{ name, model, voice, format, wantVoice string }{
		{"suffix", "gemini/gemini-3.1-flash-tts-preview/Zephyr", "", "", "Zephyr"},
		{"default", "gemini/gemini-3.1-flash-tts-preview", "", "", "Kore"},
		{"explicit-json", "gemini/gemini-2.5-flash-preview-tts/Zephyr", "Aoede", "json", "Aoede"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			calls := 0
			upstream := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
				calls++
				if strings.Contains(r.URL.Path, "audio/speech") || !strings.HasSuffix(r.URL.Path, ":generateContent") || strings.Contains(r.URL.Path, "/Zephyr") {
					t.Errorf("wrong native path: %s", r.URL.Path)
				}
				if r.Header.Get("x-goog-api-key") != "test-gemini-key" {
					t.Error("missing provider credentials")
				}
				var payload map[string]any
				if err := json.NewDecoder(r.Body).Decode(&payload); err != nil {
					t.Error(err)
				}
				config, _ := payload["generationConfig"].(map[string]any)
				speech, _ := config["speechConfig"].(map[string]any)
				vc, _ := speech["voiceConfig"].(map[string]any)
				pv, _ := vc["prebuiltVoiceConfig"].(map[string]any)
				if pv["voiceName"] != tc.wantVoice {
					t.Errorf("voice=%v", pv)
				}
				w.Header().Set("Content-Type", "application/json")
				_, _ = w.Write([]byte(geminiTTSFixture))
			}))
			defer upstream.Close()
			database, cleanup := setupMultimodalTestDB(t)
			defer cleanup()
			data, _ := json.Marshal(map[string]any{"apiKey": "test-gemini-key", "baseUrl": upstream.URL + "/v1beta/openai/chat/completions"})
			_, err := database.Exec(`INSERT INTO providerConnections (id,provider,authType,name,priority,isActive,data,createdAt,updatedAt) VALUES ('gemini-test','gemini','apikey','Gemini',1,1,?,'2026-01-01T00:00:00Z','2026-01-01T00:00:00Z')`, string(data))
			if err != nil {
				t.Fatal(err)
			}
			h := newTestMediaHandler(db.NewRepo(database))
			body, _ := json.Marshal(map[string]string{"model": tc.model, "input": "Hello", "voice": tc.voice, "response_format": tc.format})
			rec := httptest.NewRecorder()
			h.HandleAudioSpeech(rec, httptest.NewRequest("POST", "/v1/audio/speech", bytes.NewReader(body)))
			if rec.Code != 200 {
				t.Fatalf("status=%d body=%s", rec.Code, rec.Body.String())
			}
			audio := rec.Body.Bytes()
			if tc.format == "json" {
				var response struct {
					Audio  string `json:"audio"`
					Format string `json:"format"`
				}
				if err := json.Unmarshal(audio, &response); err != nil {
					t.Fatal(err)
				}
				if response.Format != "wav" {
					t.Errorf("format=%s", response.Format)
				}
				audio, err = base64.StdEncoding.DecodeString(response.Audio)
				if err != nil {
					t.Fatal(err)
				}
			} else if rec.Header().Get("Content-Type") != "audio/wav" {
				t.Errorf("content-type=%s", rec.Header().Get("Content-Type"))
			}
			if len(audio) != 48 || string(audio[:4]) != "RIFF" {
				t.Fatalf("invalid wav length=%d", len(audio))
			}
			if calls != 1 {
				t.Errorf("calls=%d", calls)
			}
		})
	}
}
