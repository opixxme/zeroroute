// 9RouterX — this file is part of a port maintained by https://github.com/yanstd888/ — https://t.me/aiclub_id
// ZRouterX — fork of 9RouterX by yanstd888 (https://github.com/yanstd888/9routerx), maintained by zaiyin (https://github.com/zaiyin/zrouterx)
package dashboard

import (
	"context"
	"encoding/json"
	"fmt"
	"io"
	"log"
	"net/http"
	"strings"

	"zrouterx/proxy/internal/db"
	"zrouterx/proxy/internal/handlerutil"
	"zrouterx/proxy/internal/opencodedaemon"
)

// OpenCode CLI daemon endpoints — port of the serenhope fork's singleton
// `opencode serve` daemon (open-sse/utils/opencodeCliRunner.js). The
// gateway owns one long-lived server on 127.0.0.1:8772 (OPENCODE_DAEMON_PORT)
// and the opencode-server lane uses it whenever no explicit server URL is
// configured. The daemon is OFF by default and off across restarts unless
// the operator left it enabled: only the configuration (enabled / port)
// is persisted in the settings store, under the `opencodeDaemon` key; the
// running state is in-memory.
//
//   - GET /api/opencode-daemon — status + saved config.
//   - POST /api/opencode-daemon — {action: "start"|"stop"|"restart"|
//     "configure", enabled?, port?}.
//
// The daemon holds ~310 MB RSS while it runs (the CLI + its language
// servers); the dashboard says so, and stopping it frees the memory.

const opencodeDaemonSettingsKey = "opencodeDaemon"

// loadOpencodeDaemonConfig reads the persisted daemon config from the
// settings store. A missing or unreadable entry means the defaults
// (disabled, port 8772).
func loadOpencodeDaemonConfig(repo *db.Repo) opencodedaemon.Config {
	if repo == nil {
		return opencodedaemon.DefaultConfig()
	}
	raw, err := repo.GetSettingsRaw()
	if err != nil {
		return opencodedaemon.DefaultConfig()
	}
	v, ok := raw[opencodeDaemonSettingsKey]
	if !ok {
		return opencodedaemon.DefaultConfig()
	}
	encoded, err := json.Marshal(v)
	if err != nil {
		return opencodedaemon.DefaultConfig()
	}
	var cfg opencodedaemon.Config
	if err := json.Unmarshal(encoded, &cfg); err != nil {
		return opencodedaemon.DefaultConfig()
	}
	return cfg.Normalized()
}

// saveOpencodeDaemonConfig persists the daemon config to the settings
// store. The running state is deliberately not stored here.
func saveOpencodeDaemonConfig(repo *db.Repo, cfg opencodedaemon.Config) error {
	return repo.UpdateSettingsRaw(map[string]any{opencodeDaemonSettingsKey: map[string]any{
		"enabled": cfg.Enabled,
		"port":    cfg.Port,
	}})
}

// opencodeDaemonStatus merges the daemon's live snapshot with the persisted
// config, so the dashboard always shows the saved values.
func opencodeDaemonStatus(h *DashboardHandler) opencodedaemon.Status {
	status := opencodedaemon.Default.Status()
	if h.Repo != nil {
		saved := loadOpencodeDaemonConfig(h.Repo)
		status.Enabled = saved.Enabled
		status.Port = saved.Port
		status.URL = saved.URL()
	}
	return status
}

func opencodeDaemonStatusMap(status opencodedaemon.Status) map[string]any {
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

// MaybeStartOpencodeDaemon re-starts the daemon at gateway boot when the
// operator left it enabled. A missing binary fails soft (logged, lane
// unaffected): the lane falls back to the manual server URL.
func MaybeStartOpencodeDaemon(ctx context.Context, repo *db.Repo) {
	if repo == nil {
		return
	}
	cfg := loadOpencodeDaemonConfig(repo)
	if !cfg.Enabled {
		return
	}
	if err := opencodedaemon.Default.Configure(ctx, cfg); err != nil {
		log.Printf("opencode daemon: auto-start failed (lane falls back to manual URL): %v", err)
	}
}

// HandleGetOpencodeDaemon handles GET /api/opencode-daemon.
func (h *DashboardHandler) HandleGetOpencodeDaemon(w http.ResponseWriter, r *http.Request) {
	handlerutil.WriteJSON(w, http.StatusOK, opencodeDaemonStatus(h))
}

// HandlePostOpencodeDaemon handles POST /api/opencode-daemon.
// Body: {action: "start"|"stop"|"restart"|"configure", enabled?, port?}.
// "start" persists enabled=true and spawns the daemon; "stop" persists
// enabled=false and terminates it; "restart" respawns it; "configure"
// only saves (and applies) the config.
func (h *DashboardHandler) HandlePostOpencodeDaemon(w http.ResponseWriter, r *http.Request) {
	if h.Repo == nil {
		handlerutil.WriteJSONError(w, http.StatusInternalServerError, "no repository")
		return
	}
	body, err := io.ReadAll(io.LimitReader(r.Body, 1<<20))
	if err != nil {
		handlerutil.WriteJSONError(w, http.StatusBadRequest, "failed to read body")
		return
	}
	defer func() { _ = r.Body.Close() }()

	var req struct {
		Action  string `json:"action"`
		Enabled *bool  `json:"enabled"`
		Port    int    `json:"port"`
	}
	if len(body) > 0 {
		if err := json.Unmarshal(body, &req); err != nil {
			handlerutil.WriteJSONError(w, http.StatusBadRequest, "invalid JSON")
			return
		}
	}
	action := strings.ToLower(strings.TrimSpace(req.Action))
	switch action {
	case "", "start", "stop", "restart", "configure":
	default:
		handlerutil.WriteJSONError(w, http.StatusBadRequest, "action must be \"start\", \"stop\", \"restart\" or \"configure\"")
		return
	}

	saved := loadOpencodeDaemonConfig(h.Repo)
	cfg := saved
	if req.Enabled != nil {
		cfg.Enabled = *req.Enabled
	}
	if req.Port != 0 {
		cfg.Port = req.Port
	}
	cfg = cfg.Normalized()

	respond := func(message string) {
		resp := opencodeDaemonStatusMap(opencodeDaemonStatus(h))
		resp["success"] = true
		resp["message"] = message
		handlerutil.WriteJSON(w, http.StatusOK, resp)
	}

	switch action {
	case "stop":
		opencodedaemon.Default.Stop()
		cfg.Enabled = false
		if err := saveOpencodeDaemonConfig(h.Repo, cfg); err != nil {
			handlerutil.WriteJSONError(w, http.StatusInternalServerError, "cannot save daemon config")
			return
		}
		respond("OpenCode daemon stopped.")
		return
	case "restart":
		opencodedaemon.Default.UpdateConfig(saved)
		if _, err := opencodedaemon.Default.Restart(r.Context()); err != nil {
			handlerutil.WriteJSONError(w, http.StatusInternalServerError, err.Error())
			return
		}
		respond(fmt.Sprintf("OpenCode daemon restarted on %s.", opencodedaemon.Default.Status().URL))
		return
	}

	// start / configure: persist first, then apply.
	if action == "start" {
		cfg.Enabled = true
	}
	if err := saveOpencodeDaemonConfig(h.Repo, cfg); err != nil {
		handlerutil.WriteJSONError(w, http.StatusInternalServerError, "cannot save daemon config")
		return
	}
	if action == "configure" {
		if err := opencodedaemon.Default.Configure(r.Context(), cfg); err != nil {
			handlerutil.WriteJSONError(w, http.StatusInternalServerError, err.Error())
			return
		}
		respond("OpenCode daemon config saved.")
		return
	}
	opencodedaemon.Default.UpdateConfig(cfg)
	if _, err := opencodedaemon.Default.Start(r.Context()); err != nil {
		handlerutil.WriteJSONError(w, http.StatusInternalServerError, err.Error())
		return
	}
	respond(fmt.Sprintf("OpenCode daemon started on %s. It holds ~310 MB RSS while running; stop it when not in use.", opencodedaemon.Default.Status().URL))
}
