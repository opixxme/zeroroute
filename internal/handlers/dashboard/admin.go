// 9RouterX — source port and modifications by https://github.com/yanstd888/ — https://t.me/aiclub_id
// ZRouterX — fork of 9RouterX by yanstd888 (https://github.com/yanstd888/9routerx), maintained by zaiyin (https://github.com/zaiyin/zrouterx)
package dashboard

import (
	"bytes"
	"encoding/json"
	"io"
	"net/http"
	"strings"
	"time"

	"zrouterx/proxy/internal/auth"
	"zrouterx/proxy/internal/handlerutil"
	"zrouterx/proxy/internal/ipguard"
	"zrouterx/proxy/internal/log"
)

// Admin spam/abuse + security center endpoints (9Router Pro Priorities 5
// and 14 port). All of them live in the session-auth group, so only an
// operator inside the dashboard can call them. The IP blocklist they manage
// is enforced on the public engine endpoints, never on the dashboard login
// itself — an operator who blocks their own address can always get back in
// and unblock it.

// guardStore returns the process-wide IP guard, or writes a 503 and reports
// false when no server has installed one (a handler mounted outside a boot).
func guardStore(w http.ResponseWriter) (*ipguard.Store, bool) {
	store := ipguard.Default()
	if store == nil {
		handlerutil.WriteJSONError(w, http.StatusServiceUnavailable, "IP guard is not running in this process")
		return nil, false
	}
	return store, true
}

// HandleAdminIPRanking serves GET /api/admin/ip-ranking: the heaviest
// callers since the process started, most requests first. The ranking is
// in-memory by design — a restart resets it — and the page says so.
func (h *DashboardHandler) HandleAdminIPRanking(w http.ResponseWriter, r *http.Request) {
	store, ok := guardStore(w)
	if !ok {
		return
	}
	handlerutil.WriteJSON(w, http.StatusOK, store.Ranking(50))
}

// HandleAdminListBlocklist serves GET /api/admin/ip-blocklist.
func (h *DashboardHandler) HandleAdminListBlocklist(w http.ResponseWriter, r *http.Request) {
	store, ok := guardStore(w)
	if !ok {
		return
	}
	handlerutil.WriteJSON(w, http.StatusOK, store.ListBlocked())
}

// adminBlockRequest is the POST /api/admin/ip-blocklist body.
type adminBlockRequest struct {
	IP     string `json:"ip"`
	Reason string `json:"reason"`
}

// HandleAdminBlockIP serves POST /api/admin/ip-blocklist. A blocked IP is
// refused with 403 on every public LLM endpoint before any provider call.
// Loopback, unspecified and unparseable addresses are refused with 400:
// blocking them would refuse the gateway's own traffic or traffic whose
// origin is not an IP at all.
func (h *DashboardHandler) HandleAdminBlockIP(w http.ResponseWriter, r *http.Request) {
	store, ok := guardStore(w)
	if !ok {
		return
	}
	bodyBytes, err := io.ReadAll(r.Body)
	if err != nil {
		handlerutil.WriteJSONError(w, http.StatusBadRequest, "failed to read body")
		return
	}
	defer func() { _ = r.Body.Close() }()
	var body adminBlockRequest
	if len(bytes.TrimSpace(bodyBytes)) == 0 || json.Unmarshal(bodyBytes, &body) != nil {
		handlerutil.WriteJSONError(w, http.StatusBadRequest, "invalid JSON: expected {\"ip\": ..., \"reason\": ...}")
		return
	}
	ip := strings.TrimSpace(body.IP)
	if ip == "" {
		handlerutil.WriteJSONError(w, http.StatusBadRequest, "missing ip")
		return
	}
	if err := ipguard.ValidateBlockIP(ip); err != nil {
		handlerutil.WriteJSONError(w, http.StatusBadRequest, err.Error())
		return
	}
	if err := store.Block(ip, strings.TrimSpace(body.Reason), "dashboard"); err != nil {
		handlerutil.WriteJSONError(w, http.StatusInternalServerError, err.Error())
		return
	}
	for _, b := range store.ListBlocked() {
		if b.IP == ip {
			handlerutil.WriteJSON(w, http.StatusOK, b)
			return
		}
	}
	handlerutil.WriteJSONError(w, http.StatusInternalServerError, "blocked IP was not stored")
}

// HandleAdminUnblockIP serves DELETE /api/admin/ip-blocklist/{ip}.
func (h *DashboardHandler) HandleAdminUnblockIP(w http.ResponseWriter, r *http.Request) {
	store, ok := guardStore(w)
	if !ok {
		return
	}
	ip := strings.TrimSpace(getURLParam(r, "ip"))
	if ip == "" {
		handlerutil.WriteJSONError(w, http.StatusBadRequest, "missing ip")
		return
	}
	wasBlocked, err := store.Unblock(ip)
	if err != nil {
		handlerutil.WriteJSONError(w, http.StatusInternalServerError, err.Error())
		return
	}
	if !wasBlocked {
		handlerutil.WriteJSONError(w, http.StatusNotFound, "IP is not blocked")
		return
	}
	handlerutil.WriteJSON(w, http.StatusOK, map[string]any{"success": true, "ip": ip})
}

// HandleAdminLoginLockouts serves GET /api/admin/login-lockouts: every live
// login-failure bucket, most recently failed first.
func (h *DashboardHandler) HandleAdminLoginLockouts(w http.ResponseWriter, r *http.Request) {
	handlerutil.WriteJSON(w, http.StatusOK, auth.ListLoginLockouts())
}

// HandleAdminUnlockLoginIP serves POST /api/admin/login-lockouts/{ip}/unlock:
// lift one login lock immediately. Only an operator inside the dashboard
// can call it; the login path itself never unlocks.
func (h *DashboardHandler) HandleAdminUnlockLoginIP(w http.ResponseWriter, r *http.Request) {
	ip := strings.TrimSpace(getURLParam(r, "ip"))
	if ip == "" {
		handlerutil.WriteJSONError(w, http.StatusBadRequest, "missing ip")
		return
	}
	if !auth.UnlockLoginIP(ip) {
		handlerutil.WriteJSONError(w, http.StatusNotFound, "no login lockout for this IP")
		return
	}
	handlerutil.WriteJSON(w, http.StatusOK, map[string]any{"success": true, "ip": ip})
}

// HandleAdminRevokeSessions serves POST /api/admin/sessions/revoke:
// invalidate every dashboard session issued at or before now, including the
// caller's own — the operator logs back in right after, since a fresh token
// is signed above the floor. The floor is persisted like logout does, so a
// restart does not resurrect the revoked tokens.
func (h *DashboardHandler) HandleAdminRevokeSessions(w http.ResponseWriter, r *http.Request) {
	floor := auth.RevokeSessionsAt(time.Now())
	if err := h.Repo.UpdateSettingsRaw(map[string]any{"sessionRevokedBefore": floor}); err != nil {
		log.Warn("auth", "admin revoke could not persist the session revocation floor", "error", err)
	}
	handlerutil.WriteJSON(w, http.StatusOK, map[string]any{"success": true, "revokedBefore": floor})
}
