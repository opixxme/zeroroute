// 9RouterX — source port and modifications by https://github.com/yanstd888/ — https://t.me/aiclub_id
// ZRouterX — fork of 9RouterX by yanstd888 (https://github.com/yanstd888/9routerx), maintained by zaiyin (https://github.com/zaiyin/zrouterx)
package media

import (
	"bytes"
	"context"
	json "encoding/json/v2"
	"errors"
	"fmt"
	"io"
	"net"
	"net/http"
	"net/url"
	"strings"
	"syscall"
	"time"

	"zrouterx/proxy/internal/constants"
	"zrouterx/proxy/internal/handlers/chat"
	"zrouterx/proxy/internal/handlerutil"
	"zrouterx/proxy/internal/log"
	"zrouterx/proxy/internal/providers"
)

// Ollama-local TTS (MIBP port of open-sse/handlers/ttsProviders/ollamaLocal.js):
// the Phonon family on a local Ollama server. Ollama's /v1/audio/speech only
// produces wav or pcm, so every other requested format is normalised to wav;
// a raw pcm answer is returned as audio/pcm and the dashboard wraps it in a
// WAV header for preview (pcmToWavBlob in TtsExampleCard).
const (
	ollamaLocalDefaultTTSURL = "http://localhost:11434/v1/audio/speech"
	ollamaLocalTTSTimeout    = 30 * time.Second
	ollamaLocalTTSErrLimit   = 4 << 10
)

// handleOllamaLocalTTS serves /v1/audio/speech for ollama-local models
// (phonon, phonon:<tag>). With no connection it dials the registry default
// host directly — the server is local by design, so a connection row is an
// override (a remote host), not a requirement.
func (h *MediaHandler) handleOllamaLocalTTS(w http.ResponseWriter, r *http.Request, body []byte, modelInfo *chat.ModelInfo, input, voice, respFmt string) {
	conn, connData, cerr := h.ChatH.GetBestConnectionWithContext(r.Context(), modelInfo.Provider, modelInfo.ConnectionID, nil, modelInfo.Model)
	if cerr != nil || conn == nil {
		// No connection at all: the keyless path against the default host,
		// through the provider's proxy pool when one is assigned (same as
		// the other no-key lanes).
		conn, connData = nil, &chat.ConnectionData{ProxyPoolID: h.ChatH.ResolveProviderProxyPoolID(modelInfo.Provider)}
	}
	cfg, cfgErr := h.ChatH.GetProviderConfig("ollama-local", connData)
	if cfgErr != nil || cfg == nil {
		handlerutil.WriteJSONError(w, http.StatusBadGateway, "ollama-local provider config unavailable")
		return
	}
	speechURL := ollamaLocalTTSURL(connData, cfg)

	modelID, voiceID := ollamaLocalSplitModelVoice(modelInfo.Model, voice)

	// Ollama only speaks wav and pcm: everything else is normalised to wav
	// (MIBP ollamaLocal.js); pcm is kept for callers that ask for it.
	format := "wav"
	if strings.EqualFold(strings.TrimSpace(respFmt), "pcm") {
		format = "pcm"
	}
	isJSON := respFmt == "json" || r.URL.Query().Get("response_format") == "json"
	if isJSON {
		// The JSON envelope is the dashboard preview path: always wav bytes.
		format = "wav"
	}

	ctx, cancel := context.WithTimeout(r.Context(), ollamaLocalTTSTimeout)
	defer cancel()

	audio, err := h.ollamaLocalSynthesize(ctx, speechURL, modelID, voiceID, format, input, connData, cfg)
	if err != nil {
		handlerutil.WriteJSONError(w, err.Status, err.Message)
		return
	}

	if conn != nil && h.Repo != nil {
		_ = h.Repo.UpdateConnectionLastUsed(conn.ID)
	}
	if format == "pcm" {
		h.writeTTSResponse(w, r, respFmt, audio, "audio/pcm", "pcm")
	} else {
		h.writeTTSResponse(w, r, respFmt, audio, "audio/wav", "wav")
	}
	h.trackTTSUsage(modelInfo.Provider, modelInfo.Model)
}

// ollamaLocalSynthesize posts one synthesis and applies the MIBP fallbacks:
// a 404 on a phonon model re-discovers the installed phonon tag and retries
// once; a 400 naming a missing voice retries once with voice "default".
func (h *MediaHandler) ollamaLocalSynthesize(ctx context.Context, speechURL, modelID, voiceID, format, input string, connData *chat.ConnectionData, cfg *providers.ProviderConfig) ([]byte, *searchUpstreamError) {
	audio, status, errBody, err := h.ollamaLocalTTSAttempt(ctx, speechURL, modelID, voiceID, format, input, connData, cfg)
	if err != nil {
		return nil, err
	}
	if status == http.StatusOK {
		return audio, nil
	}
	if status == http.StatusNotFound && strings.HasPrefix(modelID, "phonon") {
		if tag, derr := h.ollamaLocalDiscoverPhononTag(ctx, speechURL, connData, cfg); derr == nil && tag != "" && tag != modelID {
			log.Warn("media", "ollama-local phonon model not installed, retrying with installed tag", "requested", modelID, "installed", tag)
			audio, status, errBody, err = h.ollamaLocalTTSAttempt(ctx, speechURL, tag, voiceID, format, input, connData, cfg)
			if err != nil {
				return nil, err
			}
			if status == http.StatusOK {
				return audio, nil
			}
		}
		// Fallback chain from the MIBP handler, skipping the model that
		// just 404d: phonon -> phonon:multilingual -> phonon:latest.
		for _, fallback := range []string{"phonon", "phonon:multilingual", "phonon:latest"} {
			if fallback == modelID {
				continue
			}
			audio, status, errBody, err = h.ollamaLocalTTSAttempt(ctx, speechURL, fallback, voiceID, format, input, connData, cfg)
			if err != nil {
				return nil, err
			}
			if status == http.StatusOK {
				return audio, nil
			}
			if status != http.StatusNotFound {
				break
			}
		}
	}
	if status == http.StatusBadRequest && voiceID != "default" {
		lower := strings.ToLower(string(errBody))
		if strings.Contains(lower, "voice") && strings.Contains(lower, "not found") {
			log.Warn("media", "ollama-local voice not found, retrying with default voice", "voice", voiceID)
			audio, status, errBody, err = h.ollamaLocalTTSAttempt(ctx, speechURL, modelID, "default", format, input, connData, cfg)
			if err != nil {
				return nil, err
			}
			if status == http.StatusOK {
				return audio, nil
			}
		}
	}
	msg := strings.TrimSpace(string(errBody))
	if msg == "" {
		msg = http.StatusText(status)
	}
	if status >= 400 && status < 500 {
		return nil, searchError(status, fmt.Sprintf("Ollama TTS error (status %d): %s", status, msg))
	}
	return nil, &searchUpstreamError{Status: http.StatusBadGateway, Message: fmt.Sprintf("Ollama TTS error (status %d): %s", status, msg), Retryable: true}
}

// ollamaLocalTTSAttempt is one POST to {host}/v1/audio/speech. It returns the
// audio bytes on 200; otherwise the status and the (truncated) error body.
func (h *MediaHandler) ollamaLocalTTSAttempt(ctx context.Context, speechURL, modelID, voiceID, format, input string, connData *chat.ConnectionData, cfg *providers.ProviderConfig) ([]byte, int, []byte, *searchUpstreamError) {
	payload, err := json.Marshal(map[string]any{
		"model":           modelID,
		"input":           input,
		"voice":           voiceID,
		"response_format": format,
	})
	if err != nil {
		return nil, 0, nil, searchError(http.StatusInternalServerError, err.Error())
	}
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, speechURL, bytes.NewReader(payload))
	if err != nil {
		return nil, 0, nil, searchError(http.StatusBadGateway, fmt.Sprintf("create Ollama TTS request: %v", err))
	}
	req.Header.Set(constants.HeaderContentType, constants.ContentTypeJSON)
	req.Header.Set(constants.HeaderAccept, "audio/*")
	if apiKey := chat.ExtractAPIKey(connData); apiKey != "" {
		handlerutil.SetAuthHeader(req, apiKey, cfg.AuthHeader, cfg.AuthScheme)
	}

	client, clientErr := h.ChatH.GetClientForConnection(connData)
	if clientErr != nil {
		return nil, 0, nil, &searchUpstreamError{Message: clientErr.Error()}
	}
	if client == nil {
		client = h.Client
	}
	if client == nil {
		client = http.DefaultClient
	}

	resp, err := client.Do(req)
	if err != nil {
		return nil, 0, nil, ollamaLocalDialError(speechURL, err)
	}
	defer func() { _ = resp.Body.Close() }()
	body, readErr := io.ReadAll(io.LimitReader(resp.Body, 64<<20))
	if readErr != nil {
		return nil, 0, nil, &searchUpstreamError{Status: http.StatusBadGateway, Message: fmt.Sprintf("read Ollama TTS response: %v", readErr), Retryable: true}
	}
	if resp.StatusCode != http.StatusOK {
		if len(body) > ollamaLocalTTSErrLimit {
			body = body[:ollamaLocalTTSErrLimit]
		}
		return nil, resp.StatusCode, body, nil
	}
	return body, http.StatusOK, nil, nil
}

// ollamaLocalDiscoverPhononTag lists the installed models (GET {host}/api/tags)
// and returns the first installed phonon tag, for the 404 fallback.
func (h *MediaHandler) ollamaLocalDiscoverPhononTag(ctx context.Context, speechURL string, connData *chat.ConnectionData, cfg *providers.ProviderConfig) (string, error) {
	host := ollamaLocalHost(speechURL)
	client, clientErr := h.ChatH.GetClientForConnection(connData)
	if clientErr != nil {
		return "", clientErr
	}
	if client == nil {
		client = h.Client
	}
	if client == nil {
		client = http.DefaultClient
	}
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, host+"/api/tags", nil)
	if err != nil {
		return "", err
	}
	req.Header.Set(constants.HeaderAccept, constants.ContentTypeJSON)
	if apiKey := chat.ExtractAPIKey(connData); apiKey != "" {
		handlerutil.SetAuthHeader(req, apiKey, cfg.AuthHeader, cfg.AuthScheme)
	}
	resp, err := client.Do(req)
	if err != nil {
		return "", err
	}
	defer func() { _ = resp.Body.Close() }()
	if resp.StatusCode != http.StatusOK {
		return "", fmt.Errorf("list Ollama models: status %d", resp.StatusCode)
	}
	var out struct {
		Models []struct {
			Name string `json:"name"`
		} `json:"models"`
	}
	if err := json.UnmarshalRead(resp.Body, &out); err != nil {
		return "", err
	}
	for _, m := range out.Models {
		if strings.HasPrefix(m.Name, "phonon") {
			return m.Name, nil
		}
	}
	return "", fmt.Errorf("no phonon model installed")
}

// ollamaLocalDialError turns a dial failure into a 502 that names the Ollama
// host and what to do about it.
func ollamaLocalDialError(speechURL string, err error) *searchUpstreamError {
	host := ollamaLocalHost(speechURL)
	if errors.Is(err, syscall.ECONNREFUSED) || errors.Is(err, syscall.ECONNRESET) {
		return &searchUpstreamError{
			Status:    http.StatusBadGateway,
			Message:   fmt.Sprintf("Cannot connect to Ollama at %s. Please ensure Ollama is running (e.g. 'ollama serve')", host),
			Retryable: true,
		}
	}
	var dnsErr *net.DNSError
	if errors.As(err, &dnsErr) {
		return &searchUpstreamError{
			Status:    http.StatusBadGateway,
			Message:   fmt.Sprintf("Ollama host cannot be resolved at %s — check the ollama-local connection host", host),
			Retryable: true,
		}
	}
	return &searchUpstreamError{Status: http.StatusBadGateway, Message: fmt.Sprintf("Ollama TTS request failed: %v", err), Retryable: true}
}

// ollamaLocalHost returns the scheme://host part of a speech URL for error
// messages (the full /v1/audio/speech path is noise there).
func ollamaLocalHost(speechURL string) string {
	if u, err := url.Parse(speechURL); err == nil && u.Host != "" {
		return u.Scheme + "://" + u.Host
	}
	return speechURL
}

// ollamaLocalTTSURL resolves the /v1/audio/speech endpoint: a connection's
// saved host wins over the registry TTSURL. A saved chat-style host
// (…/v1/chat/completions) or a bare host is normalised to the speech path.
func ollamaLocalTTSURL(connData *chat.ConnectionData, cfg *providers.ProviderConfig) string {
	if connData != nil && strings.TrimSpace(connData.BaseURL) != "" {
		if u := ollamaLocalNormalizeHost(connData.BaseURL); u != "" {
			return u + "/v1/audio/speech"
		}
	}
	if cfg != nil && strings.TrimSpace(cfg.TTSURL) != "" {
		return cfg.TTSURL
	}
	return ollamaLocalDefaultTTSURL
}

// ollamaLocalNormalizeHost strips a saved host down to scheme://host, or ""
// when the value is not an http(s) URL at all.
func ollamaLocalNormalizeHost(raw string) string {
	raw = strings.TrimSpace(raw)
	raw = strings.TrimRight(raw, "/")
	raw = strings.TrimSuffix(raw, "/v1/chat/completions")
	raw = strings.TrimSuffix(raw, "/v1/audio/speech")
	raw = strings.TrimSuffix(raw, "/v1/systemone")
	raw = strings.TrimSuffix(raw, "/v1")
	u, err := url.Parse(raw)
	if err != nil || (u.Scheme != "http" && u.Scheme != "https") || u.Host == "" {
		return ""
	}
	return u.Scheme + "://" + u.Host
}

// ollamaLocalSplitModelVoice splits a resolved model id of the form
// "phonon:<tag>" (or "phonon:<tag>/<voice>") and a voice parameter into the
// Ollama model id and voice, defaulting the voice to "default".
func ollamaLocalSplitModelVoice(model, voice string) (string, string) {
	modelID := strings.TrimSpace(model)
	if i := strings.Index(modelID, "/"); i >= 0 {
		if voice == "" {
			voice = modelID[i+1:]
		}
		modelID = modelID[:i]
	}
	if modelID == "" {
		modelID = "phonon"
	}
	voiceID := strings.TrimSpace(voice)
	if voiceID == "" || voiceID == "alloy" {
		voiceID = "default"
	}
	return modelID, voiceID
}
