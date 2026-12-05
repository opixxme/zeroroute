// 9RouterX — source port and modifications by https://github.com/yanstd888/ — https://t.me/aiclub_id
// ZRouterX — fork of 9RouterX by yanstd888 (https://github.com/yanstd888/9routerx), maintained by zaiyin (https://github.com/zaiyin/zrouterx)
package media

import (
	"encoding/json/jsontext"
	json "encoding/json/v2"
	"strings"
)

// Reference images for image generation — port of the MIBP fork's
// "Image & MITM" (v0.5.109) reference-image support. A request may carry
// reference images as `reference_images` / `reference_image` (MIBP names) or
// the pre-existing `images` / `image` fields; each entry is a data URI, a
// raw base64 string, or an object shaped like an OpenAI image part
// ({image_url: {url}}, {url}, {data}, {b64_json}). At most
// MaxReferenceImages are used; anything beyond that is ignored.

// MaxReferenceImages caps the reference images forwarded to the upstream
// (MIBP accepts up to 10).
const MaxReferenceImages = 10

// extractImageInputValue pulls the image payload out of one JSON value:
// a bare string passes through; an object yields image_url.url, url, data,
// or b64_json, in that order. Anything else yields "".
func extractImageInputValue(raw jsontext.Value) string {
	raw = jsontext.Value(strings.TrimSpace(string(raw)))
	if len(raw) == 0 || string(raw) == "null" {
		return ""
	}
	var s string
	if err := json.Unmarshal(raw, &s); err == nil {
		return s
	}
	var obj struct {
		ImageURL *struct {
			URL string `json:"url"`
		} `json:"image_url"`
		URL     string `json:"url"`
		Data    string `json:"data"`
		B64JSON string `json:"b64_json"`
	}
	if err := json.Unmarshal(raw, &obj); err != nil {
		return ""
	}
	if obj.ImageURL != nil && obj.ImageURL.URL != "" {
		return obj.ImageURL.URL
	}
	if obj.URL != "" {
		return obj.URL
	}
	if obj.Data != "" {
		return obj.Data
	}
	return obj.B64JSON
}

// collectImageInputs gathers every reference image from a request, in
// priority order: reference_images, images, reference_image, image. Empty
// entries are dropped and the result is capped at MaxReferenceImages.
func collectImageInputs(referenceImages, images []jsontext.Value, referenceImage, image jsontext.Value) []string {
	out := []string{}
	add := func(raw jsontext.Value) {
		if len(out) >= MaxReferenceImages {
			return
		}
		if v := extractImageInputValue(raw); v != "" {
			out = append(out, v)
		}
	}
	for _, raw := range referenceImages {
		add(raw)
	}
	for _, raw := range images {
		add(raw)
	}
	add(referenceImage)
	add(image)
	return out
}
