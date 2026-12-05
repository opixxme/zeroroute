// 9RouterX — source port and modifications by https://github.com/yanstd888/ — https://t.me/aiclub_id
// ZRouterX — fork of 9RouterX by yanstd888 (https://github.com/yanstd888/9routerx), maintained by zaiyin (https://github.com/zaiyin/zrouterx)
package oauth

import (
	"io"
	"net/http"

	json "encoding/json/v2"

	"zrouterx/proxy/internal/handlerutil"
	lease "zrouterx/proxy/internal/proxy/oauth"
)

// MiniMax Code lease auth endpoints — port of the MIBP fork's
// /api/oauth/{provider}/lease-connect + lease-status (mhiqrambg/9router-mibp-version).
//
// A lease connection rides the MiniMax Code desktop app's sign-in: the broker
// owns refresh, the router stores no tokens at all (authType "mcode-lease"),
// and every request mints a short-lived access token from the broker. When
// the desktop app is not running, both endpoints fail with a plain message
// instead of hanging.

// leaseName is the connection name per site.
func leaseName(provider string) string {
	if provider == "minimax-code-global" {
		return "MiniMax Desktop (Lease, Global)"
	}
	return "MiniMax Desktop (Lease)"
}

// HandleMinimaxLeaseStatus handles GET /api/oauth/{provider}/lease-status.
// Read-only: it asks the broker whether it has a signed-in session, and
// never mints a token. Optional ?dataDir= overrides the desktop data dir.
func (h *OAuthHandler) HandleMinimaxLeaseStatus(w http.ResponseWriter, r *http.Request) {
	provider := r.PathValue("provider")
	if _, ok := miniMaxCodeSiteFor(provider); !ok {
		handlerutil.WriteJSONError(w, http.StatusBadRequest, "unsupported provider for MiniMax lease")
		return
	}
	dataDir := lease.ResolveMcodeDataDir(r.URL.Query().Get("dataDir"))
	st, err := lease.RequestLeaseStatus(r.Context(), dataDir)
	if err != nil {
		handlerutil.WriteJSONError(w, http.StatusBadGateway, err.Error())
		return
	}
	handlerutil.WriteJSON(w, http.StatusOK, map[string]any{
		"ok":          true,
		"provider":    provider,
		"dataDir":     dataDir,
		"status":      st.Status,
		"generation":  st.Generation,
		"expiresAtMs": st.ExpiresAtMs,
	})
}

// HandleMinimaxLeaseConnect handles POST /api/oauth/{provider}/lease-connect.
// It validates the lease first (a status probe against the broker), then
// creates — or returns the existing — lease connection for that provider +
// data dir. Idempotent: reconnecting never piles up a second row.
// Body: {"dataDir"?}.
func (h *OAuthHandler) HandleMinimaxLeaseConnect(w http.ResponseWriter, r *http.Request) {
	provider := r.PathValue("provider")
	if _, ok := miniMaxCodeSiteFor(provider); !ok {
		handlerutil.WriteJSONError(w, http.StatusBadRequest, "unsupported provider for MiniMax lease")
		return
	}
	var body struct {
		DataDir string `json:"dataDir"`
	}
	if raw, err := io.ReadAll(io.LimitReader(r.Body, 1<<20)); err == nil && len(raw) > 0 {
		_ = json.Unmarshal(raw, &body)
	}
	dataDir := lease.ResolveMcodeDataDir(body.DataDir)

	// Validate the lease first: a connection to a broker that is not
	// running would fail every request with a confusing upstream 401.
	if _, err := lease.RequestLeaseStatus(r.Context(), dataDir); err != nil {
		handlerutil.WriteJSONError(w, http.StatusBadGateway, err.Error())
		return
	}
	if h.Repo == nil || h.Repo.RawDB() == nil {
		handlerutil.WriteJSONError(w, http.StatusInternalServerError, "no database repository available")
		return
	}

	// Idempotency: one lease connection per provider + data dir.
	rows, err := h.Repo.RawDB().Query(
		"SELECT id, name, data FROM providerConnections WHERE provider = ? AND authType = 'mcode-lease'", provider)
	if err == nil {
		defer rows.Close()
		for rows.Next() {
			var id, name, rawData string
			if err := rows.Scan(&id, &name, &rawData); err != nil {
				continue
			}
			var connMap map[string]any
			if json.Unmarshal([]byte(rawData), &connMap) != nil {
				continue
			}
			psd, _ := connMap["providerSpecificData"].(map[string]any)
			if psd != nil {
				if dir, _ := psd["mcodeDataDir"].(string); dir == dataDir {
					handlerutil.WriteJSON(w, http.StatusOK, map[string]any{
						"ok": true, "id": id, "name": name, "existing": true, "dataDir": dataDir,
					})
					return
				}
			}
		}
	}

	id := provider + "-lease-" + shortHash(dataDir)
	name := leaseName(provider)
	dataMap := map[string]any{
		"providerSpecificData": map[string]any{
			"authMethod":   "lease",
			"mcodeDataDir": dataDir,
		},
	}
	raw, _ := json.Marshal(dataMap)
	now := currentTimestamp()
	priority := 1
	if h.Repo != nil {
		priority = h.Repo.ResolveDefaultPriority(provider)
	}
	_, err = h.Repo.RawDB().Exec(
		"INSERT INTO providerConnections (id, provider, authType, name, priority, isActive, data, createdAt, updatedAt) VALUES (?, ?, 'mcode-lease', ?, ?, 1, ?, ?, ?)",
		id, provider, name, priority, string(raw), now, now)
	if err != nil {
		// A concurrent connect may have inserted the same id first;
		// re-reading keeps the endpoint idempotent instead of 500ing.
		var existing string
		if qerr := h.Repo.RawDB().QueryRow("SELECT id FROM providerConnections WHERE id = ?", id).Scan(&existing); qerr == nil {
			handlerutil.WriteJSON(w, http.StatusOK, map[string]any{
				"ok": true, "id": existing, "name": name, "existing": true, "dataDir": dataDir,
			})
			return
		}
		handlerutil.WriteJSONError(w, http.StatusInternalServerError, err.Error())
		return
	}
	handlerutil.WriteJSON(w, http.StatusOK, map[string]any{
		"ok": true, "id": id, "name": name, "existing": false, "dataDir": dataDir,
	})
}
