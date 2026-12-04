package media

import (
	"encoding/base64"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"regexp"
	"strings"
	"time"
)

// maxCloudflareImageBytes bounds a single Cloudflare image response held in
// memory while it is normalized into the OpenAI shape. Workers AI images are
// a few hundred KB; 32 MiB leaves ample headroom without letting one response
// grow without bound on a small box. A var (not const) so tests can lower it.
var maxCloudflareImageBytes = 32 << 20

// openAIImageData is one entry of the OpenAI images response shape.
type openAIImageData struct {
	B64JSON string `json:"b64_json,omitempty"`
	URL     string `json:"url,omitempty"`
}

// openAIImageResponse is the OpenAI images response shape the gateway returns
// for image generations.
type openAIImageResponse struct {
	Created int64             `json:"created"`
	Data    []openAIImageData `json:"data"`
}

// cloudflareDataURI matches the data-URI prefix 9Router strips before treating
// the payload as base64: data:image/<type>;base64,
var cloudflareDataURI = regexp.MustCompile(`(?i)^data:image/[^;]+;base64,`)

// normalizeCloudflareImageResponse converts a successful Cloudflare Workers AI
// image response into the OpenAI images shape {created, data:[{b64_json|url}]},
// mirroring 9Router's cloudflare-ai parseResponse/normalize:
//   - Content-Type image/* → base64-encode the raw bytes (phoenix-1.0 returns
//     a raw JPEG stream; the model docs say "The binding returns a
//     ReadableStream with the output").
//   - JSON → extract result.image (or data[0].b64_json/url); a body that is
//     already in the OpenAI shape passes through untouched.
//
// The response body is fully consumed. Callers must only pass 2xx responses:
// error bodies pass through verbatim upstream of this function, and a body
// that cannot be normalized is an error, not a silent passthrough.
func normalizeCloudflareImageResponse(resp *http.Response) ([]byte, error) {
	body, err := io.ReadAll(io.LimitReader(resp.Body, int64(maxCloudflareImageBytes)+1))
	if err != nil {
		return nil, fmt.Errorf("read cloudflare image response: %w", err)
	}
	if len(body) > maxCloudflareImageBytes {
		return nil, fmt.Errorf("cloudflare image response exceeds %d bytes", maxCloudflareImageBytes)
	}
	if strings.HasPrefix(strings.ToLower(resp.Header.Get("Content-Type")), "image/") {
		return marshalOpenAIImageResponse([]openAIImageData{{B64JSON: base64.StdEncoding.EncodeToString(body)}})
	}
	return normalizeCloudflareImageJSON(body)
}

// normalizeCloudflareImageJSON converts a JSON Cloudflare image response into
// the OpenAI images shape, mirroring 9Router's cloudflare-ai normalize. A
// JSON body carrying no image yields {created, data: []}, exactly like
// upstream — it is a successful response with no picture, not a gateway error.
func normalizeCloudflareImageJSON(body []byte) ([]byte, error) {
	var raw any
	if err := json.Unmarshal(body, &raw); err != nil {
		return nil, fmt.Errorf("cloudflare image response is not valid JSON: %w", err)
	}
	if m, ok := raw.(map[string]any); ok {
		if created, ok := m["created"].(float64); ok && created != 0 {
			if _, ok := m["data"].([]any); ok {
				// Already in the OpenAI shape: pass through untouched.
				return body, nil
			}
		}
	}
	if item, found := extractCloudflareImageItem(raw); found {
		return marshalOpenAIImageResponse([]openAIImageData{item})
	}
	return marshalOpenAIImageResponse(nil)
}

// extractCloudflareImageItem mirrors 9Router's cloudflare-ai normalize: it
// walks result/responses nesting and returns the single image item
// ({b64_json} or {url}), or false when the payload carries no image.
func extractCloudflareImageItem(v any) (openAIImageData, bool) {
	if s, ok := v.(string); ok && s != "" {
		return cloudflareImageStringToItem(s), true
	}
	m, ok := v.(map[string]any)
	if !ok {
		return openAIImageData{}, false
	}
	// The result wrapper replaces the payload: {"result": {"image": ...}} is
	// the Workers AI JSON shape (lucid-origin, flux-1-schnell).
	if result, ok := m["result"]; ok {
		return extractCloudflareImageItem(result)
	}
	// Nested responses[]: the first entry whose success is not false wins.
	if resps, ok := m["responses"].([]any); ok {
		for _, r := range resps {
			rm, ok := r.(map[string]any)
			if !ok {
				continue
			}
			if success, ok := rm["success"].(bool); ok && !success {
				continue
			}
			if result, ok := rm["result"]; ok {
				return extractCloudflareImageItem(result)
			}
		}
	}
	if s, ok := m["image"].(string); ok && s != "" {
		return cloudflareImageStringToItem(s), true
	}
	if data, ok := m["data"].([]any); ok && len(data) > 0 {
		if d, ok := data[0].(map[string]any); ok {
			if s, ok := d["b64_json"].(string); ok && s != "" {
				return openAIImageData{B64JSON: s}, true
			}
			if s, ok := d["url"].(string); ok && s != "" {
				return openAIImageData{URL: s}, true
			}
		}
	}
	return openAIImageData{}, false
}

// cloudflareImageStringToItem converts one image string into an OpenAI image
// item: a data URI loses its prefix and becomes b64_json, an http(s) URL stays
// a url, and anything else is treated as raw base64.
func cloudflareImageStringToItem(s string) openAIImageData {
	if loc := cloudflareDataURI.FindStringIndex(s); loc != nil {
		return openAIImageData{B64JSON: s[loc[1]:]}
	}
	lowered := strings.ToLower(s)
	if strings.HasPrefix(lowered, "http://") || strings.HasPrefix(lowered, "https://") {
		return openAIImageData{URL: s}
	}
	return openAIImageData{B64JSON: s}
}

func marshalOpenAIImageResponse(items []openAIImageData) ([]byte, error) {
	if items == nil {
		items = []openAIImageData{}
	}
	return json.Marshal(openAIImageResponse{Created: time.Now().Unix(), Data: items})
}
