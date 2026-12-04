// 9RouterX — ported & modified by https://github.com/yanstd888/ — https://t.me/aiclub_id
package dashboard

import (
	"context"
	"encoding/json/jsontext"
	json "encoding/json/v2"
	"fmt"
	"io"
	"net/http"
	"strconv"
	"strings"
	"time"
)

// WorkBuddy model discovery (W-1).
//
// WorkBuddy exposes no /models route — the generic branch built its URL by
// appending /models to the chat BaseURL and got a 404 for its trouble, which
// is why the dashboard's Sync Models button returned nothing. Its catalogue is
// served on an authenticated GET /v3/config that needs the full client header
// profile; without those headers the endpoint still answers 200, with
// models:null, so a profile-less fetch looks like an empty catalogue rather
// than a rejection.
//
// The header set is shared with the chat lane (W-3) so the two cannot drift:
// the same profile that authenticates the sync authenticates a request.

// workbuddyConfigURL is where the live catalogue is served. A variable so a
// test can point it at a fixture.
var workbuddyConfigURL = "https://www.workbuddy.ai/v3/config"

// workbuddyCatalogFetchFn performs the GET. A seam for the same reason.
var workbuddyCatalogFetchFn = func(ctx context.Context, rawURL, token string) ([]byte, int, error) {
	return workbuddyCatalogFetch(ctx, rawURL, token)
}

// workbuddyClientTimeout bounds the catalogue call. The upstream route answers
// in well under a second; a hung one is a hung dashboard button.
const workbuddyClientTimeout = 15 * time.Second

// workbuddyClientHeaders is the client profile upstream requires on every
// gateway route. Shared with the chat lane: the refresh path already carried
// User-Agent/X-Product/X-Domain, and the rest are the same set the sync needs.
func workbuddyClientHeaders(req *http.Request, token string) {
	req.Header.Set("User-Agent", "WorkBuddy/5.5.6")
	req.Header.Set("X-Product", "SaaS")
	req.Header.Set("X-IDE-Type", "WorkBuddy")
	req.Header.Set("X-IDE-Name", "WorkBuddy")
	req.Header.Set("X-IDE-Version", "5.5.6")
	req.Header.Set("X-Requested-With", "XMLHttpRequest")
	req.Header.Set("X-Domain", "www.workbuddy.ai")
	req.Header.Set("Accept", "application/json")
	if strings.TrimSpace(token) != "" {
		req.Header.Set("Authorization", "Bearer "+strings.TrimSpace(token))
	}
}

func workbuddyCatalogFetch(ctx context.Context, rawURL, token string) ([]byte, int, error) {
	ctx, cancel := context.WithTimeout(ctx, workbuddyClientTimeout)
	defer cancel()
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, rawURL, nil)
	if err != nil {
		return nil, 0, err
	}
	workbuddyClientHeaders(req, token)
	resp, err := http.DefaultClient.Do(req)
	if err != nil {
		return nil, 0, err
	}
	defer func() { _ = resp.Body.Close() }()
	raw, err := io.ReadAll(io.LimitReader(resp.Body, 4<<20))
	return raw, resp.StatusCode, err
}

// isWorkbuddyFamily reports whether a provider id addresses WorkBuddy. It is
// deliberately separate from isCodebuddyFamily: the two services have disjoint
// rosters, and offering one for the other seeds ids the upstream rejects on
// first use.
func isWorkbuddyFamily(providerID string) bool {
	switch strings.ToLower(strings.TrimSpace(providerID)) {
	case "workbuddy":
		return true
	default:
		return false
	}
}

// workbuddyTokenFromData reads the connection credential out of its data blob.
// Both spellings exist in the wild: accessToken for OAuth connections and
// apiKey for a pasted key.
func workbuddyTokenFromData(data string) string {
	if strings.TrimSpace(data) == "" {
		return ""
	}
	var parsed map[string]any
	if err := json.Unmarshal([]byte(data), &parsed); err != nil {
		return ""
	}
	for _, field := range []string{"accessToken", "apiKey"} {
		if v, ok := parsed[field].(string); ok && strings.TrimSpace(v) != "" {
			return strings.TrimSpace(v)
		}
	}
	return ""
}

// parseWorkbuddyConfig decodes the catalogue out of a /v3/config body. Both
// response shapes are accepted — an array of entries and an object keyed by
// id — because the service answers with either depending on the account, and
// a decoder that only handled one would silently drop every other account's
// roster.
//
// Media-only entries (image/tts/video/embedding/rerank) are filtered with the
// same segment rule the CodeBuddy and Antigravity filters use: a model a
// chat-completions client can never call is a row that fails on first use.
func parseWorkbuddyConfig(body string) []map[string]any {
	var envelope struct {
		Code int `json:"code"`
		Data struct {
			Models jsontext.Value `json:"models"`
		} `json:"data"`
	}
	if err := json.Unmarshal([]byte(body), &envelope); err != nil {
		return nil
	}
	if envelope.Code != 0 {
		return nil
	}
	entries := workbuddyModelEntries(envelope.Data.Models)
	items := make([]map[string]any, 0, len(entries))
	for _, entry := range entries {
		id := strings.TrimSpace(firstNonEmpty(entry.ID, entry.Model))
		if id == "" {
			continue
		}
		if isMediaOnlyWorkbuddyModel(id) {
			continue
		}
		items = append(items, map[string]any{
			"id":   id,
			"name": firstNonEmpty(entry.Name, entry.DisplayName, id),
		})
	}
	return items
}

// workbuddyModelEntries decodes models whether it is an array or an object
// keyed by id.
func workbuddyModelEntries(raw jsontext.Value) []workbuddyModelEntry {
	if len(raw) == 0 {
		return nil
	}
	var list []workbuddyModelEntry
	if err := json.Unmarshal(raw, &list); err == nil {
		return list
	}
	var keyed map[string]workbuddyModelEntry
	if err := json.Unmarshal(raw, &keyed); err == nil {
		out := make([]workbuddyModelEntry, 0, len(keyed))
		for id, entry := range keyed {
			if entry.ID == "" {
				entry.ID = id
			}
			if entry.Model == "" {
				entry.Model = id
			}
			out = append(out, entry)
		}
		return out
	}
	return nil
}

// workbuddyModelEntry is the entry shape the catalogue serves in both forms.
type workbuddyModelEntry struct {
	ID          string `json:"id"`
	Model       string `json:"model"`
	Name        string `json:"name"`
	DisplayName string `json:"displayName"`
}

// workbuddyNonChatTokens are the non-chat surfaces the service also lists.
var workbuddyNonChatTokens = []string{
	"image", "imagen", "audio", "tts", "embedding", "embed", "video", "veo", "rerank",
}

// isMediaOnlyWorkbuddyModel matches on segment boundaries only, so a
// legitimate id that merely contains the letters is never rejected.
func isMediaOnlyWorkbuddyModel(modelID string) bool {
	lower := strings.ToLower(strings.TrimSpace(modelID))
	for _, token := range workbuddyNonChatTokens {
		if lower == token ||
			strings.HasPrefix(lower, token+"-") ||
			strings.HasSuffix(lower, "-"+token) ||
			strings.Contains(lower, "-"+token+"-") {
			return true
		}
	}
	return false
}

// fetchWorkbuddyModels performs the sync fetch for one connection. A missing
// credential and a rejecting upstream are both errors: an empty list in either
// case would leave the operator with a button that appears to work.
func fetchWorkbuddyModels(ctx context.Context, providerID, data string) ([]map[string]any, error) {
	if !isWorkbuddyFamily(providerID) {
		return nil, fmt.Errorf("provider %s is not WorkBuddy", providerID)
	}
	token := workbuddyTokenFromData(data)
	if token == "" {
		return nil, fmt.Errorf("workbuddy connection has no stored credential; the catalogue requires authentication")
	}
	raw, status, err := workbuddyCatalogFetchFn(ctx, workbuddyConfigURL, token)
	if err != nil {
		return nil, fmt.Errorf("workbuddy catalogue unreachable: %w", err)
	}
	if status != http.StatusOK {
		return nil, fmt.Errorf("workbuddy catalogue returned HTTP %s", strconv.Itoa(status))
	}
	items := parseWorkbuddyConfig(string(raw))
	if len(items) == 0 {
		return nil, fmt.Errorf("workbuddy catalogue contained no usable chat models")
	}
	return items, nil
}
