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
	"regexp"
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

// FreePI Search is the third web-search lane next to Keenable (needs an
// account) and SearXNG (needs an instance of your own): it answers POST
// /v1/search ({"query","max_results"}) by calling the keyless FreePI MCP
// endpoint (POST {base} with a JSON-RPC tools/call web_search), so a search
// needs no account, no key and no self-hosted instance. The endpoint base
// resolves, in order, from a connection's saved host override, the
// FREEPI_SEARCH_URL environment (ZROUTERX_FREEPI_SEARCH_URL first, per the
// rebrand convention), and the registry default
// https://api.freepi.ai/mcp/web. Without a reachable endpoint the lane fails
// with a 502 that names the base it tried, instead of a bare dial error.
const (
	// freepiDefaultSearchURL is the registry default (serenhope registry
	// freepi-search.js: searchConfig.baseUrl).
	freepiDefaultSearchURL = "https://api.freepi.ai/mcp/web"
	// The registry caps max_results at 20 (searchConfig.maxMaxResults);
	// the caller clamps with Math.min(maxResults, 20).
	freepiMaxSearchResults = 20
	// freepiRequestTimeout is the registry timeout (searchConfig.timeoutMs).
	freepiRequestTimeout = 20 * time.Second
	freepiErrBodyLimit   = 4 << 10
)

// isFreepiSearchProvider matches the FreePI Search provider id.
func isFreepiSearchProvider(provider string) bool {
	return providers.ResolveAlias(provider) == "fpsearch"
}

// freepiSearchEndpoint reports whether the FreePI Search adapter serves this
// endpoint.
func freepiSearchEndpoint(endpoint string) bool {
	return endpoint == "/v1/search"
}

// freepiSearchBase resolves the FreePI MCP endpoint URL for one call. A
// connection's saved host wins over the environment, which wins over the
// registry default; every candidate is normalised to the /mcp/web endpoint
// so a saved bare host ("https://api.freepi.ai"), a "/mcp" prefix, or the
// full endpoint URL all dial the same place.
func freepiSearchBase(connData *chat.ConnectionData, cfg *providers.ProviderConfig) string {
	if connData != nil && strings.TrimSpace(connData.BaseURL) != "" {
		if base := freepiNormalizeBase(connData.BaseURL); base != "" {
			return base
		}
	}
	if env := strings.TrimSpace(envcompat.Getenv("ZROUTERX_FREEPI_SEARCH_URL", "FREEPI_SEARCH_URL")); env != "" {
		if base := freepiNormalizeBase(env); base != "" {
			return base
		}
	}
	if cfg != nil && strings.TrimSpace(cfg.SearchURL) != "" {
		if base := freepiNormalizeBase(cfg.SearchURL); base != "" {
			return base
		}
	}
	return freepiDefaultSearchURL
}

// freepiNormalizeBase turns a saved host or URL into the /mcp/web endpoint
// URL, or "" when the value is not an http(s) URL at all. A bare host gains
// the /mcp/web path, a "/mcp" prefix gains "/web", and a chat-style
// "…/v1/chat/completions" base (the sibling freepi chat provider's URL) is
// reduced to its host first so it does not POST a search to the chat lane.
func freepiNormalizeBase(raw string) string {
	raw = strings.TrimSpace(raw)
	raw = strings.TrimRight(raw, "/")
	raw = strings.TrimSuffix(raw, "/v1/chat/completions")
	raw = strings.TrimSuffix(raw, "/v1")
	u, err := url.Parse(raw)
	if err != nil || (u.Scheme != "http" && u.Scheme != "https") || u.Host == "" {
		return ""
	}
	switch {
	case strings.HasSuffix(u.Path, "/mcp/web"):
		return raw
	case strings.HasSuffix(u.Path, "/mcp"):
		return raw + "/web"
	case u.Path == "" || u.Path == "/":
		return raw + "/mcp/web"
	default:
		return raw
	}
}

// freepiSearchRequest is the JSON-RPC tools/call body the reference caller
// (serenhope open-sse/handlers/search/callers.js: buildFreepiSearchRequest)
// sends: {"jsonrpc":"2.0","id":1,"method":"tools/call","params":{"name":
// "web_search","arguments":{"query":<q>,"max_results":<n>}}}.
type freepiSearchRequest struct {
	JSONRPC string `json:"jsonrpc"`
	ID      int    `json:"id"`
	Method  string `json:"method"`
	Params  struct {
		Name      string `json:"name"`
		Arguments struct {
			Query      string `json:"query"`
			MaxResults int    `json:"max_results"`
		} `json:"arguments"`
	} `json:"params"`
}

// buildFreepiSearchBody renders the JSON-RPC request body for one query.
// maxResults is clamped to the registry maximum of 20.
func buildFreepiSearchBody(query string, maxResults int) ([]byte, error) {
	if maxResults <= 0 {
		maxResults = defaultSearchMaxResults
	}
	if maxResults > freepiMaxSearchResults {
		maxResults = freepiMaxSearchResults
	}
	var req freepiSearchRequest
	req.JSONRPC = "2.0"
	req.ID = 1
	req.Method = "tools/call"
	req.Params.Name = "web_search"
	req.Params.Arguments.Query = query
	req.Params.Arguments.MaxResults = maxResults
	return json.Marshal(req)
}

// freepiMCPEnvelope is the MCP answer envelope:
// {result:{content:[{type:"text",text:"..."}]}} or {error:{code,message}}.
type freepiMCPEnvelope struct {
	Result *struct {
		Content []struct {
			Type string `json:"type"`
			Text string `json:"text"`
		} `json:"content"`
	} `json:"result"`
	Error *struct {
		Code    int    `json:"code"`
		Message string `json:"message"`
	} `json:"error"`
}

// freepiDecodeEnvelope parses an MCP answer. The caller sends
// Accept: application/json, text/event-stream, so a server that answers
// with an SSE stream is handled too: each "data:" line is tried as JSON
// until one parses.
func freepiDecodeEnvelope(body []byte) (*freepiMCPEnvelope, *searchUpstreamError) {
	var env freepiMCPEnvelope
	if err := json.Unmarshal(body, &env); err == nil {
		return &env, nil
	}
	for _, line := range strings.Split(string(body), "\n") {
		line = strings.TrimSpace(line)
		if !strings.HasPrefix(line, "data:") {
			continue
		}
		payload := strings.TrimSpace(strings.TrimPrefix(line, "data:"))
		if payload == "" || payload == "[DONE]" {
			continue
		}
		var sseEnv freepiMCPEnvelope
		if err := json.Unmarshal([]byte(payload), &sseEnv); err == nil {
			return &sseEnv, nil
		}
	}
	return nil, &searchUpstreamError{Status: http.StatusBadGateway, Message: "decode FreePI search response: not a JSON-RPC envelope", Retryable: true}
}

// freepiSearchResult is one normalised FreePI search hit.
type freepiSearchResult struct {
	Title   string
	URL     string
	Snippet string
}

var (
	// freepiNotePrefixRe strips the leading "Note:…\n\n" preamble the MCP
	// tool prepends to its plain-text list (reference normalizers.js).
	freepiNotePrefixRe = regexp.MustCompile(`(?s)^\s*Note:.*?\n\n`)
	// freepiNumberedStartRe finds the start of each numbered block. Go's
	// RE2 has no lookahead, so the reference's split on \n(?=\d+\.\s) is
	// done by slicing at line-start matches instead.
	freepiNumberedStartRe = regexp.MustCompile(`(?m)^\d+\.\s`)
	// freepiNumberPrefixRe strips the "N. " head of a block's first line.
	freepiNumberPrefixRe = regexp.MustCompile(`^\d+\.\s*`)
	// freepiURLLineRe matches a line that is just a URL; freepiURLRe finds
	// a URL anywhere in a block.
	freepiURLLineRe = regexp.MustCompile(`^https?://`)
	freepiURLRe     = regexp.MustCompile(`https?://\S+`)
)

// normalizeFreepiSearchText maps the MCP tool's plain-text list
// ("1. Title\nURL\nsnippet", one numbered block per hit) onto search hits,
// following the reference normalizer (serenhope
// open-sse/handlers/search/normalizers.js: normalizeFreepiSearch): drop the
// leading "Note:…" preamble, split on numbered blocks, take the first line
// as the title, the first https?:// line (or the first URL anywhere in the
// block) as the URL, and the rest as the snippet. A block with neither a
// title nor a URL is dropped.
func normalizeFreepiSearchText(text string) []freepiSearchResult {
	body := freepiNotePrefixRe.ReplaceAllString(text, "")
	locs := freepiNumberedStartRe.FindAllStringIndex(body, -1)
	blocks := make([]string, 0, len(locs)+1)
	if len(locs) == 0 {
		if strings.TrimSpace(body) != "" {
			blocks = append(blocks, body)
		}
	} else {
		for i, loc := range locs {
			end := len(body)
			if i+1 < len(locs) {
				end = locs[i+1][0]
			}
			blocks = append(blocks, body[loc[0]:end])
		}
	}
	results := make([]freepiSearchResult, 0, len(blocks))
	for _, block := range blocks {
		block = strings.TrimSpace(block)
		if block == "" {
			continue
		}
		lines := strings.Split(block, "\n")
		head := strings.TrimSpace(freepiNumberPrefixRe.ReplaceAllString(lines[0], ""))
		lines = lines[1:]
		url := ""
		if len(lines) > 0 && freepiURLLineRe.MatchString(strings.TrimSpace(lines[0])) {
			url = strings.TrimSpace(lines[0])
			lines = lines[1:]
		}
		if url == "" {
			if m := freepiURLRe.FindString(block); m != "" {
				url = m
				cleaned := make([]string, 0, len(lines))
				for _, l := range lines {
					l = strings.TrimSpace(strings.Replace(l, m, "", 1))
					if l != "" {
						cleaned = append(cleaned, l)
					}
				}
				lines = cleaned
			}
		}
		snippet := strings.Join(strings.Fields(strings.Join(lines, " ")), " ")
		if url == "" && head == "" {
			continue
		}
		results = append(results, freepiSearchResult{Title: head, URL: url, Snippet: snippet})
	}
	return results
}

// handleFreepiSearch serves /v1/search for the fpsearch provider. With no
// active connection it calls the keyless path once. With connections it
// rotates over them the way the Keenable lane does: a pinned connection is
// tried once, a retryable failure locks the account and moves on.
func (h *MediaHandler) handleFreepiSearch(w http.ResponseWriter, r *http.Request, body []byte, endpoint string, modelInfo *chat.ModelInfo) error {
	var req struct {
		Query      string `json:"query"`
		Prompt     string `json:"prompt"`
		MaxResults int    `json:"max_results"`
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
	if limit > freepiMaxSearchResults {
		limit = freepiMaxSearchResults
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
		// endpoint spun this loop at 100% CPU. Treat it as the keyless path.
		if conn != nil && conn.ID == "noauth" {
			conn, connData = nil, &chat.ConnectionData{ProxyPoolID: h.ChatH.ResolveProviderProxyPoolID(modelInfo.Provider)}
		}
		results, latencyMs, attemptErr := h.runFreepiSearch(r, query, limit, modelInfo.Model, conn, connData)
		if attemptErr == nil {
			handlerutil.WriteJSON(w, http.StatusOK, freepiSearchResponse(query, results, latencyMs))
			return nil
		}
		lastErr = attemptErr
		if conn == nil || usePinned || !attemptErr.Retryable {
			return lastErr
		}
		excludeIDs = append(excludeIDs, conn.ID)
	}
}

// runFreepiSearch POSTs one JSON-RPC tools/call web_search to the resolved
// endpoint and returns the normalised hits plus the upstream latency.
func (h *MediaHandler) runFreepiSearch(r *http.Request, query string, limit int, model string, conn *models.ProviderConnection, connData *chat.ConnectionData) ([]freepiSearchResult, int64, *searchUpstreamError) {
	cfg, cfgErr := h.ChatH.GetProviderConfig("fpsearch", connData)
	if cfgErr != nil || cfg == nil {
		return nil, 0, searchError(http.StatusBadGateway, "FreePI search provider config unavailable")
	}
	base := freepiSearchBase(connData, cfg)

	client, clientErr := h.ChatH.GetClientForConnection(connData)
	if clientErr != nil {
		return nil, 0, &searchUpstreamError{Message: clientErr.Error()}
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

	payload, err := buildFreepiSearchBody(query, limit)
	if err != nil {
		return nil, 0, searchError(http.StatusBadGateway, fmt.Sprintf("build FreePI search request: %v", err))
	}

	ctx, cancel := context.WithTimeout(r.Context(), freepiRequestTimeout)
	defer cancel()

	start := time.Now()
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, base, bytes.NewReader(payload))
	if err != nil {
		return nil, 0, searchError(http.StatusBadGateway, fmt.Sprintf("create FreePI search request: %v", err))
	}
	req.Header.Set(constants.HeaderContentType, constants.ContentTypeJSON)
	req.Header.Set(constants.HeaderAccept, "application/json, text/event-stream")
	// No auth header at all: the endpoint is keyless, and a gateway API key
	// or a stored credential must never be forwarded to it.

	resp, err := noRedirect.Do(req)
	if err != nil {
		if ctx.Err() != nil || r.Context().Err() != nil {
			return nil, 0, &searchUpstreamError{Status: 499, Message: "client closed request"}
		}
		return nil, 0, freepiDialError(base, err)
	}
	body, readErr := io.ReadAll(io.LimitReader(resp.Body, 1<<20))
	_ = resp.Body.Close()
	if readErr != nil {
		return nil, 0, &searchUpstreamError{Status: http.StatusBadGateway, Message: fmt.Sprintf("read FreePI search response: %v", readErr), Retryable: true}
	}
	if resp.StatusCode >= 300 && resp.StatusCode < 400 {
		return nil, 0, searchError(http.StatusBadGateway, fmt.Sprintf("FreePI search answered an unexpected redirect (status %d)", resp.StatusCode))
	}
	if resp.StatusCode >= 400 {
		errText := strings.TrimSpace(string(body))
		if len(errText) > freepiErrBodyLimit {
			errText = errText[:freepiErrBodyLimit]
		}
		if errText == "" {
			errText = resp.Status
		}
		return nil, 0, h.freepiUpstreamFailure(r, conn, model, resp.StatusCode, errText)
	}
	env, derr := freepiDecodeEnvelope(body)
	if derr != nil {
		return nil, 0, derr
	}
	if env.Error != nil {
		msg := strings.TrimSpace(env.Error.Message)
		if msg == "" {
			msg = fmt.Sprintf("MCP error %d", env.Error.Code)
		} else {
			msg = fmt.Sprintf("MCP error %d: %s", env.Error.Code, msg)
		}
		return nil, 0, h.freepiUpstreamFailure(r, conn, model, http.StatusBadGateway, msg)
	}
	text := ""
	if env.Result != nil {
		for _, c := range env.Result.Content {
			if c.Type == "text" {
				text = c.Text
				break
			}
		}
	}
	results := normalizeFreepiSearchText(text)
	if len(results) > limit {
		results = results[:limit]
	}

	if conn != nil && h.Repo != nil {
		_ = h.Repo.UpdateConnectionLastUsed(conn.ID)
		if !handlerutil.IsProbeContext(r.Context()) {
			_ = h.Repo.UnlockConnectionModel(conn.ID, model)
		}
	}
	return results, time.Since(start).Milliseconds(), nil
}

// freepiUpstreamFailure maps an upstream failure onto the search error the
// caller rotates on. Without a connection there is nothing to lock, so the
// error is request-scoped; with one, the provider error classifier decides
// whether the account is locked and the next one tried, the way the
// SearXNG lane does.
func (h *MediaHandler) freepiUpstreamFailure(r *http.Request, conn *models.ProviderConnection, model string, status int, errText string) *searchUpstreamError {
	if conn == nil {
		return searchError(status, fmt.Sprintf("FreePI search upstream error (status %d): %s", status, errText))
	}
	backoff := 0
	if h.Repo != nil {
		backoff = h.Repo.GetConnectionBackoffLevel(conn.ID)
	}
	classification := providers.ClassifyError(status, errText, backoff)
	if classification.ShouldFallback && h.Repo != nil && !handlerutil.IsProbeContext(r.Context()) {
		cooldownSec := max(classification.CooldownMs/1000, 1)
		_ = h.Repo.LockConnectionModel(conn.ID, model, cooldownSec, classification.NewBackoffLevel)
		log.Warn("search", "freepi search account locked, trying next", "conn", conn.ID[:min(8, len(conn.ID))], "status", status, "cooldown_s", cooldownSec)
	}
	return &searchUpstreamError{Status: status, Message: fmt.Sprintf("FreePI search upstream error (status %d): %s", status, errText), Retryable: classification.ShouldFallback}
}

// freepiDialError turns a dial failure into a 502 that names the endpoint
// base it tried and what to do about it, instead of leaking a bare dial error
// ("connection refused" alone does not say which endpoint or how to fix it).
func freepiDialError(base string, err error) *searchUpstreamError {
	if errors.Is(err, syscall.ECONNREFUSED) || errors.Is(err, syscall.ECONNRESET) {
		return &searchUpstreamError{
			Status:    http.StatusBadGateway,
			Message:   fmt.Sprintf("FreePI search endpoint unreachable at %s — check ZEROROUTE_FREEPI_SEARCH_URL or the FreePI service status", base),
			Retryable: true,
		}
	}
	var dnsErr *net.DNSError
	if errors.As(err, &dnsErr) {
		return &searchUpstreamError{
			Status:    http.StatusBadGateway,
			Message:   fmt.Sprintf("FreePI search endpoint host cannot be resolved at %s — check ZEROROUTE_FREEPI_SEARCH_URL", base),
			Retryable: true,
		}
	}
	return &searchUpstreamError{Status: http.StatusBadGateway, Message: fmt.Sprintf("FreePI search upstream request failed: %v", err), Retryable: true}
}

// freepiSearchResponse maps normalised FreePI hits onto the search shape the
// other search lanes answer with.
func freepiSearchResponse(query string, hits []freepiSearchResult, latencyMs int64) map[string]any {
	results := make([]map[string]any, 0, len(hits))
	for _, hit := range hits {
		display := hit.URL
		if u, err := url.Parse(hit.URL); err == nil && u.Host != "" {
			display = u.Host + u.EscapedPath()
		}
		rank := len(results) + 1
		results = append(results, map[string]any{
			"title":        hit.Title,
			"url":          hit.URL,
			"display_url":  display,
			"snippet":      keenableLead(hit.Snippet),
			"position":     rank,
			"published_at": nil,
			"favicon_url":  nil,
			"content": map[string]any{
				"format": "text",
				"text":   hit.Snippet,
				"length": len(hit.Snippet),
			},
			"metadata": map[string]any{
				"author":      nil,
				"source_type": "web",
				"image_url":   nil,
			},
			"citation": map[string]any{
				"provider": "fpsearch",
				"rank":     rank,
			},
		})
	}
	return map[string]any{
		"provider": "fpsearch",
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
			"response_time_ms":        latencyMs,
			"upstream_latency_ms":     latencyMs,
			"total_results_available": nil,
		},
		"errors": []any{},
	}
}
