// 9RouterX — source port and modifications by https://github.com/yanstd888/ — https://t.me/aiclub_id
// ZRouterX — fork of 9RouterX by yanstd888 (https://github.com/yanstd888/9routerx), maintained by zaiyin (https://github.com/zaiyin/zrouterx)
package dashboard

import (
	"net/http"
	"sort"
	"sync"
	"time"

	"zrouterx/proxy/internal/db"
	"zrouterx/proxy/internal/handlerutil"
	"zrouterx/proxy/internal/models"
)

// monitoringPeriodDays parses the ?period= query of the Monitoring page:
// 1d, 7d, 30d or 90d; anything else (including absent) reads as 30d. The
// returned label is the canonical period string the response echoes.
func monitoringPeriodDays(r *http.Request) (int, string) {
	switch r.URL.Query().Get("period") {
	case "1d":
		return 1, "1d"
	case "7d":
		return 7, "7d"
	case "90d":
		return 90, "90d"
	default:
		return 30, "30d"
	}
}

// MonitoringProvider is one row of the most-used-providers ranking: the
// ledger's request/error/token totals for one provider in the window.
type MonitoringProvider struct {
	Provider string  `json:"provider"`
	Requests int     `json:"requests"`
	Errors   int     `json:"errors"`
	Tokens   int     `json:"tokens"`
	Cost     float64 `json:"cost"`
}

// MonitoringModel is one row of the most-used-models ranking.
type MonitoringModel struct {
	Provider string  `json:"provider"`
	Model    string  `json:"model"`
	Requests int     `json:"requests"`
	Tokens   int     `json:"tokens"`
	Cost     float64 `json:"cost"`
}

// MonitoringFastest is one row of the fastest-providers ranking: the mean
// end-to-end latency over requestDetails samples, with the sample count so
// the page can say how much evidence the average rests on. Providers with
// fewer than 3 timed samples are omitted: a 1-sample average is noise, not
// a ranking.
type MonitoringFastest struct {
	Provider  string  `json:"provider"`
	AvgMs     float64 `json:"avgMs"`
	AvgTTFTMs float64 `json:"avgTtftMs"`
	Samples   int     `json:"samples"`
}

// MonitoringKey is one row of the most-used-API-keys ranking. ClientKey is
// the masked value the ledger stores; Name is resolved from the live key
// table and is empty when the key no longer exists.
type MonitoringKey struct {
	ClientKey string `json:"clientKey"`
	Name      string `json:"name"`
	Requests  int    `json:"requests"`
	Tokens    int64  `json:"tokens"`
}

// MonitoringResponse is the whole Monitoring page payload. Every number
// comes from the live ledger, the live tables, or the live host; an empty
// window reads as zeros and empty lists, never as a fabricated default.
type MonitoringResponse struct {
	Period       string               `json:"period"`
	Counts       db.MonitoringCounts  `json:"counts"`
	Server       MonitoringServer     `json:"server"`
	TopProviders []MonitoringProvider `json:"topProviders"`
	TopModels    []MonitoringModel    `json:"topModels"`
	Fastest      []MonitoringFastest  `json:"fastestProviders"`
	TopKeys      []MonitoringKey      `json:"topKeys"`
}

// HandleMonitoring serves GET /api/monitoring?period=30d for the Monitoring
// Dashboard page. The five reads run concurrently (each goroutine writes
// its own variable; the wait group joins them, so no result is read before
// the read that fills it has finished).
func (h *DashboardHandler) HandleMonitoring(w http.ResponseWriter, r *http.Request) {
	days, period := monitoringPeriodDays(r)
	since := time.Now().AddDate(0, 0, -days).UTC().Format(time.RFC3339)

	var (
		counts       db.MonitoringCounts
		providerRows []db.UsageGroupRow
		modelRows    []db.UsageGroupRow
		perfRows     []db.RequestDetailPerfRow
		topKeys      []db.TopClientKey
		apiKeys      []*models.APIKey
	)
	var (
		countsErr, providerErr, modelErr, perfErr, keysErr, apiKeysErr error
	)
	var wg sync.WaitGroup
	wg.Add(6)
	go func() { defer wg.Done(); counts, countsErr = h.Repo.GetMonitoringCounts() }()
	go func() {
		defer wg.Done()
		providerRows, providerErr = h.Repo.GetUsageGroupByProviderSince(since)
	}()
	go func() {
		defer wg.Done()
		modelRows, modelErr = h.Repo.GetUsageGroupByModelSince(since)
	}()
	go func() { defer wg.Done(); perfRows, perfErr = h.Repo.GetRequestDetailPerf() }()
	go func() { defer wg.Done(); topKeys, keysErr = h.Repo.GetTopClientKeys(since, 5) }()
	go func() { defer wg.Done(); apiKeys, apiKeysErr = h.Repo.GetApiKeys() }()
	wg.Wait()

	for _, err := range []error{countsErr, providerErr, modelErr, perfErr, keysErr, apiKeysErr} {
		if err != nil {
			handlerutil.WriteJSONError(w, http.StatusInternalServerError, err.Error())
			return
		}
	}

	resp := MonitoringResponse{
		Period:       period,
		Counts:       counts,
		Server:       monitoringServerInfo(),
		TopProviders: topProviders(providerRows, 5),
		TopModels:    topModels(modelRows, 5),
		Fastest:      fastestProviders(perfRows, 5),
		TopKeys:      topKeysNamed(topKeys, apiKeys),
	}
	handlerutil.WriteJSON(w, http.StatusOK, resp)
}

func topProviders(rows []db.UsageGroupRow, limit int) []MonitoringProvider {
	sorted := append([]db.UsageGroupRow(nil), rows...)
	sort.Slice(sorted, func(i, j int) bool { return sorted[i].Requests > sorted[j].Requests })
	out := []MonitoringProvider{}
	for _, row := range sorted {
		if len(out) >= limit {
			break
		}
		out = append(out, MonitoringProvider{
			Provider: row.Provider,
			Requests: row.Requests,
			Errors:   row.Errors,
			Tokens:   row.PromptTokens + row.CompletionTokens,
			Cost:     row.Cost,
		})
	}
	return out
}

func topModels(rows []db.UsageGroupRow, limit int) []MonitoringModel {
	sorted := append([]db.UsageGroupRow(nil), rows...)
	sort.Slice(sorted, func(i, j int) bool {
		ti, tj := sorted[i].PromptTokens+sorted[i].CompletionTokens, sorted[j].PromptTokens+sorted[j].CompletionTokens
		if ti != tj {
			return ti > tj
		}
		return sorted[i].Requests > sorted[j].Requests
	})
	out := []MonitoringModel{}
	for _, row := range sorted {
		if len(out) >= limit {
			break
		}
		out = append(out, MonitoringModel{
			Provider: row.Provider,
			Model:    row.Model,
			Requests: row.Requests,
			Tokens:   row.PromptTokens + row.CompletionTokens,
			Cost:     row.Cost,
		})
	}
	return out
}

func fastestProviders(rows []db.RequestDetailPerfRow, limit int) []MonitoringFastest {
	type agg struct {
		totalMs, ttftMs int64
		samples         int
	}
	byProvider := map[string]*agg{}
	for _, row := range rows {
		if row.TotalMs <= 0 {
			continue
		}
		a, ok := byProvider[row.Provider]
		if !ok {
			a = &agg{}
			byProvider[row.Provider] = a
		}
		a.totalMs += row.TotalMs
		a.ttftMs += row.TTFTMs
		a.samples++
	}
	out := []MonitoringFastest{}
	for provider, a := range byProvider {
		if a.samples < 3 {
			continue
		}
		out = append(out, MonitoringFastest{
			Provider:  provider,
			AvgMs:     float64(a.totalMs) / float64(a.samples),
			AvgTTFTMs: float64(a.ttftMs) / float64(a.samples),
			Samples:   a.samples,
		})
	}
	sort.Slice(out, func(i, j int) bool { return out[i].AvgMs < out[j].AvgMs })
	if len(out) > limit {
		out = out[:limit]
	}
	return out
}

// topKeysNamed attaches the live key name to each ledger row. The ledger
// stores only the masked value, so the match is LedgerMask(key) — the same
// mask the request path wrote. A key that no longer exists keeps an empty
// name; the page shows its masked value instead of inventing a name.
func topKeysNamed(rows []db.TopClientKey, keys []*models.APIKey) []MonitoringKey {
	names := make(map[string]string, len(keys))
	for _, k := range keys {
		if mask := db.LedgerMask(k); mask != "" {
			name := ""
			if k.Name != nil {
				name = *k.Name
			}
			names[mask] = name
		}
	}
	out := []MonitoringKey{}
	for _, row := range rows {
		out = append(out, MonitoringKey{
			ClientKey: row.ClientKey,
			Name:      names[row.ClientKey],
			Requests:  row.Requests,
			Tokens:    row.Tokens,
		})
	}
	return out
}
