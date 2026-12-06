// 9RouterX — all source code port and modification by https://github.com/yanstd888/ — https://t.me/aiclub_id
// ZRouterX — fork of 9RouterX by yanstd888 (https://github.com/yanstd888/9routerx), maintained by zaiyin (https://github.com/zaiyin/zrouterx)
package dashboard

import (
	json "encoding/json/v2"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"zrouterx/proxy/internal/db"
)

// Fixture: two pools and four connections. conn-top pins poolA from the
// top-level proxyPoolId, conn-psd from providerSpecificData.proxyPoolId,
// conn-other pins poolB, conn-free pins nothing.
func setupPoolBindingsFixture(t *testing.T) (*db.Repo, func(), string, string) {
	t.Helper()
	repo, cleanup := setupTestDB(t)

	if _, err := repo.RawDB().Exec(`CREATE TABLE IF NOT EXISTS proxyPools (
		id TEXT PRIMARY KEY,
		isActive INTEGER DEFAULT 1,
		testStatus TEXT,
		data TEXT NOT NULL,
		createdAt TEXT NOT NULL,
		updatedAt TEXT NOT NULL
	);`); err != nil {
		cleanup()
		t.Fatalf("create proxyPools: %v", err)
	}

	poolA, err := repo.InsertProxyPool(db.ProxyPoolData{
		Name: "bound-pool", ProxyURL: "http://172.17.0.1:8001", Type: "http",
	})
	if err != nil {
		cleanup()
		t.Fatalf("insert poolA: %v", err)
	}
	poolB, err := repo.InsertProxyPool(db.ProxyPoolData{
		Name: "other-pool", ProxyURL: "http://172.17.0.1:8002", Type: "http",
	})
	if err != nil {
		cleanup()
		t.Fatalf("insert poolB: %v", err)
	}
	poolAID, _ := poolA["id"].(string)
	poolBID, _ := poolB["id"].(string)

	seed := []struct {
		id, provider, name, data string
	}{
		{"conn-top", "dahl", "Key 1", `{"proxyPoolId":"` + poolAID + `"}`},
		{"conn-psd", "dahl", "Key 2", `{"providerSpecificData":{"proxyPoolId":"` + poolAID + `"}}`},
		{"conn-other", "glm", "Key 3", `{"proxyPoolId":"` + poolBID + `"}`},
		{"conn-free", "glm", "Key 4", `{}`},
	}
	for _, s := range seed {
		if err := repo.CreateProviderConnectionFull(s.id, s.provider, "apikey", s.name, nil, s.data); err != nil {
			cleanup()
			t.Fatalf("seed %s: %v", s.id, err)
		}
	}
	return repo, cleanup, poolAID, poolBID
}

type bindingsResponse struct {
	Pool struct {
		ID   string `json:"id"`
		Name string `json:"name"`
	} `json:"pool"`
	Connections []struct {
		ID       string `json:"id"`
		Provider string `json:"provider"`
		Name     string `json:"name"`
		IsActive bool   `json:"isActive"`
		Source   string `json:"source"`
	} `json:"connections"`
	Strategies        []string `json:"strategies"`
	RotatingProviders []struct {
		Provider string `json:"provider"`
		Strategy string `json:"strategy"`
	} `json:"rotatingProviders"`
	BoundConnectionCount int `json:"boundConnectionCount"`
}

func getPoolBindings(t *testing.T, router http.Handler, poolID string) bindingsResponse {
	t.Helper()
	req := httptest.NewRequest(http.MethodGet, "/api/proxy-pools/"+poolID+"/bindings", nil)
	rec := httptest.NewRecorder()
	router.ServeHTTP(rec, req)
	if rec.Code != http.StatusOK {
		t.Fatalf("GET bindings = %d, want 200: %s", rec.Code, rec.Body.String())
	}
	var body bindingsResponse
	if err := json.Unmarshal(rec.Body.Bytes(), &body); err != nil {
		t.Fatalf("decode bindings: %v", err)
	}
	return body
}

func TestProxyPoolBindings_GetListsAllBindingKinds(t *testing.T) {
	repo, cleanup, poolA, _ := setupPoolBindingsFixture(t)
	defer cleanup()
	router := setupTestRouter(repo)

	body := getPoolBindings(t, router, poolA)
	if body.Pool.ID != poolA || body.Pool.Name != "bound-pool" {
		t.Fatalf("pool = %+v, want id %s name bound-pool", body.Pool, poolA)
	}
	if len(body.Connections) != 2 {
		t.Fatalf("connections = %d, want 2", len(body.Connections))
	}
	sources := map[string]string{}
	for _, c := range body.Connections {
		sources[c.ID] = c.Source
	}
	if sources["conn-top"] != "proxyPoolId" {
		t.Errorf("conn-top source = %q, want proxyPoolId", sources["conn-top"])
	}
	if sources["conn-psd"] != "providerSpecificData.proxyPoolId" {
		t.Errorf("conn-psd source = %q, want providerSpecificData.proxyPoolId", sources["conn-psd"])
	}
	if len(body.Strategies) != 0 || len(body.RotatingProviders) != 0 {
		t.Errorf("strategies/rotating = %v/%v, want both empty", body.Strategies, body.RotatingProviders)
	}
	if body.BoundConnectionCount != 2 {
		t.Errorf("boundConnectionCount = %d, want 2", body.BoundConnectionCount)
	}
}

func TestProxyPoolBindings_GetIncludesStrategyAndRotation(t *testing.T) {
	repo, cleanup, poolA, poolB := setupPoolBindingsFixture(t)
	defer cleanup()

	// opencode pins poolA and rotates: the pin counts once, rotation adds
	// nothing to a pool that already counts.
	if err := repo.SetProviderStrategy("opencode", db.ProviderStrategy{
		ProxyPoolID: poolA, RotateStrategy: "round-robin",
	}); err != nil {
		t.Fatalf("seed provider strategy: %v", err)
	}
	router := setupTestRouter(repo)

	body := getPoolBindings(t, router, poolA)
	if len(body.Strategies) != 1 || body.Strategies[0] != "opencode" {
		t.Errorf("strategies = %v, want [opencode]", body.Strategies)
	}
	if len(body.RotatingProviders) != 1 || body.RotatingProviders[0].Provider != "opencode" ||
		body.RotatingProviders[0].Strategy != "round-robin" {
		t.Errorf("rotatingProviders = %+v, want [{opencode round-robin}]", body.RotatingProviders)
	}
	// 2 pinned connections + 1 strategy pin; rotation fills only empty pools.
	if body.BoundConnectionCount != 3 {
		t.Errorf("boundConnectionCount = %d, want 3", body.BoundConnectionCount)
	}

	// poolB has one account pinned (conn-other); rotation adds nothing to a
	// pool that already counts.
	other := getPoolBindings(t, router, poolB)
	if len(other.Connections) != 1 || other.Connections[0].ID != "conn-other" {
		t.Errorf("poolB connections = %+v, want [conn-other]", other.Connections)
	}
	if len(other.RotatingProviders) != 1 || other.RotatingProviders[0].Provider != "opencode" {
		t.Errorf("poolB rotatingProviders = %+v, want [opencode]", other.RotatingProviders)
	}
	if other.BoundConnectionCount != 1 {
		t.Errorf("poolB boundConnectionCount = %d, want 1 (pinned account)", other.BoundConnectionCount)
	}

	// A third pool with nothing pinned reads bound by rotation alone.
	poolC, err := repo.InsertProxyPool(db.ProxyPoolData{
		Name: "spare-pool", ProxyURL: "http://172.17.0.1:8003", Type: "http",
	})
	if err != nil {
		t.Fatalf("insert poolC: %v", err)
	}
	spare := getPoolBindings(t, router, poolC["id"].(string))
	if len(spare.Connections) != 0 {
		t.Errorf("poolC connections = %d, want 0", len(spare.Connections))
	}
	if len(spare.RotatingProviders) != 1 || spare.RotatingProviders[0].Provider != "opencode" {
		t.Errorf("poolC rotatingProviders = %+v, want [opencode]", spare.RotatingProviders)
	}
	if spare.BoundConnectionCount != 1 {
		t.Errorf("poolC boundConnectionCount = %d, want 1 (rotation only)", spare.BoundConnectionCount)
	}
}

func TestProxyPoolBindings_GetUnknownPool404(t *testing.T) {
	repo, cleanup, _, _ := setupPoolBindingsFixture(t)
	defer cleanup()
	router := setupTestRouter(repo)

	req := httptest.NewRequest(http.MethodGet, "/api/proxy-pools/no-such-pool/bindings", nil)
	rec := httptest.NewRecorder()
	router.ServeHTTP(rec, req)
	if rec.Code != http.StatusNotFound {
		t.Fatalf("GET unknown bindings = %d, want 404: %s", rec.Code, rec.Body.String())
	}
}

func postPoolUnbind(t *testing.T, router http.Handler, poolID, payload string) (int, map[string]any) {
	t.Helper()
	var body *strings.Reader
	if payload == "" {
		body = strings.NewReader("")
	} else {
		body = strings.NewReader(payload)
	}
	req := httptest.NewRequest(http.MethodPost, "/api/proxy-pools/"+poolID+"/unbind", body)
	rec := httptest.NewRecorder()
	router.ServeHTTP(rec, req)
	var decoded map[string]any
	_ = json.Unmarshal(rec.Body.Bytes(), &decoded)
	return rec.Code, decoded
}

func connectionData(t *testing.T, repo *db.Repo, id string) string {
	t.Helper()
	conn, err := repo.GetProviderConnectionByID(id)
	if err != nil || conn == nil {
		t.Fatalf("read %s: conn=%v err=%v", id, conn, err)
	}
	return conn.Data
}

func TestProxyPoolBindings_UnbindAll(t *testing.T) {
	repo, cleanup, poolA, poolB := setupPoolBindingsFixture(t)
	defer cleanup()
	router := setupTestRouter(repo)

	code, resp := postPoolUnbind(t, router, poolA, "")
	if code != http.StatusOK {
		t.Fatalf("POST unbind = %d, want 200: %v", code, resp)
	}
	if got, _ := resp["unbound"].(float64); got != 2 {
		t.Errorf("unbound = %v, want 2", resp["unbound"])
	}
	// Both pool-id locations are cleared on both rows.
	for _, id := range []string{"conn-top", "conn-psd"} {
		if data := connectionData(t, repo, id); strings.Contains(data, poolA) {
			t.Errorf("%s still references poolA: %s", id, data)
		}
	}
	// The account on the other pool is untouched.
	if data := connectionData(t, repo, "conn-other"); !strings.Contains(data, poolB) {
		t.Errorf("conn-other lost its poolB binding: %s", data)
	}
	// The count drops to zero, so the pool is deletable now — the flow the
	// modal exists for.
	body := getPoolBindings(t, router, poolA)
	if body.BoundConnectionCount != 0 || len(body.Connections) != 0 {
		t.Errorf("after unbind: bound=%d connections=%d, want 0/0",
			body.BoundConnectionCount, len(body.Connections))
	}
	req := httptest.NewRequest(http.MethodDelete, "/api/proxy-pools/"+poolA, nil)
	rec := httptest.NewRecorder()
	router.ServeHTTP(rec, req)
	if rec.Code != http.StatusOK {
		t.Fatalf("delete unbound pool = %d, want 200: %s", rec.Code, rec.Body.String())
	}
}

func TestProxyPoolBindings_UnbindSelectedOnly(t *testing.T) {
	repo, cleanup, poolA, _ := setupPoolBindingsFixture(t)
	defer cleanup()
	router := setupTestRouter(repo)

	code, resp := postPoolUnbind(t, router, poolA, `{"connectionIds":["conn-top"]}`)
	if code != http.StatusOK {
		t.Fatalf("POST unbind = %d, want 200: %v", code, resp)
	}
	if got, _ := resp["unbound"].(float64); got != 1 {
		t.Errorf("unbound = %v, want 1", resp["unbound"])
	}
	if data := connectionData(t, repo, "conn-top"); strings.Contains(data, poolA) {
		t.Errorf("conn-top still references poolA: %s", data)
	}
	if data := connectionData(t, repo, "conn-psd"); !strings.Contains(data, poolA) {
		t.Errorf("conn-psd lost its binding, want it kept: %s", data)
	}
	body := getPoolBindings(t, router, poolA)
	if body.BoundConnectionCount != 1 || len(body.Connections) != 1 {
		t.Errorf("after unbind: bound=%d connections=%d, want 1/1",
			body.BoundConnectionCount, len(body.Connections))
	}
}

func TestProxyPoolBindings_UnbindIgnoresForeignPin(t *testing.T) {
	repo, cleanup, poolA, poolB := setupPoolBindingsFixture(t)
	defer cleanup()
	router := setupTestRouter(repo)

	// conn-other pins poolB, not poolA; a bogus id pins nothing. Neither may
	// be touched by an unbind aimed at poolA.
	code, resp := postPoolUnbind(t, router, poolA, `{"connectionIds":["conn-other","no-such-id"]}`)
	if code != http.StatusOK {
		t.Fatalf("POST unbind = %d, want 200: %v", code, resp)
	}
	if got, _ := resp["unbound"].(float64); got != 0 {
		t.Errorf("unbound = %v, want 0", resp["unbound"])
	}
	if data := connectionData(t, repo, "conn-other"); !strings.Contains(data, poolB) {
		t.Errorf("conn-other lost its poolB binding: %s", data)
	}
}

func TestProxyPoolBindings_UnbindKeepsStrategyPin(t *testing.T) {
	repo, cleanup, poolA, _ := setupPoolBindingsFixture(t)
	defer cleanup()
	if err := repo.SetProviderStrategy("opencode", db.ProviderStrategy{ProxyPoolID: poolA}); err != nil {
		t.Fatalf("seed provider strategy: %v", err)
	}
	router := setupTestRouter(repo)

	code, resp := postPoolUnbind(t, router, poolA, "")
	if code != http.StatusOK {
		t.Fatalf("POST unbind = %d, want 200: %v", code, resp)
	}
	if got, _ := resp["unbound"].(float64); got != 2 {
		t.Errorf("unbound = %v, want 2", resp["unbound"])
	}
	// The strategy pin is settings, not connection state: unbind must not
	// touch it, so the pool still refuses deletion.
	body := getPoolBindings(t, router, poolA)
	if len(body.Strategies) != 1 || body.Strategies[0] != "opencode" {
		t.Errorf("strategies = %v, want [opencode] after unbind", body.Strategies)
	}
	if body.BoundConnectionCount != 1 {
		t.Errorf("boundConnectionCount = %d, want 1 (strategy pin remains)", body.BoundConnectionCount)
	}
	req := httptest.NewRequest(http.MethodDelete, "/api/proxy-pools/"+poolA, nil)
	rec := httptest.NewRecorder()
	router.ServeHTTP(rec, req)
	if rec.Code != http.StatusConflict {
		t.Fatalf("delete strategy-pinned pool = %d, want 409: %s", rec.Code, rec.Body.String())
	}
}

func TestProxyPoolBindings_UnbindUnknownPool404(t *testing.T) {
	repo, cleanup, _, _ := setupPoolBindingsFixture(t)
	defer cleanup()
	router := setupTestRouter(repo)

	code, _ := postPoolUnbind(t, router, "no-such-pool", "")
	if code != http.StatusNotFound {
		t.Fatalf("POST unbind unknown = %d, want 404", code)
	}
}
