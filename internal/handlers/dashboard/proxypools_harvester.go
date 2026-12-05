// 9RouterX — this file is part of a port maintained by https://github.com/yanstd888/ — https://t.me/aiclub_id
// ZRouterX — fork of 9RouterX by yanstd888 (https://github.com/yanstd888/9routerx), maintained by zaiyin (https://github.com/zaiyin/zrouterx)
package dashboard

import (
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"strings"

	"zrouterx/proxy/internal/db"
	"zrouterx/proxy/internal/handlerutil"
	"zrouterx/proxy/internal/proxyharvester"
)

// Proxy harvester daemon endpoints — port of the serenhope fork's
// /api/harvester (src/app/api/harvester/route.js). The daemon pulls public
// proxy lists, probes the candidates, and imports the live ones as
// ordinary pools. It is OFF at boot and stays off across restarts: only
// the configuration (target / max scan / loop / custom feeds) is persisted
// in the settings store, under the `proxyHarvester` key; the running state
// is in-memory and an operator must start it by hand.
//
//   - GET /api/proxy-pools/harvester — status + saved config + history.
//   - POST /api/proxy-pools/harvester — {action: "start"|"stop"|
//     "configure", target, maxCandidates, loopMinutes, customFeeds}.
//
// Divergence from the reference: stopping does NOT zero the saved loop
// interval. The reference clears it, which would make the operator
// re-enter their loop setting after every stop; here the config survives
// a stop (the daemon itself is still off until started again).

const harvesterSettingsKey = "proxyHarvester"

// harvesterPoolStore adapts the pool table to the daemon's PoolStore.
type harvesterPoolStore struct {
	repo *db.Repo
}

// ListPools implements proxyharvester.PoolStore.
func (s harvesterPoolStore) ListPools(_ context.Context) ([]proxyharvester.ExistingPool, error) {
	pools, err := s.repo.ListProxyPools()
	if err != nil {
		return nil, err
	}
	out := make([]proxyharvester.ExistingPool, 0, len(pools))
	for _, p := range pools {
		var existing proxyharvester.ExistingPool
		if u, ok := p["proxyUrl"].(string); ok && strings.TrimSpace(u) != "" {
			existing.URLs = append(existing.URLs, u)
		}
		if urls, ok := p["urls"].([]any); ok {
			for _, u := range urls {
				if s, ok := u.(string); ok && strings.TrimSpace(s) != "" {
					existing.URLs = append(existing.URLs, s)
				}
			}
		}
		if e, ok := p["egressIp"].(string); ok {
			existing.EgressIP = e
		}
		out = append(out, existing)
	}
	return out, nil
}

// InsertPool implements proxyharvester.PoolStore: a live candidate becomes
// an active http pool named FreeProxy-<ip>_<port>[-<loc>], with testStatus
// working and its egress address recorded.
func (s harvesterPoolStore) InsertPool(_ context.Context, pool proxyharvester.NewPool) (string, error) {
	created, err := s.repo.InsertProxyPool(db.ProxyPoolData{
		Name:     pool.Name,
		ProxyURL: pool.ProxyURL,
		Type:     "http",
		EgressIP: pool.EgressIP,
		Loc:      pool.Loc,
	}, true)
	if err != nil {
		return "", err
	}
	id, _ := created["id"].(string)
	if id == "" {
		return "", fmt.Errorf("proxyharvester: inserted pool has no id")
	}
	if err := s.repo.SetProxyPoolStatus(id, "working", pool.LatencyMs); err != nil {
		return "", err
	}
	return id, nil
}

// loadHarvesterConfig reads the persisted harvester config from the
// settings store. A missing or unreadable entry means the defaults.
func loadHarvesterConfig(repo *db.Repo) proxyharvester.Config {
	if repo == nil {
		return proxyharvester.DefaultConfig()
	}
	raw, err := repo.GetSettingsRaw()
	if err != nil {
		return proxyharvester.DefaultConfig()
	}
	v, ok := raw[harvesterSettingsKey]
	if !ok {
		return proxyharvester.DefaultConfig()
	}
	encoded, err := json.Marshal(v)
	if err != nil {
		return proxyharvester.DefaultConfig()
	}
	var cfg proxyharvester.Config
	if err := json.Unmarshal(encoded, &cfg); err != nil {
		return proxyharvester.DefaultConfig()
	}
	return cfg.Normalized()
}

// saveHarvesterConfig persists the harvester config to the settings
// store. The daemon's running state is deliberately not stored here.
func saveHarvesterConfig(repo *db.Repo, cfg proxyharvester.Config) error {
	return repo.UpdateSettingsRaw(map[string]any{harvesterSettingsKey: map[string]any{
		"targetCount":         cfg.Target,
		"maxCandidates":       cfg.MaxCandidates,
		"loopIntervalMinutes": cfg.LoopMinutes,
		"customFeeds":         cfg.CustomFeeds,
	}})
}

// harvesterStatus merges the daemon's live snapshot with the persisted
// config, so the dashboard always shows the saved values (the daemon's
// in-memory config is stale once it stops).
func harvesterStatus(h *DashboardHandler) proxyharvester.Status {
	status := proxyharvester.Default.Status()
	if h.Repo != nil {
		saved := loadHarvesterConfig(h.Repo)
		status.TargetCount = saved.Target
		status.MaxCandidates = saved.MaxCandidates
		status.LoopIntervalMinutes = saved.LoopMinutes
		status.CustomFeeds = saved.CustomFeeds
	}
	if status.CustomFeeds == nil {
		status.CustomFeeds = []string{}
	}
	if status.History == nil {
		status.History = []proxyharvester.CycleRecord{}
	}
	return status
}

// harvesterStatusMap flattens a Status into the POST response shape
// (success/message alongside the status fields).
func harvesterStatusMap(status proxyharvester.Status) map[string]any {
	encoded, err := json.Marshal(status)
	if err != nil {
		return map[string]any{"running": status.Running}
	}
	var out map[string]any
	if err := json.Unmarshal(encoded, &out); err != nil {
		return map[string]any{"running": status.Running}
	}
	return out
}

// HandleGetProxyHarvester handles GET /api/proxy-pools/harvester.
func (h *DashboardHandler) HandleGetProxyHarvester(w http.ResponseWriter, r *http.Request) {
	handlerutil.WriteJSON(w, http.StatusOK, harvesterStatus(h))
}

// HandlePostProxyHarvester handles POST /api/proxy-pools/harvester.
// Body: {action: "start"|"stop"|"configure", target?, maxCandidates?,
// loopMinutes?, customFeeds?}. An absent action means "start", like the
// reference. Numeric fields left at zero keep the saved value, so a
// bare {"action":"start"} re-runs the last configuration.
func (h *DashboardHandler) HandlePostProxyHarvester(w http.ResponseWriter, r *http.Request) {
	if h.Repo == nil {
		handlerutil.WriteJSONError(w, http.StatusInternalServerError, "no repository")
		return
	}
	body, err := io.ReadAll(io.LimitReader(r.Body, 1<<20))
	if err != nil {
		handlerutil.WriteJSONError(w, http.StatusBadRequest, "failed to read body")
		return
	}
	defer r.Body.Close()

	var req struct {
		Action              string   `json:"action"`
		Target              int      `json:"target"`
		TargetCount         int      `json:"targetCount"`
		MaxCandidates       int      `json:"maxCandidates"`
		LoopMinutes         int      `json:"loopMinutes"`
		LoopIntervalMinutes int      `json:"loopIntervalMinutes"`
		CustomFeeds         []string `json:"customFeeds"`
	}
	if len(body) > 0 {
		if err := json.Unmarshal(body, &req); err != nil {
			handlerutil.WriteJSONError(w, http.StatusBadRequest, "invalid JSON")
			return
		}
	}
	action := strings.ToLower(strings.TrimSpace(req.Action))
	switch action {
	case "", "start", "stop", "configure":
	default:
		handlerutil.WriteJSONError(w, http.StatusBadRequest, "action must be \"start\", \"stop\" or \"configure\"")
		return
	}

	if action == "stop" {
		proxyharvester.Default.Stop()
		resp := harvesterStatusMap(harvesterStatus(h))
		resp["success"] = true
		resp["message"] = "Harvester stopped by operator."
		handlerutil.WriteJSON(w, http.StatusOK, resp)
		return
	}

	// start / configure: merge the request over the saved config, so a
	// field the caller did not send keeps its saved value.
	saved := loadHarvesterConfig(h.Repo)
	target := saved.Target
	if req.Target != 0 {
		target = req.Target
	} else if req.TargetCount != 0 {
		target = req.TargetCount
	}
	maxCandidates := saved.MaxCandidates
	if req.MaxCandidates != 0 {
		maxCandidates = req.MaxCandidates
	}
	loopMinutes := saved.LoopMinutes
	if req.LoopMinutes != 0 {
		loopMinutes = req.LoopMinutes
	} else if req.LoopIntervalMinutes != 0 {
		loopMinutes = req.LoopIntervalMinutes
	}
	customFeeds := saved.CustomFeeds
	if req.CustomFeeds != nil {
		customFeeds = req.CustomFeeds
	}
	cfg := proxyharvester.Config{
		Target:        target,
		MaxCandidates: maxCandidates,
		LoopMinutes:   loopMinutes,
		CustomFeeds:   customFeeds,
	}.Normalized()

	if err := saveHarvesterConfig(h.Repo, cfg); err != nil {
		handlerutil.WriteJSONError(w, http.StatusInternalServerError, "cannot save harvester config")
		return
	}

	if action == "configure" {
		if proxyharvester.Default.Status().Running {
			proxyharvester.Default.UpdateConfig(cfg)
		}
		resp := harvesterStatusMap(harvesterStatus(h))
		resp["success"] = true
		resp["message"] = "Harvester config saved."
		handlerutil.WriteJSON(w, http.StatusOK, resp)
		return
	}

	if err := proxyharvester.Default.Start(cfg, harvesterPoolStore{repo: h.Repo}); err != nil {
		handlerutil.WriteJSONError(w, http.StatusInternalServerError, err.Error())
		return
	}
	resp := harvesterStatusMap(harvesterStatus(h))
	resp["success"] = true
	message := fmt.Sprintf("Harvester started: target %d proxies (scanning up to %d candidates)", cfg.Target, cfg.MaxCandidates)
	if cfg.LoopMinutes > 0 {
		message += fmt.Sprintf(", looping every %dm", cfg.LoopMinutes)
	}
	message += ". Running in background."
	resp["message"] = message
	handlerutil.WriteJSON(w, http.StatusOK, resp)
}
