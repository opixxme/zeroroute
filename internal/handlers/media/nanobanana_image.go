// 9RouterX — ported & modified by https://github.com/yanstd888/ — https://t.me/aiclub_id
// ZRouterX — fork of 9RouterX by yanstd888 (https://github.com/yanstd888/9routerx), maintained by zaiyin (https://github.com/zaiyin/zrouterx)
package media

import (
	"bytes"
	"context"
	json "encoding/json/v2"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"strings"
	"time"

	"zrouterx/proxy/internal/handlers/chat"
	"zrouterx/proxy/internal/handlerutil"
	"zrouterx/proxy/internal/log"
	"zrouterx/proxy/internal/providers"
	"zrouterx/proxy/internal/proxy"
)

// Native NanoBanana image lane (upstream parity: 9Router
// open-sse/providers/registry/nanobanana.js imageConfig + the nanobanana
// adapter in src/app/api/v1/images/generations).
//
// The vendor serves no OpenAI-compatible /v1/images/generations endpoint:
// image generation is an async submit + poll flow — POST
// /api/v1/nanobanana/generate returns a taskId (HTTP 200 with an inner
// {"code":401,...} when the credential is rejected), then GET
// /api/v1/nanobanana/record-info?taskId=... is polled until successFlag
// turns 1 (done) or 2/3 (failed). The generic OpenAI forward POSTed the
// OpenAI body to .../v1/images/generations and the vendor answered 404
// "No message available", while 9Router answered the vendor's own auth
// error from the generate endpoint.
//
// The wire strings "TEXTTOIAMGE" / "IMAGETOIAMGE" are upstream's own
// spelling in the generate body (module 62796 of the compiled images
// route); they are reproduced byte-exact, not corrected.
const (
	nanoBananaGenerateURL = "https://api.nanobananaapi.ai/api/v1/nanobanana/generate"
	nanoBananaPollURL     = "https://api.nanobananaapi.ai/api/v1/nanobanana/record-info"
	nanoBananaMaxBody     = 1 << 20
)

// Poll values mirror upstream (images route module 29975: interval d.fv,
// deadline d.vv) and are injectable for tests.
var (
	nanoBananaPollInterval = 1500 * time.Millisecond
	nanoBananaPollDeadline = 120 * time.Second
)

// nanoBananaImageSizes mirrors upstream's size mapping (images route module
// 29975, CY): only these five sizes have a ratio, anything else is 1:1.
var nanoBananaImageSizes = map[string]string{
	"1024x1024": "1:1",
	"1024x1792": "9:16",
	"1792x1024": "16:9",
	"1024x1536": "2:3",
	"1536x1024": "3:2",
}

func nanoBananaImageSize(size string) string {
	if v, ok := nanoBananaImageSizes[strings.TrimSpace(size)]; ok {
		return v
	}
	return "1:1"
}

type nanoBananaImageRequest struct {
	Prompt string   `json:"prompt"`
	Model  string   `json:"model"`
	N      int      `json:"n"`
	Size   string   `json:"size"`
	Image  string   `json:"image"`
	Images []string `json:"images"`
}

type nanoBananaGenerateBody struct {
	Prompt      string   `json:"prompt"`
	Type        string   `json:"type"`
	NumImages   int      `json:"numImages"`
	ImageSize   string   `json:"image_size"`
	CallBackURL string   `json:"callBackUrl"`
	ImageURLs   []string `json:"imageUrls,omitempty"`
}

type nanoBananaSubmitResponse struct {
	Code int    `json:"code"`
	Msg  string `json:"msg"`
	Data *struct {
		TaskID string `json:"taskId"`
	} `json:"data"`
}

type nanoBananaPollResponse struct {
	Code int    `json:"code"`
	Msg  string `json:"msg"`
	Data *struct {
		SuccessFlag  int    `json:"successFlag"`
		ErrorMessage string `json:"errorMessage"`
		Response     *struct {
			ResultImageURL string `json:"resultImageUrl"`
			OriginImageURL string `json:"originImageUrl"`
		} `json:"response"`
	} `json:"data"`
}

// nanoBananaEndpoints resolves the generate + poll URLs. A connection-level
// baseUrl override wins (the same precedence the generic forward gives it
// over ImageURL): the override names the API root, so both vendor paths
// are joined under it. Otherwise the registry ImageURL is the generate URL
// and the poll URL is its sibling /record-info.
func nanoBananaEndpoints(providerCfg *providers.ProviderConfig, connData *chat.ConnectionData) (generateURL, pollURL string) {
	if connData != nil && strings.TrimSpace(connData.BaseURL) != "" {
		root := strings.TrimSuffix(strings.TrimRight(strings.TrimSpace(connData.BaseURL), "/"), "/v1/chat/completions")
		root = strings.TrimSuffix(root, "/v1")
		return root + "/api/v1/nanobanana/generate", root + "/api/v1/nanobanana/record-info"
	}
	if providerCfg != nil && strings.TrimSpace(providerCfg.ImageURL) != "" {
		gen := strings.TrimRight(providerCfg.ImageURL, "/")
		if strings.HasSuffix(gen, "/generate") {
			return gen, strings.TrimSuffix(gen, "/generate") + "/record-info"
		}
		return gen, gen + "/record-info"
	}
	return nanoBananaGenerateURL, nanoBananaPollURL
}

func nanoBananaGuardURL(ctx context.Context, raw string) (context.Context, error) {
	u, err := url.Parse(raw)
	allowLocal := proxy.AllowPrivateProviderURLs() || proxy.IsPrivateNetworkingAllowed() || proxy.IsLoopbackAllowed(ctx)
	if err != nil || (!allowLocal && u.Scheme != "https") || proxy.AssertDispatchURLAllowed(raw, allowLocal) != nil {
		return ctx, errors.New("nanobanana endpoint blocked by SSRF guard")
	}
	if allowLocal {
		ctx = proxy.WithAllowLoopback(ctx)
	}
	return ctx, nil
}

func (h *MediaHandler) handleNanoBananaImage(w http.ResponseWriter, r *http.Request, body []byte, modelInfo *chat.ModelInfo) error {
	var req nanoBananaImageRequest
	if err := json.Unmarshal(body, &req); err != nil {
		return errors.New("invalid nanobanana image request")
	}
	if strings.TrimSpace(req.Prompt) == "" {
		handlerutil.WriteJSONError(w, http.StatusBadRequest, "missing required field: prompt")
		return nil
	}
	model := ""
	connID := ""
	if modelInfo != nil {
		model = strings.TrimSpace(modelInfo.Model)
		connID = modelInfo.ConnectionID
	}
	if model == "" {
		model = strings.TrimSpace(req.Model)
	}
	model = strings.TrimPrefix(strings.TrimPrefix(model, "nanobanana/"), "nb/")
	if model == "" {
		model = "nanobanana-flash"
	}

	conn, connData, err := h.ChatH.GetBestConnectionWithContext(r.Context(), "nanobanana", connID, nil, model)
	if err != nil || conn == nil || connData == nil {
		return errors.New("no active connection for nanobanana")
	}
	cfg, err := h.ChatH.GetProviderConfig("nanobanana", connData)
	if err != nil {
		return errors.New("get nanobanana config failed")
	}
	generateURL, pollURL := nanoBananaEndpoints(cfg, connData)
	guardedCtx, err := nanoBananaGuardURL(r.Context(), generateURL)
	if err != nil {
		return err
	}
	client, err := h.ChatH.GetClientForConnection(connData)
	if err != nil {
		return err
	}
	apiKey := chat.ExtractAPIKey(connData)
	if apiKey == "" {
		if cfg.DefaultAPIKey != "" {
			apiKey = cfg.DefaultAPIKey
		} else {
			// Upstream parity: the vendor's buildHeaders sets
			// Authorization only when a key exists and submits anyway,
			// so a keyless connection is forwarded unauthenticated
			// and the vendor's own auth error surfaces.
			log.Warn("media", "no api key, forwarding unauthenticated", "endpoint", "/v1/images/generations", "provider", "nanobanana", "conn", conn.ID[:min(8, len(conn.ID))])
		}
	}

	imageURLs := make([]string, 0, len(req.Images)+1)
	for _, u := range req.Images {
		if strings.TrimSpace(u) != "" {
			imageURLs = append(imageURLs, u)
		}
	}
	if strings.TrimSpace(req.Image) != "" {
		imageURLs = append(imageURLs, req.Image)
	}
	genType := "TEXTTOIAMGE"
	if len(imageURLs) > 0 {
		genType = "IMAGETOIAMGE"
	}
	numImages := req.N
	if numImages <= 0 {
		numImages = 1
	}
	payload, _ := json.Marshal(nanoBananaGenerateBody{
		Prompt:      req.Prompt,
		Type:        genType,
		NumImages:   numImages,
		ImageSize:   nanoBananaImageSize(req.Size),
		CallBackURL: "https://localhost/callback",
		ImageURLs:   imageURLs,
	})
	httpReq, _ := http.NewRequestWithContext(guardedCtx, http.MethodPost, generateURL, bytes.NewReader(payload))
	httpReq.Header.Set("Content-Type", "application/json")
	if apiKey != "" {
		httpReq.Header.Set("Authorization", "Bearer "+apiKey)
	}
	resp, err := client.Do(httpReq)
	if err != nil {
		return fmt.Errorf("nanobanana image request failed: %w", err)
	}
	raw, _ := io.ReadAll(io.LimitReader(resp.Body, nanoBananaMaxBody))
	_ = resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		var errBody struct {
			Msg string `json:"msg"`
		}
		if json.Unmarshal(raw, &errBody) == nil && errBody.Msg != "" {
			return errors.New(errBody.Msg)
		}
		return fmt.Errorf("NanoBanana submit failed: upstream status %d", resp.StatusCode)
	}
	var submitted nanoBananaSubmitResponse
	if err := json.Unmarshal(raw, &submitted); err != nil {
		return errors.New("parse nanobanana submit response failed")
	}
	if submitted.Code != 200 {
		msg := submitted.Msg
		if msg == "" {
			msg = "NanoBanana submit failed"
		}
		return errors.New(msg)
	}
	if submitted.Data == nil || submitted.Data.TaskID == "" {
		return errors.New("NanoBanana: no taskId returned")
	}
	return h.nanoBananaPoll(w, r, client, pollURL, submitted.Data.TaskID, apiKey, req.Prompt)
}

func (h *MediaHandler) nanoBananaPoll(w http.ResponseWriter, r *http.Request, client *http.Client, pollURL, taskID, apiKey, prompt string) error {
	deadline := time.Now().Add(nanoBananaPollDeadline)
	for time.Now().Before(deadline) {
		select {
		case <-time.After(nanoBananaPollInterval):
		case <-r.Context().Done():
			return r.Context().Err()
		}
		statusURL := pollURL + "?taskId=" + url.QueryEscape(taskID)
		guardedCtx, err := nanoBananaGuardURL(r.Context(), statusURL)
		if err != nil {
			return err
		}
		req, _ := http.NewRequestWithContext(guardedCtx, http.MethodGet, statusURL, nil)
		if apiKey != "" {
			req.Header.Set("Authorization", "Bearer "+apiKey)
		}
		resp, err := client.Do(req)
		if err != nil {
			return fmt.Errorf("NanoBanana poll failed: %w", err)
		}
		raw, _ := io.ReadAll(io.LimitReader(resp.Body, nanoBananaMaxBody))
		_ = resp.Body.Close()
		if resp.StatusCode != http.StatusOK {
			return fmt.Errorf("NanoBanana status %d", resp.StatusCode)
		}
		var polled nanoBananaPollResponse
		if err := json.Unmarshal(raw, &polled); err != nil {
			return errors.New("parse NanoBanana poll response failed")
		}
		if polled.Data == nil {
			continue
		}
		switch polled.Data.SuccessFlag {
		case 1:
			resultURL := ""
			if polled.Data.Response != nil {
				resultURL = polled.Data.Response.ResultImageURL
				if resultURL == "" {
					resultURL = polled.Data.Response.OriginImageURL
				}
			}
			// Upstream normalize returns an empty data list when the
			// completed task carries no image URL.
			data := []map[string]string{}
			if resultURL != "" {
				data = []map[string]string{{"url": resultURL, "revised_prompt": prompt}}
			}
			out, _ := json.Marshal(map[string]any{
				"created": time.Now().Unix(),
				"data":    data,
			})
			w.Header().Set("Content-Type", "application/json")
			w.WriteHeader(http.StatusOK)
			_, _ = w.Write(out)
			return nil
		case 2, 3:
			msg := polled.Data.ErrorMessage
			if msg == "" {
				msg = "NanoBanana generation failed"
			}
			return errors.New(msg)
		default:
			continue
		}
	}
	return errors.New("NanoBanana polling timeout")
}
