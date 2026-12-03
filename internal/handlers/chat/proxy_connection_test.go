// 9RouterX — derived from the work of https://github.com/yanstd888/ — port and modifications by the maintainers — https://t.me/aiclub_id
// ZRouterX — fork of 9RouterX by yanstd888 (https://github.com/yanstd888/9routerx), maintained by zaiyin (https://github.com/zaiyin/zrouterx)
package chat

import (
	"net/http"
	"strings"
	"testing"

	"zrouterx/proxy/internal/db"
)

func TestGetClientForConnection_ProxyPool(t *testing.T) {
	database, cleanup := setupChatTestDB(t)
	defer cleanup()

	if _, err := database.Exec(`CREATE TABLE IF NOT EXISTS proxyPools (
		id TEXT PRIMARY KEY,
		isActive INTEGER DEFAULT 1,
		testStatus TEXT,
		data TEXT NOT NULL,
		createdAt TEXT NOT NULL,
		updatedAt TEXT NOT NULL
	);`); err != nil {
		t.Fatalf("failed to create proxyPools table: %v", err)
	}

	repo := db.NewRepo(database)
	pool, err := repo.InsertProxyPool(db.ProxyPoolData{
		Name:     "sg-proxy",
		ProxyURL: "http://user:pass@proxy.example.com:8080",
		Type:     "http",
	})
	if err != nil {
		t.Fatalf("failed to insert proxy pool: %v", err)
	}

	poolID := pool["id"].(string)

	h := &ChatHandler{
		Client: &http.Client{},
		Repo:   repo,
	}

	connData := &ConnectionData{
		ProxyPoolID: poolID,
	}

	client, err := h.GetClientForConnection(connData)
	if err != nil {
		t.Fatalf("client for connection: %v", err)
	}
	if client == nil {
		t.Fatal("expected non-nil client")
	}
	if client == h.Client {
		t.Fatal("expected new client with custom proxy transport, got default client")
	}

	transport, ok := client.Transport.(*http.Transport)
	if !ok || transport == nil {
		t.Fatal("expected *http.Transport")
	}

	req, _ := http.NewRequest("GET", "https://api.openai.com/v1/models", nil)
	proxyURL, err := transport.Proxy(req)
	if err != nil {
		t.Fatalf("proxy resolve error: %v", err)
	}
	if proxyURL == nil || proxyURL.String() != "http://user:pass@proxy.example.com:8080" {
		t.Errorf("expected proxy URL http://user:pass@proxy.example.com:8080, got %v", proxyURL)
	}
}

// A Vercel relay pasted into a pool declared "http" must never be dialed as a
// CONNECT proxy: that answers "malformed HTTP status code". It gets a client
// whose transport moves the dial to the relay instead.
func TestGetClientForConnection_RelayPoolDeclaredAsHTTP(t *testing.T) {
	database, cleanup := setupChatTestDB(t)
	defer cleanup()

	if _, err := database.Exec(`CREATE TABLE IF NOT EXISTS proxyPools (
		id TEXT PRIMARY KEY,
		isActive INTEGER DEFAULT 1,
		testStatus TEXT,
		data TEXT NOT NULL,
		createdAt TEXT NOT NULL,
		updatedAt TEXT NOT NULL
	);`); err != nil {
		t.Fatalf("failed to create proxyPools table: %v", err)
	}

	repo := db.NewRepo(database)
	pool, err := repo.InsertProxyPool(db.ProxyPoolData{
		Name:        "vercel-relay",
		ProxyURL:    "https://relay-deploy.vercel.app",
		Type:        "http",
		StrictProxy: true,
	})
	if err != nil {
		t.Fatalf("failed to insert proxy pool: %v", err)
	}

	plain := &http.Client{}
	h := &ChatHandler{Client: plain, Repo: repo}

	client, err := h.GetClientForConnection(&ConnectionData{ProxyPoolID: pool["id"].(string)})
	if err != nil {
		t.Fatalf("client for connection: %v", err)
	}
	if client == plain {
		t.Fatal("a relay pool must not hand out the plain client: the request would leave from the operator's IP")
	}
	// It must not be a CONNECT tunnel either — that is what answered
	// "malformed HTTP status code".
	if tr, ok := client.Transport.(*http.Transport); ok && tr.Proxy != nil {
		t.Error("a relay pool must not be dialed with http.ProxyURL")
	}
}

// A pool that cannot serve traffic degrades to the direct client when the
// assignment is lax, and keeps failing closed when it is strict. The lax
// half is the fix for the opencode 502: a strategy pointing at an inactive
// pool answered "proxy pool ... is assigned but inactive" without ever
// trying direct. The strict half is the #4333 contract: a strict pool must
// never publish the operator's real IP.
func TestGetClientForConnection_UnusablePoolFallsBackToDirect(t *testing.T) {
	repo := setupProxyPools(t)
	h := &ChatHandler{Client: &http.Client{}, Repo: repo}

	mustPool := func(t *testing.T, data db.ProxyPoolData, active ...bool) string {
		t.Helper()
		pool, err := repo.InsertProxyPool(data, active...)
		if err != nil {
			t.Fatalf("insert proxy pool: %v", err)
		}
		id, _ := pool["id"].(string)
		return id
	}

	laxInactive := mustPool(t, db.ProxyPoolData{Name: "dead-lax", ProxyURL: "http://127.0.0.1:1", Type: "http"}, false)
	strictInactive := mustPool(t, db.ProxyPoolData{Name: "dead-strict", ProxyURL: "http://127.0.0.1:1", Type: "http", StrictProxy: true}, false)
	laxNoURL := mustPool(t, db.ProxyPoolData{Name: "no-url-lax", Type: "http"})
	strictNoURL := mustPool(t, db.ProxyPoolData{Name: "no-url-strict", Type: "http", StrictProxy: true})
	laxBadURL := mustPool(t, db.ProxyPoolData{Name: "bad-url-lax", ProxyURL: "://nonsense", Type: "http"})
	strictBadURL := mustPool(t, db.ProxyPoolData{Name: "bad-url-strict", ProxyURL: "://nonsense", Type: "http", StrictProxy: true})

	tests := []struct {
		name       string
		connData   ConnectionData
		wantErr    string // substring of the error, "" means no error
		wantDirect bool
	}{
		{name: "lax inactive pool falls back to direct", connData: ConnectionData{ProxyPoolID: laxInactive}, wantDirect: true},
		{name: "strict inactive pool still fails", connData: ConnectionData{ProxyPoolID: strictInactive}, wantErr: "is assigned but inactive"},
		{name: "lax inactive pool with strict connection still fails", connData: ConnectionData{ProxyPoolID: laxInactive, StrictProxy: true}, wantErr: "is assigned but inactive"},
		{name: "lax pool not found falls back to direct", connData: ConnectionData{ProxyPoolID: "does-not-exist"}, wantDirect: true},
		{name: "strict pool not found still fails", connData: ConnectionData{ProxyPoolID: "does-not-exist", StrictProxy: true}, wantErr: "is assigned but does not exist"},
		{name: "lax pool with no url falls back to direct", connData: ConnectionData{ProxyPoolID: laxNoURL}, wantDirect: true},
		{name: "strict pool with no url still fails", connData: ConnectionData{ProxyPoolID: strictNoURL}, wantErr: "is assigned but carries no url"},
		{name: "lax pool with unparseable url falls back to direct", connData: ConnectionData{ProxyPoolID: laxBadURL}, wantDirect: true},
		{name: "strict pool with unparseable url still fails", connData: ConnectionData{ProxyPoolID: strictBadURL}, wantErr: "has an unparseable url"},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			connData := tt.connData
			client, err := h.GetClientForConnection(&connData)
			if tt.wantErr != "" {
				if err == nil {
					t.Fatalf("expected error containing %q, got client %v", tt.wantErr, client)
				}
				if !strings.Contains(err.Error(), tt.wantErr) {
					t.Errorf("error = %v, want it to contain %q", err, tt.wantErr)
				}
				return
			}
			if err != nil {
				t.Fatalf("a lax unusable pool must fall back to direct: %v", err)
			}
			if !tt.wantDirect {
				return
			}
			if client != h.Client {
				t.Error("a lax unusable pool must get the shared direct client")
			}
			// The binding is cleared so the attempt is logged and treated
			// as direct downstream (egress, strict marking, relay).
			if connData.ProxyPoolID != "" {
				t.Errorf("ProxyPoolID = %q, want it cleared on direct fallback", connData.ProxyPoolID)
			}
		})
	}
}

// End to end for the reported failure: a no-auth provider (opencode) with the
// Vercel relay assigned as its pool. Before the fix the relay was dialed with
// http.ProxyURL and answered "malformed HTTP status code"; now the request must
// leave through the relay via x-relay-target / x-relay-path instead.
func TestRelayPoolAssignedToNoAuthProviderUsesRelayHeaders(t *testing.T) {
	database, cleanup := setupChatTestDB(t)
	defer cleanup()

	if _, err := database.Exec(`CREATE TABLE IF NOT EXISTS proxyPools (
		id TEXT PRIMARY KEY,
		isActive INTEGER DEFAULT 1,
		testStatus TEXT,
		data TEXT NOT NULL,
		createdAt TEXT NOT NULL,
		updatedAt TEXT NOT NULL
	);`); err != nil {
		t.Fatalf("failed to create proxyPools table: %v", err)
	}
	if _, err := database.Exec(`CREATE TABLE IF NOT EXISTS settings (
		id INTEGER PRIMARY KEY,
		data TEXT NOT NULL
	);`); err != nil {
		t.Fatalf("failed to create settings table: %v", err)
	}

	repo := db.NewRepo(database)
	pool, err := repo.InsertProxyPool(db.ProxyPoolData{
		Name:        "proxy",
		ProxyURL:    "https://relay-deploy.vercel.app",
		Type:        "http",
		StrictProxy: true,
	})
	if err != nil {
		t.Fatalf("failed to insert proxy pool: %v", err)
	}
	poolID := pool["id"].(string)

	settingsJSON := `{"providerStrategies":{"opencode":{"proxyPoolId":"` + poolID + `"}}}`
	if _, err := database.Exec(`INSERT OR REPLACE INTO settings (id, data) VALUES (1, ?)`, settingsJSON); err != nil {
		t.Fatalf("failed to seed settings: %v", err)
	}

	h := NewChatHandler(repo)

	_, connData, err := h.getBestConnection("opencode", "", nil, "mimo-v2.5-free")
	if err != nil {
		t.Fatalf("getBestConnection: %v", err)
	}
	if connData.ProxyPoolID != poolID {
		t.Fatalf("expected the assigned pool %s on the no-auth connection, got %q", poolID, connData.ProxyPoolID)
	}

	client, err := h.GetClientForConnection(connData)
	if err != nil {
		t.Fatalf("GetClientForConnection: %v", err)
	}
	if client == h.Client {
		t.Fatal("relay pool must not hand out the plain client: the request would leave from the operator's IP")
	}

	cfg, err := h.getProviderConfig("opencode", connData)
	if err != nil {
		t.Fatalf("getProviderConfig: %v", err)
	}
	// The provider keeps its own endpoint. A relay host here is what made every
	// executor's hand-built URL land on the relay's root.
	if want := "https://opencode.ai/inference/openai/v1/chat/completions"; cfg.BaseURL != want {
		t.Errorf("BaseURL = %q, want the provider endpoint %q", cfg.BaseURL, want)
	}
	if cfg.RelayURL != "https://relay-deploy.vercel.app" {
		t.Errorf("RelayURL = %q, want the assigned relay", cfg.RelayURL)
	}
}
