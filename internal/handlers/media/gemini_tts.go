package media

import (
	"bytes"
	"encoding/base64"
	"encoding/binary"
	"encoding/json"
	"fmt"
	"io"
	"mime"
	"net/http"
	"net/url"
	"strconv"
	"strings"

	"zrouterx/proxy/internal/handlers/chat"
	"zrouterx/proxy/internal/handlerutil"
	"zrouterx/proxy/internal/providers"
)

func splitGeminiTTSVoice(model string) (string, string) {
	if i := strings.LastIndex(model, "/"); i >= 0 {
		return model[:i], model[i+1:]
	}
	return model, ""
}

func buildGeminiTTSRequest(model, input, voice string) map[string]any {
	if voice == "" || voice == "alloy" || voice == "default" {
		voice = "Kore"
	}
	return map[string]any{
		"contents": []any{map[string]any{"parts": []any{map[string]string{"text": input}}}},
		"generationConfig": map[string]any{
			"responseModalities": []string{"AUDIO"},
			"speechConfig":       map[string]any{"voiceConfig": map[string]any{"prebuiltVoiceConfig": map[string]string{"voiceName": voice}}},
		},
	}
}

func parseGeminiTTSAudio(body []byte) ([]byte, int, error) {
	var parsed struct {
		Candidates []struct {
			Content struct {
				Parts []struct {
					InlineData *struct {
						MimeType string `json:"mimeType"`
						Data     string `json:"data"`
					} `json:"inlineData"`
				} `json:"parts"`
			} `json:"content"`
		} `json:"candidates"`
	}
	if err := json.Unmarshal(body, &parsed); err != nil {
		return nil, 0, err
	}
	var audio []byte
	rate := 24000
	for _, candidate := range parsed.Candidates {
		for _, part := range candidate.Content.Parts {
			d := part.InlineData
			if d == nil || !strings.HasPrefix(strings.ToLower(d.MimeType), "audio/") || d.Data == "" {
				continue
			}
			raw, err := base64.StdEncoding.DecodeString(d.Data)
			if err != nil {
				return nil, 0, fmt.Errorf("decode gemini audio: %w", err)
			}
			_, params, _ := mime.ParseMediaType(d.MimeType)
			if s := params["rate"]; s != "" {
				n, err := strconv.Atoi(s)
				if err != nil || n <= 0 || n > 384000 {
					return nil, 0, fmt.Errorf("invalid gemini audio sample rate")
				}
				rate = n
			}
			audio = append(audio, raw...)
		}
		if len(audio) > 0 {
			break
		}
	}
	if len(audio) == 0 {
		return nil, 0, fmt.Errorf("gemini returned no audio")
	}
	return audio, rate, nil
}

func pcmToWAV(pcm []byte, rate int) []byte {
	if len(pcm) >= 12 && string(pcm[:4]) == "RIFF" && string(pcm[8:12]) == "WAVE" {
		return pcm
	}
	wav := make([]byte, 44+len(pcm))
	copy(wav, "RIFF")
	binary.LittleEndian.PutUint32(wav[4:], uint32(36+len(pcm)))
	copy(wav[8:], "WAVEfmt ")
	binary.LittleEndian.PutUint32(wav[16:], 16)
	binary.LittleEndian.PutUint16(wav[20:], 1)
	binary.LittleEndian.PutUint16(wav[22:], 1)
	binary.LittleEndian.PutUint32(wav[24:], uint32(rate))
	binary.LittleEndian.PutUint32(wav[28:], uint32(rate*2))
	binary.LittleEndian.PutUint16(wav[32:], 2)
	binary.LittleEndian.PutUint16(wav[34:], 16)
	copy(wav[36:], "data")
	binary.LittleEndian.PutUint32(wav[40:], uint32(len(pcm)))
	copy(wav[44:], pcm)
	return wav
}

// forwardGeminiTTS uses the same credentials, egress client, and model locks
// as other provider routes, but translates speech into native generateContent.
func (h *MediaHandler) forwardGeminiTTS(w http.ResponseWriter, r *http.Request, info *chat.ModelInfo, input, voice, format string) {
	model, suffix := splitGeminiTTSVoice(info.Model)
	if voice == "" || voice == "alloy" || voice == "default" {
		voice = suffix
	}
	pinned := r.Header.Get("x-connection-id")
	if pinned == "" {
		pinned = r.Header.Get("x-provider-connection-id")
	}
	if pinned == "" {
		pinned = info.ConnectionID
	}
	payload, err := json.Marshal(buildGeminiTTSRequest(model, input, voice))
	if err != nil {
		handlerutil.WriteJSONError(w, 500, "build gemini tts request")
		return
	}
	excluded := []string{}
	lastStatus, lastMessage := http.StatusNotFound, "no active connections for provider: gemini"
	for {
		conn, data, err := h.ChatH.GetBestConnectionWithContext(r.Context(), "gemini", pinned, excluded, model)
		if err != nil || data == nil || conn == nil {
			handlerutil.WriteJSONError(w, lastStatus, lastMessage)
			return
		}
		excluded = append(excluded, conn.ID)
		cfg, err := h.ChatH.GetProviderConfig("gemini", data)
		if err != nil {
			handlerutil.WriteJSONError(w, 502, "get gemini provider configuration")
			return
		}
		base := strings.TrimRight(strings.TrimSpace(data.BaseURL), "/")
		if base == "" {
			base = strings.TrimRight(cfg.BaseURL, "/")
		}
		if base == "" {
			base = "https://generativelanguage.googleapis.com/v1beta"
		}
		base = strings.TrimSuffix(strings.TrimSuffix(base, "/chat/completions"), "/openai")
		if base == "https://generativelanguage.googleapis.com" {
			base += "/v1beta"
		}
		target := base + "/models/" + url.PathEscape(model) + ":generateContent"
		upstream, err := http.NewRequestWithContext(r.Context(), http.MethodPost, target, bytes.NewReader(payload))
		if err != nil {
			handlerutil.WriteJSONError(w, 502, "create gemini tts request")
			return
		}
		upstream.Header.Set("Content-Type", "application/json")
		upstream.Header.Set("x-goog-api-key", chat.ExtractAPIKey(data))
		client, err := h.ChatH.GetClientForConnection(data)
		if err != nil {
			handlerutil.WriteJSONError(w, 502, err.Error())
			return
		}
		resp, err := client.Do(upstream)
		if err != nil {
			handlerutil.WriteJSONError(w, 502, "gemini tts request failed: "+err.Error())
			return
		}
		raw, readErr := io.ReadAll(io.LimitReader(resp.Body, (64<<20)+1))
		resp.Body.Close()
		if readErr != nil || len(raw) > 64<<20 {
			handlerutil.WriteJSONError(w, 502, "failed to read gemini audio response")
			return
		}
		if resp.StatusCode != http.StatusOK {
			lastStatus = resp.StatusCode
			var failure struct {
				Error struct {
					Message string `json:"message"`
				} `json:"error"`
			}
			_ = json.Unmarshal(raw, &failure)
			lastMessage = failure.Error.Message
			if lastMessage == "" {
				lastMessage = "gemini tts upstream returned " + strconv.Itoa(lastStatus)
			}
			if len(lastMessage) > 1000 {
				lastMessage = lastMessage[:1000]
			}
			classification := providers.ClassifyError(lastStatus, lastMessage, 0)
			if !classification.ShouldFallback || pinned != "" {
				handlerutil.WriteJSONError(w, lastStatus, lastMessage)
				return
			}
			if h.Repo != nil && !handlerutil.IsProbeContext(r.Context()) {
				_ = h.Repo.LockConnectionModel(conn.ID, model, max(classification.CooldownMs/1000, 1), classification.NewBackoffLevel)
			}
			continue
		}
		audio, rate, err := parseGeminiTTSAudio(raw)
		if err != nil {
			handlerutil.WriteJSONError(w, 502, err.Error())
			return
		}
		if h.Repo != nil {
			_ = h.Repo.UpdateConnectionLastUsed(conn.ID)
			if !handlerutil.IsProbeContext(r.Context()) {
				_ = h.Repo.UnlockConnectionModel(conn.ID, model)
			}
		}
		h.writeTTSResponse(w, r, format, pcmToWAV(audio, rate), "audio/wav", "wav")
		h.trackTTSUsage("gemini", model)
		return
	}
}
