// 9RouterX — source port and modifications by https://github.com/yanstd888/ — https://t.me/aiclub_id
// ZRouterX — fork of 9RouterX by yanstd888 (https://github.com/yanstd888/9routerx), maintained by zaiyin (https://github.com/zaiyin/zrouterx)
package media

import (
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
	"zrouterx/proxy/internal/envcompat"
	"zrouterx/proxy/internal/handlers/chat"
	"zrouterx/proxy/internal/handlerutil"
	"zrouterx/proxy/internal/log"
	"zrouterx/proxy/internal/models"
	"zrouterx/proxy/internal/providers"
)

// SearXNG is the second web-search lane next to Keenable: it answers
// POST /v1/search ({"query","max_results"}) by querying the operator's own
// SearXNG instance (GET {base}/search?q=…&format=json&categories=…), so a
// search needs no account and no key. The instance base resolves, in order,
// from a connection's saved host override, the SEARXNG_URL environment
// (ZROUTERX_SEARXNG_URL first, per the rebrand convention), and the registry
// default http://127.0.0.1:8888/search. Without a running instance the lane
// fails with a 502 that names the base it tried, instead of a bare dial error.
const (
	// searxngDefaultSearchURL is the registry default (VansRouter parity).
	searxngDefaultSearchURL = "http://127.0.0.1:8888/search"
	// SearXNG accepts no max-results parameter; it answers ~10 results per
	// page, so the lane pages until the limit is met (at most 5 pages = 50).
	searxngMaxSearchResults = 50
	searxngMaxPages         = 5
	searxngErrBodyLimit     = 4 << 10
	searxngRequestTimeout   = 10 * time.Second
)

// isSearxngProvider matches the SearXNG provider id.
func isSearxngProvider(provider string) bool {
	return providers.ResolveAlias(provider) == "searxng"
}

// searxngEndpoint reports whether the SearXNG adapter serves this endpoint.
func searxngEndpoint(endpoint string) bool {
	return endpoint == "/v1/search"
}

// searxngSearchBase resolves the SearXNG /search URL for one call. A
// connection's saved host wins over the environment, which wins over the
// registry default; every candidate is normalised to a bare host + "/search"
// so a saved "http://host:8888", "http://host:8888/search" or a chat-style
// "http://host:8888/v1/chat/completions" all dial the same endpoint.
func searxngSearchBase(connData *chat.ConnectionData, cfg *providers.ProviderConfig) string {
	if connData != nil && strings.TrimSpace(connData.BaseURL) != "" {
		if base := searxngNormalizeBase(connData.BaseURL); base != "" {
			return base
		}
	}
	if env := strings.TrimSpace(envcompat.Getenv("ZROUTERX_SEARXNG_URL", "SEARXNG_URL")); env != "" {
		if base := searxngNormalizeBase(env); base != "" {
			return base
		}
	}
	if cfg != nil && strings.TrimSpace(cfg.SearchURL) != "" {
		if base := searxngNormalizeBase(cfg.SearchURL); base != "" {
			return base
		}
	}
	return searxngDefaultSearchURL
}

// searxngNormalizeBase turns a saved host or URL into the /search endpoint
// URL, or "" when the value is not an http(s) URL at all.
func searxngNormalizeBase(raw string) string {
	raw = strings.TrimSpace(raw)
	raw = strings.TrimRight(raw, "/")
	raw = strings.TrimSuffix(raw, "/search")
	raw = strings.TrimSuffix(raw, "/v1/chat/completions")
	raw = strings.TrimSuffix(raw, "/v1")
	u, err := url.Parse(raw)
	if err != nil || (u.Scheme != "http" && u.Scheme != "https") || u.Host == "" {
		return ""
	}
	return raw + "/search"
}

// handleSearxng serves /v1/search for the searxng provider. With no active
// connection it calls the keyless path once. With connections it rotates over
// them the way the Keenable lane does: a pinned connection is tried once, a
// retryable failure locks the account and moves on.
func (h *MediaHandler) handleSearxng(w http.ResponseWriter, r *http.Request, body []byte, endpoint string, modelInfo *chat.ModelInfo) error {
	var req struct {
		Query      string `json:"query"`
		Prompt     string `json:"prompt"`
		MaxResults int    `json:"max_results"`
		Category   string `json:"category"`
		Type       string `json:"type"`
	}
	_ = json.Unmarshal(body, &req)
	query := sanitizeSearchQuery(req.Query)
	if query == "" {
		query = sanitizeSearchQuery(req.Prompt)
	}
	if query == "" {
		return searchError(http.StatusBadRequest, "missing query in search request")
	}
	limit := req.MaxResults
	if limit <= 0 {
		limit = defaultSearchMaxResults
	}
	if limit > searxngMaxSearchResults {
		limit = searxngMaxSearchResults
	}
	category := "general"
	if strings.EqualFold(strings.TrimSpace(req.Category), "news") || strings.EqualFold(strings.TrimSpace(req.Type), "news") {
		category = "news"
	}

	excludeIDs := []string{}
	usePinned := modelInfo.ConnectionID != ""
	var lastErr *searchUpstreamError
	for {
		conn, connData, cerr := h.ChatH.GetBestConnectionWithContext(r.Context(), modelInfo.Provider, modelInfo.ConnectionID, excludeIDs, modelInfo.Model)
		if cerr != nil || conn == nil {
			if lastErr != nil {
				return lastErr
			}
			// No connection at all: the keyless path, through the provider's
			// proxy pool when one is assigned (same as other no-key lanes).
			conn, connData = nil, &chat.ConnectionData{ProxyPoolID: h.ChatH.ResolveProviderProxyPoolID(modelInfo.Provider)}
		}
		// A NoAuth provider with no stored connections is served a virtual
		// "noauth" connection by GetBestConnectionWithContext. It carries no
		// credential and no identity to rotate away from: excluding its id
		// and looping re-returns the same virtual row forever (the virtual
		// path ignores excludeIDs), so a retryable failure against a dead
		// instance spun this loop at 100% CPU. Treat it as the keyless path.
		if conn != nil && conn.ID == "noauth" {
			conn, connData = nil, &chat.ConnectionData{ProxyPoolID: h.ChatH.ResolveProviderProxyPoolID(modelInfo.Provider)}
		}
		raw, attemptErr := h.runSearxng(r, query, limit, category, modelInfo.Model, conn, connData)
		if attemptErr == nil {
			handlerutil.WriteJSON(w, http.StatusOK, searxngSearchResponse(query, raw))
			return nil
		}
		lastErr = attemptErr
		if conn == nil || usePinned || !attemptErr.Retryable {
			return lastErr
		}
		excludeIDs = append(excludeIDs, conn.ID)
	}
}

// runSearxng pages the instance's /search endpoint until limit results are
// collected (at most searxngMaxPages pages) and returns the collected results
// under "results", plus "_latency_ms" like the Keenable lane.
func (h *MediaHandler) runSearxng(r *http.Request, query string, limit int, category, model string, conn *models.ProviderConnection, connData *chat.ConnectionData) (map[string]any, *searchUpstreamError) {
	cfg, cfgErr := h.ChatH.GetProviderConfig("searxng", connData)
	if cfgErr != nil || cfg == nil {
		return nil, searchError(http.StatusBadGateway, "SearXNG provider config unavailable")
	}
	base := searxngSearchBase(connData, cfg)

	client, clientErr := h.ChatH.GetClientForConnection(connData)
	if clientErr != nil {
		return nil, &searchUpstreamError{Message: clientErr.Error()}
	}
	if client == nil {
		client = h.Client
	}
	if client == nil {
		client = http.DefaultClient
	}
	// A redirect must not carry the request to another host: refuse it the
	// way the Keenable lane does.
	noRedirect := *client
	noRedirect.CheckRedirect = func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse }

	ctx, cancel := context.WithTimeout(r.Context(), searxngRequestTimeout)
	defer cancel()

	collected := make([]any, 0, limit)
	start := time.Now()
	for page := 1; page <= searxngMaxPages && len(collected) < limit; page++ {
		target := base + "?q=" + url.QueryEscape(query) + "&format=json&categories=" + category + "&pageno=" + fmt.Sprint(page)
		req, err := http.NewRequestWithContext(ctx, http.MethodGet, target, nil)
		if err != nil {
			return nil, searchError(http.StatusBadGateway, fmt.Sprintf("create SearXNG request: %v", err))
		}
		req.Header.Set(constants.HeaderAccept, constants.ContentTypeJSON)

		resp, err := noRedirect.Do(req)
		if err != nil {
			if ctx.Err() != nil || r.Context().Err() != nil {
				return nil, &searchUpstreamError{Status: 499, Message: "client closed request"}
			}
			return nil, searxngDialError(base, err)
		}
		body, readErr := io.ReadAll(io.LimitReader(resp.Body, 1<<20))
		_ = resp.Body.Close()
		if readErr != nil {
			return nil, &searchUpstreamError{Status: http.StatusBadGateway, Message: fmt.Sprintf("read SearXNG response: %v", readErr), Retryable: true}
		}
		if resp.StatusCode >= 300 && resp.StatusCode < 400 {
			return nil, searchError(http.StatusBadGateway, fmt.Sprintf("SearXNG answered an unexpected redirect (status %d)", resp.StatusCode))
		}
		if resp.StatusCode >= 400 {
			errText := strings.TrimSpace(string(body))
			if len(errText) > searxngErrBodyLimit {
				errText = errText[:searxngErrBodyLimit]
			}
			if errText == "" {
				errText = resp.Status
			}
			if conn == nil {
				return nil, searchError(resp.StatusCode, fmt.Sprintf("SearXNG upstream error (status %d): %s", resp.StatusCode, errText))
			}
			backoff := 0
			if h.Repo != nil {
				backoff = h.Repo.GetConnectionBackoffLevel(conn.ID)
			}
			classification := providers.ClassifyError(resp.StatusCode, errText, backoff)
			if classification.ShouldFallback && h.Repo != nil && !handlerutil.IsProbeContext(r.Context()) {
				cooldownSec := max(classification.CooldownMs/1000, 1)
				_ = h.Repo.LockConnectionModel(conn.ID, model, cooldownSec, classification.NewBackoffLevel)
				log.Warn("search", "searxng account locked, trying next", "conn", conn.ID[:min(8, len(conn.ID))], "status", resp.StatusCode, "cooldown_s", cooldownSec)
			}
			return nil, &searchUpstreamError{Status: resp.StatusCode, Message: fmt.Sprintf("SearXNG upstream error (status %d): %s", resp.StatusCode, errText), Retryable: classification.ShouldFallback}
		}
		var out struct {
			Results []any `json:"results"`
		}
		if err := json.Unmarshal(body, &out); err != nil {
			return nil, &searchUpstreamError{Status: http.StatusBadGateway, Message: fmt.Sprintf("decode SearXNG response: %v", err), Retryable: true}
		}
		if len(out.Results) == 0 {
			break
		}
		collected = append(collected, out.Results...)
	}
	if len(collected) > limit {
		collected = collected[:limit]
	}

	if conn != nil && h.Repo != nil {
		_ = h.Repo.UpdateConnectionLastUsed(conn.ID)
		if !handlerutil.IsProbeContext(r.Context()) {
			_ = h.Repo.UnlockConnectionModel(conn.ID, model)
		}
	}
	return map[string]any{
		"results":     collected,
		"_latency_ms": time.Since(start).Milliseconds(),
	}, nil
}

// searxngDialError turns a dial failure into a 502 that names the instance
// base it tried and what to do about it, instead of leaking a bare dial error
// ("connection refused" alone does not say which instance or how to fix it).
func searxngDialError(base string, err error) *searchUpstreamError {
	if errors.Is(err, syscall.ECONNREFUSED) || errors.Is(err, syscall.ECONNRESET) {
		return &searchUpstreamError{
			Status:    http.StatusBadGateway,
			Message:   fmt.Sprintf("SearXNG instance unreachable at %s — start a SearXNG instance there or set SEARXNG_URL to a running one", base),
			Retryable: true,
		}
	}
	var dnsErr *net.DNSError
	if errors.As(err, &dnsErr) {
		return &searchUpstreamError{
			Status:    http.StatusBadGateway,
			Message:   fmt.Sprintf("SearXNG instance host cannot be resolved at %s — check SEARXNG_URL", base),
			Retryable: true,
		}
	}
	return &searchUpstreamError{Status: http.StatusBadGateway, Message: fmt.Sprintf("SearXNG upstream request failed: %v", err), Retryable: true}
}

// searxngSearchResponse maps a SearXNG search answer
// ({results:[{title,url,content,publishedDate,img_src}]}) onto the search
// shape the other search lanes answer with.
func searxngSearchResponse(query string, out map[string]any) map[string]any {
	rawResults, _ := out["results"].([]any)
	results := make([]map[string]any, 0, len(rawResults))
	for _, item := range rawResults {
		m, ok := item.(map[string]any)
		if !ok {
			continue
		}
		link, _ := m["url"].(string)
		title, _ := m["title"].(string)
		text, _ := m["content"].(string)
		display := link
		if u, err := url.Parse(link); err == nil && u.Host != "" {
			display = u.Host + u.EscapedPath()
		}
		published, _ := m["publishedDate"].(string)
		var publishedAt any
		if strings.TrimSpace(published) != "" {
			publishedAt = published
		}
		imgSrc, _ := m["img_src"].(string)
		var imageURL any
		if strings.TrimSpace(imgSrc) != "" {
			imageURL = imgSrc
		}
		rank := len(results) + 1
		results = append(results, map[string]any{
			"title":        title,
			"url":          link,
			"display_url":  display,
			"snippet":      keenableLead(text),
			"position":     rank,
			"published_at": publishedAt,
			"favicon_url":  nil,
			"content": map[string]any{
				"format": "text",
				"text":   text,
				"length": len(text),
			},
			"metadata": map[string]any{
				"author":      nil,
				"source_type": "web",
				"image_url":   imageURL,
			},
			"citation": map[string]any{
				"provider": "searxng",
				"rank":     rank,
			},
		})
	}
	latency := out["_latency_ms"]
	return map[string]any{
		"provider": "searxng",
		"query":    query,
		"results":  results,
		"usage": map[string]any{
			"queries_used":          1,
			"search_cost_usd":       nil,
			"provider_credits_used": nil,
		},
		"pagination": map[string]any{
			"has_more":    false,
			"next_cursor": nil,
		},
		"answer": nil,
		"metrics": map[string]any{
			"response_time_ms":        latency,
			"upstream_latency_ms":     latency,
			"total_results_available": nil,
		},
		"errors": []any{},
	}
}
