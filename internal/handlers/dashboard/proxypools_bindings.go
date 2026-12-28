// 9RouterX — source port and modifications by https://github.com/yanstd888/ — https://t.me/aiclub_id
// ZRouterX — fork of 9RouterX by yanstd888 (https://github.com/yanstd888/9routerx), maintained by zaiyin (https://github.com/zaiyin/zrouterx)
package dashboard

import (
	"bytes"
	json "encoding/json/v2"
	"io"
	"net/http"
	"sort"

	"zrouterx/proxy/internal/db"
	"zrouterx/proxy/internal/handlerutil"
	"zrouterx/proxy/internal/providers"
)

// poolBindingConnection is one account pinned to a pool, as the bindings
// endpoint reports it. Source names the data-JSON location the pin was read
// from — the same two locations countProxyPoolBindings checks.
type poolBindingConnection struct {
	ID       string `json:"id"`
	Provider string `json:"provider"`
	Name     string `json:"name"`
	IsActive bool   `json:"isActive"`
	Source   string `json:"source"`
}

// poolRotatingProvider is a NoAuth provider whose rotate strategy draws from
// every active pool, which is why a pool reads bound with no account pinned.
type poolRotatingProvider struct {
	Provider string `json:"provider"`
	Strategy string `json:"strategy"`
}

type proxyPoolBindingsResponse struct {
	Pool struct {
		ID   string `json:"id"`
		Name string `json:"name"`
	} `json:"pool"`
	Connections          []poolBindingConnection `json:"connections"`
	Strategies           []string                `json:"strategies"`
	RotatingProviders    []poolRotatingProvider  `json:"rotatingProviders"`
	BoundConnectionCount int                     `json:"boundConnectionCount"`
}

// boundPoolID reads the pool a connection pins, mirroring
// countProxyPoolBindings exactly: the top-level proxyPoolId first, then the
// providerSpecificData copy. The second return names where it was found.
func boundPoolID(data string) (string, string) {
	var dataMap map[string]any
	if data != "" {
		_ = json.Unmarshal([]byte(data), &dataMap)
	}
	if poolID := handlerutil.GetString(dataMap, "proxyPoolId"); poolID != "" {
		return poolID, "proxyPoolId"
	}
	if psd, ok := dataMap["providerSpecificData"].(map[string]any); ok {
		if poolID := handlerutil.GetString(psd, "proxyPoolId"); poolID != "" {
			return poolID, "providerSpecificData.proxyPoolId"
		}
	}
	return "", ""
}

// poolBindingDetails splits the bound count for one pool into its parts: the
// pinned connections, the provider strategies pinning it, and the NoAuth
// providers whose rotation draws from every active pool. The counting rules
// are the ones in countProxyPoolBindings; this only exposes the rows behind
// the number, so the two can never disagree about what counts.
func (h *DashboardHandler) poolBindingDetails(poolID string) (conns []poolBindingConnection, strategies []string, rotating []poolRotatingProvider) {
	conns = []poolBindingConnection{}
	strategies = []string{}
	rotating = []poolRotatingProvider{}

	all, _ := h.Repo.GetProviderConnections("", false)
	for _, c := range all {
		if c == nil {
			continue
		}
		pinned, source := boundPoolID(c.Data)
		if pinned != poolID {
			continue
		}
		name := ""
		if c.Name != nil {
			name = *c.Name
		} else if c.Email != nil {
			name = *c.Email
		}
		conns = append(conns, poolBindingConnection{
			ID: c.ID, Provider: c.Provider, Name: name,
			IsActive: c.IsActive == 1, Source: source,
		})
	}
	sort.Slice(conns, func(i, j int) bool {
		if conns[i].Provider != conns[j].Provider {
			return conns[i].Provider < conns[j].Provider
		}
		return conns[i].Name < conns[j].Name
	})

	if h.Repo == nil {
		return conns, strategies, rotating
	}
	settings, err := h.Repo.GetSettings()
	if err != nil || settings == nil {
		return conns, strategies, rotating
	}
	for provider, strat := range settings.ProviderStrategies {
		if strat.ProxyPoolID != "" && strat.ProxyPoolID != "__none__" && strat.ProxyPoolID == poolID {
			strategies = append(strategies, provider)
		}
		if db.IsProxyPoolRotation(strat.ProxyRotateStrategy) && providers.IsNoAuthProvider(provider) {
			rotating = append(rotating, poolRotatingProvider{Provider: provider, Strategy: strat.ProxyRotateStrategy})
		}
	}
	sort.Strings(strategies)
	sort.Slice(rotating, func(i, j int) bool { return rotating[i].Provider < rotating[j].Provider })
	return conns, strategies, rotating
}

// HandleGetProxyPoolBindings handles GET /api/proxy-pools/{id}/bindings.
func (h *DashboardHandler) HandleGetProxyPoolBindings(w http.ResponseWriter, r *http.Request) {
	id := getURLParam(r, "id")
	if id == "" {
		handlerutil.WriteJSONError(w, http.StatusBadRequest, "missing proxy pool id")
		return
	}
	pool, err := h.Repo.GetProxyPool(id)
	if err != nil || pool == nil {
		handlerutil.WriteJSONError(w, http.StatusNotFound, "proxy pool not found")
		return
	}

	conns, strategies, rotating := h.poolBindingDetails(id)
	if !pool.IsActive {
		// Rotation only draws from active pools, so it cannot bind this one.
		rotating = []poolRotatingProvider{}
	}

	var resp proxyPoolBindingsResponse
	resp.Pool.ID = pool.ID
	resp.Pool.Name = pool.Name
	resp.Connections = conns
	resp.Strategies = strategies
	resp.RotatingProviders = rotating
	resp.BoundConnectionCount = h.countProxyPoolBindings()[id]
	handlerutil.WriteJSON(w, http.StatusOK, resp)
}

// unbindConnectionProxyPool clears the proxy-pool binding of one connection
// through the same update the connection edit modal performs: the row is
// re-read, both pool-id locations are stripped from its data, and the row is
// written back with UpdateProviderConnection, with the same audit entry the
// PUT handler records. Strategy pins and rotation are settings, not
// connection state, so they are deliberately untouched here.
func (h *DashboardHandler) unbindConnectionProxyPool(r *http.Request, id string) error {
	existing, err := h.Repo.GetProviderConnectionByID(id)
	if err != nil {
		return err
	}
	if existing == nil {
		return nil
	}
	dataMap := make(map[string]any)
	if existing.Data != "" {
		_ = json.Unmarshal([]byte(existing.Data), &dataMap)
	}
	stripProxyPoolBinding(dataMap)
	dataStr, err := json.Marshal(dataMap)
	if err != nil {
		return err
	}
	name := ""
	if existing.Name != nil {
		name = *existing.Name
	}
	h.recordAudit(r, AuditActionUpdateConnection, id, connectionAuditState(existing),
		map[string]any{"fields": []string{"proxyPoolId"}})
	return h.Repo.UpdateProviderConnection(id, name, existing.Priority, existing.IsActive == 1, string(dataStr))
}

// HandleUnbindProxyPool handles POST /api/proxy-pools/{id}/unbind.
//
// An optional {connectionIds} body limits the unbind to those accounts; an
// empty body unbinds every account pinned to this pool. An id that does not
// pin this pool is ignored — it is never unbound from a pool it does not use.
func (h *DashboardHandler) HandleUnbindProxyPool(w http.ResponseWriter, r *http.Request) {
	id := getURLParam(r, "id")
	if id == "" {
		handlerutil.WriteJSONError(w, http.StatusBadRequest, "missing proxy pool id")
		return
	}
	pool, err := h.Repo.GetProxyPool(id)
	if err != nil || pool == nil {
		handlerutil.WriteJSONError(w, http.StatusNotFound, "proxy pool not found")
		return
	}

	bodyBytes, err := io.ReadAll(r.Body)
	if err != nil {
		handlerutil.WriteJSONError(w, http.StatusBadRequest, "failed to read body")
		return
	}
	defer func() { _ = r.Body.Close() }()

	// The body is optional: empty means "unbind every account pinned to
	// this pool". A present body must be valid JSON.
	var body struct {
		ConnectionIDs []string `json:"connectionIds"`
	}
	if len(bytes.TrimSpace(bodyBytes)) > 0 {
		if err := json.Unmarshal(bodyBytes, &body); err != nil {
			handlerutil.WriteJSONError(w, http.StatusBadRequest, "invalid JSON")
			return
		}
	}

	wanted := make(map[string]bool, len(body.ConnectionIDs))
	for _, cid := range body.ConnectionIDs {
		wanted[cid] = true
	}
	conns, _, _ := h.poolBindingDetails(id)
	unbound := []string{}
	for _, c := range conns {
		if len(wanted) > 0 && !wanted[c.ID] {
			continue
		}
		if err := h.unbindConnectionProxyPool(r, c.ID); err != nil {
			handlerutil.WriteJSONError(w, http.StatusInternalServerError, err.Error())
			return
		}
		unbound = append(unbound, c.ID)
	}

	handlerutil.WriteJSON(w, http.StatusOK, map[string]any{
		"unbound":              len(unbound),
		"unboundIds":           unbound,
		"boundConnectionCount": h.countProxyPoolBindings()[id],
	})
}
