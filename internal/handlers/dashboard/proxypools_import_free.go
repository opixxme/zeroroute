// 9RouterX — this file is part of a port maintained by https://github.com/yanstd888/ — https://t.me/aiclub_id
// ZRouterX — fork of 9RouterX by yanstd888 (https://github.com/yanstd888/9routerx), maintained by zaiyin (https://github.com/zaiyin/zrouterx)
package dashboard

import (
	"context"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"strings"
	"time"

	json "encoding/json/v2"

	"zrouterx/proxy/internal/handlerutil"
	"zrouterx/proxy/internal/log"
	"zrouterx/proxy/internal/proxy"
)

// Free proxy list import (VansRouter v0.92.1/0.92.4): pull a public
// HTTP/SOCKS proxy list, validate + dedupe it, and ingest it into a pool
// through the same probe-and-keep pipeline the harvest uses. Free lists are
// mostly dead within hours, so the batch is probed by default — an unprobed
// import would fill the pool with entries every rotation step then fails on.
//
// Sources:
//   - freeproxydb: GET /api/proxy/subscribe?count=N&protocol=http,socks5&
//     subscribe_format=original — plain connect strings, one per line, no
//     key (3 req/min, 10 req/hour per IP — an operator action, not a poll).
//   - vpslab: the VPSLab Free Proxy List raw .txt files, refreshed every
//     15 minutes (http_all.txt, socks4_all.txt, socks5_all.txt).

// freeProxyDBSubscribeBaseURL and vpsLabListBaseURL are vars, not consts, so
// handler tests can point them at a stub server (same seam as
// openCodeZenUsageURL) — keeping the unit suite offline per §5.C.
var freeProxyDBSubscribeBaseURL = "https://freeproxydb.com/api/proxy/subscribe"
var vpsLabListBaseURL = "https://raw.githubusercontent.com/VPSLabCloud/VPSLab-Free-Proxy-List/main"

// freeProxyListFetch fetches one list URL and returns its non-empty lines.
// A variable so handler tests can stub the network.
var freeProxyListFetch = func(ctx context.Context, rawURL string) ([]string, error) {
	client := &http.Client{
		Timeout:   30 * time.Second,
		Transport: proxy.NewFallbackTransport(http.DefaultTransport),
	}
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, rawURL, nil)
	if err != nil {
		return nil, err
	}
	req.Header.Set("Accept", "text/plain")
	resp, err := client.Do(req)
	if err != nil {
		return nil, err
	}
	defer resp.Body.Close()
	if resp.StatusCode < 200 || resp.StatusCode >= 300 {
		return nil, fmt.Errorf("list fetch returned HTTP %d", resp.StatusCode)
	}
	body, err := io.ReadAll(io.LimitReader(resp.Body, 1<<20))
	if err != nil {
		return nil, err
	}
	lines := make([]string, 0, 128)
	for _, line := range strings.Split(string(body), "\n") {
		if trimmed := strings.TrimSpace(line); trimmed != "" {
			lines = append(lines, trimmed)
		}
	}
	return lines, nil
}

var freeProxyImportSources = map[string]bool{
	"freeproxydb": true,
	"vpslab":      true,
}

var freeProxyImportProtocols = map[string]bool{
	"http":   true,
	"socks4": true,
	"socks5": true,
}

// freeProxyImportURL builds the list URL for a source + protocol pair.
func freeProxyImportURL(source, protocol string, limit int) (string, error) {
	switch source {
	case "freeproxydb":
		u, err := url.Parse(freeProxyDBSubscribeBaseURL)
		if err != nil {
			return "", err
		}
		q := u.Query()
		q.Set("count", itoa(limit))
		q.Set("protocol", protocol)
		q.Set("subscribe_format", "original")
		u.RawQuery = q.Encode()
		return u.String(), nil
	case "vpslab":
		return fmt.Sprintf("%s/%s_all.txt", strings.TrimSuffix(vpsLabListBaseURL, "/"), protocol), nil
	default:
		return "", fmt.Errorf("unknown free proxy source %q", source)
	}
}

// HandleImportFreeProxies handles POST /api/proxy-pools/{id}/import-free
// {source: "freeproxydb"|"vpslab", protocol?: "http"|"socks4"|"socks5",
// limit?: number, probe?: bool, dropDead?: bool}.
func (h *DashboardHandler) HandleImportFreeProxies(w http.ResponseWriter, r *http.Request) {
	id := getURLParam(r, "id")
	if id == "" {
		handlerutil.WriteJSONError(w, http.StatusBadRequest, "missing proxy pool id")
		return
	}
	body, err := io.ReadAll(io.LimitReader(r.Body, 1<<20))
	if err != nil {
		handlerutil.WriteJSONError(w, http.StatusBadRequest, "failed to read body")
		return
	}
	defer r.Body.Close()

	var req struct {
		Source   string `json:"source"`
		Protocol string `json:"protocol"`
		Limit    int    `json:"limit"`
		Probe    *bool  `json:"probe"`
		DropDead *bool  `json:"dropDead"`
	}
	if len(body) > 0 {
		if err := json.Unmarshal(body, &req); err != nil {
			handlerutil.WriteJSONError(w, http.StatusBadRequest, "invalid JSON")
			return
		}
	}
	source := strings.TrimSpace(req.Source)
	if !freeProxyImportSources[source] {
		handlerutil.WriteJSONError(w, http.StatusBadRequest, "source must be one of: freeproxydb, vpslab")
		return
	}
	protocol := strings.ToLower(strings.TrimSpace(req.Protocol))
	if protocol == "" {
		protocol = "http"
	}
	if !freeProxyImportProtocols[protocol] {
		handlerutil.WriteJSONError(w, http.StatusBadRequest, "protocol must be one of: http, socks4, socks5")
		return
	}
	limit := req.Limit
	if limit <= 0 {
		limit = 100
	}
	if limit > harvestMaxBatch {
		limit = harvestMaxBatch
	}
	probe := true
	if req.Probe != nil {
		probe = *req.Probe
	}
	dropDead := true
	if req.DropDead != nil {
		dropDead = *req.DropDead
	}

	pool, err := h.Repo.GetProxyPool(id)
	if err != nil || pool == nil {
		handlerutil.WriteJSONError(w, http.StatusNotFound, "proxy pool not found")
		return
	}
	// An edge relay is not a dialable proxy: the probe would fail every
	// entry for the wrong reason, so relays only ingest, never probe.
	if pool.IsEdgeRelay() {
		probe = false
	}

	listURL, err := freeProxyImportURL(source, protocol, limit)
	if err != nil {
		handlerutil.WriteJSONError(w, http.StatusBadRequest, err.Error())
		return
	}
	lines, err := freeProxyListFetch(r.Context(), listURL)
	if err != nil {
		log.Warn("proxypools", "free proxy list fetch failed", "source", source, "error", err)
		handlerutil.WriteJSONError(w, http.StatusBadGateway, "failed to fetch proxy list: "+err.Error())
		return
	}
	// VPSLab lines are bare ip:port; FreeProxyDB lines carry a scheme, but a
	// schemeless line from either source must take the requested protocol,
	// not the http:// default normalizeProxyCandidate would give it.
	raw := make([]string, 0, len(lines))
	for _, line := range lines {
		if !strings.Contains(line, "://") {
			line = protocol + "://" + line
		}
		raw = append(raw, line)
	}
	added := dedupeProxyCandidates(pool, raw)
	if len(added) == 0 {
		handlerutil.WriteJSON(w, http.StatusOK, map[string]any{
			"source":  source,
			"fetched": len(lines),
			"added":   0, "alive": 0, "dropped": 0,
			"results":  []map[string]any{},
			"poolSize": len(pool.URLs),
			"note":     "every entry was a duplicate of what the pool already holds",
		})
		return
	}

	results, final := ingestProxyCandidates(r.Context(), h, pool, added, probe, dropDead)
	if err := h.Repo.UpdateProxyPool(id, map[string]any{"urls": final}); err != nil {
		handlerutil.WriteJSONError(w, http.StatusInternalServerError, err.Error())
		return
	}
	aliveCount := 0
	dropped := 0
	for _, res := range results {
		if res["status"] == "alive" {
			aliveCount++
		} else {
			dropped++
		}
	}
	handlerutil.WriteJSON(w, http.StatusOK, map[string]any{
		"source":   source,
		"fetched":  len(lines),
		"added":    len(added),
		"alive":    aliveCount,
		"dropped":  dropped,
		"results":  results,
		"poolSize": len(final),
	})
}
