// 9RouterX — this file is part of a port maintained by https://github.com/yanstd888/ — https://t.me/aiclub_id
// ZRouterX — fork of 9RouterX by yanstd888 (https://github.com/yanstd888/9routerx), maintained by zaiyin (https://github.com/zaiyin/zrouterx)
package dashboard

import (
	"bytes"
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"github.com/go-chi/chi/v5"
	"zrouterx/proxy/internal/proxyharvester"
)

// harvesterFixture boots a handler with a proxyPools table, and swaps the
// process-wide harvester daemon for one whose network seams are fakes, so
// no test ever fetches a real feed.
func harvesterFixture(t *testing.T, body string, results map[string]proxyharvester.ProbeResult) (chi.Router, *proxyharvester.Daemon, func()) {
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
		t.Fatalf("create proxyPools: %v", err)
	}
	feed := &harvesterTestFetcher{bodies: map[string]string{}}
	for _, u := range proxyharvester.DefaultFeeds {
		feed.bodies[u] = body
	}
	alive := map[string]bool{}
	for _, c := range proxyharvester.ParseCandidates(body) {
		alive[c] = true
	}
	daemon := proxyharvester.NewDaemon(feed, &harvesterTestDialer{alive: alive}, &harvesterTestProber{results: results})
	previous := proxyharvester.Default
	proxyharvester.SetDefault(daemon)
	h := NewDashboardHandler(repo)
	router := chi.NewRouter()
	RegisterRoutes(router, h)
	return router, daemon, func() {
		daemon.Stop()
		proxyharvester.SetDefault(previous)
		cleanup()
	}
}

type harvesterTestFetcher struct {
	bodies map[string]string
}

func (f *harvesterTestFetcher) Fetch(_ context.Context, feedURL string) (string, error) {
	return f.bodies[feedURL], nil
}

type harvesterTestDialer struct {
	alive map[string]bool
}

func (f *harvesterTestDialer) Alive(_ context.Context, hostPort string) bool {
	return f.alive[hostPort]
}

type harvesterTestProber struct {
	results map[string]proxyharvester.ProbeResult
}

func (f *harvesterTestProber) Probe(_ context.Context, hostPort string) (proxyharvester.ProbeResult, error) {
	if res, ok := f.results[hostPort]; ok {
		return res, nil
	}
	return proxyharvester.ProbeResult{}, errHarvesterTestDead
}

type harvesterTestError string

func (e harvesterTestError) Error() string { return string(e) }

const errHarvesterTestDead = harvesterTestError("dead")

func postHarvester(t *testing.T, router chi.Router, body string) *httptest.ResponseRecorder {
	t.Helper()
	req := httptest.NewRequest(http.MethodPost, "/api/proxy-pools/harvester", bytes.NewReader([]byte(body)))
	rec := httptest.NewRecorder()
	router.ServeHTTP(rec, req)
	return rec
}

func getHarvester(t *testing.T, router chi.Router) map[string]any {
	t.Helper()
	req := httptest.NewRequest(http.MethodGet, "/api/proxy-pools/harvester", nil)
	rec := httptest.NewRecorder()
	router.ServeHTTP(rec, req)
	if rec.Code != http.StatusOK {
		t.Fatalf("GET harvester: %d %s", rec.Code, rec.Body.String())
	}
	var status map[string]any
	if err := json.Unmarshal(rec.Body.Bytes(), &status); err != nil {
		t.Fatalf("GET harvester: unmarshal: %v", err)
	}
	return status
}

func waitHarvesterAdded(t *testing.T, router chi.Router, want int) map[string]any {
	t.Helper()
	deadline := time.Now().Add(5 * time.Second)
	for time.Now().Before(deadline) {
		status := getHarvester(t, router)
		if added, _ := status["lastAdded"].(float64); int(added) == want {
			return status
		}
		time.Sleep(20 * time.Millisecond)
	}
	t.Fatalf("harvester did not reach lastAdded=%d within timeout", want)
	return nil
}

func TestHandleGetProxyHarvester_Defaults(t *testing.T) {
	router, _, cleanup := harvesterFixture(t, "", nil)
	defer cleanup()
	status := getHarvester(t, router)
	if status["running"] != false {
		t.Errorf("running = %v, want false", status["running"])
	}
	if status["targetCount"] != float64(5) {
		t.Errorf("targetCount = %v, want 5", status["targetCount"])
	}
	if status["maxCandidates"] != float64(1000) {
		t.Errorf("maxCandidates = %v, want 1000", status["maxCandidates"])
	}
	if status["builtInFeedsCount"] != float64(len(proxyharvester.DefaultFeeds)) {
		t.Errorf("builtInFeedsCount = %v, want %d", status["builtInFeedsCount"], len(proxyharvester.DefaultFeeds))
	}
	if feeds, _ := status["customFeeds"].([]any); feeds == nil {
		t.Errorf("customFeeds = %v, want []", status["customFeeds"])
	}
	if history, _ := status["history"].([]any); history == nil {
		t.Errorf("history = %v, want []", status["history"])
	}
}

func TestHandlePostProxyHarvester_ConfigurePersists(t *testing.T) {
	router, _, cleanup := harvesterFixture(t, "", nil)
	defer cleanup()
	rec := postHarvester(t, router, `{"action":"configure","target":25,"maxCandidates":2000,"loopMinutes":30,"customFeeds":["https://example.com/list.txt","ftp://example.com/nope"]}`)
	if rec.Code != http.StatusOK {
		t.Fatalf("POST configure: %d %s", rec.Code, rec.Body.String())
	}
	status := getHarvester(t, router)
	if status["targetCount"] != float64(25) {
		t.Errorf("targetCount = %v, want 25", status["targetCount"])
	}
	if status["maxCandidates"] != float64(2000) {
		t.Errorf("maxCandidates = %v, want 2000", status["maxCandidates"])
	}
	if status["loopIntervalMinutes"] != float64(30) {
		t.Errorf("loopIntervalMinutes = %v, want 30", status["loopIntervalMinutes"])
	}
	feeds, _ := status["customFeeds"].([]any)
	if len(feeds) != 1 || feeds[0] != "https://example.com/list.txt" {
		t.Errorf("customFeeds = %v, want only the https feed", feeds)
	}
	if status["running"] != false {
		t.Errorf("running = %v after configure, want false (configure must not start)", status["running"])
	}
}

func TestHandlePostProxyHarvester_StartImportsLivePools(t *testing.T) {
	body := "1.1.1.1:8080\n2.2.2.2:8080\n"
	results := map[string]proxyharvester.ProbeResult{
		"1.1.1.1:8080": {OK: true, EgressIP: "203.0.113.1", Loc: "US"},
		"2.2.2.2:8080": {OK: true, EgressIP: "203.0.113.2", Loc: "ID"},
	}
	router, _, cleanup := harvesterFixture(t, body, results)
	defer cleanup()
	rec := postHarvester(t, router, `{"action":"start","target":5}`)
	if rec.Code != http.StatusOK {
		t.Fatalf("POST start: %d %s", rec.Code, rec.Body.String())
	}
	status := waitHarvesterAdded(t, router, 2)
	if status["running"] != false {
		t.Errorf("running = %v after one-shot cycle, want false", status["running"])
	}
	// The imported pools are real rows: list them and check name, status
	// and the recorded egress address.
	req := httptest.NewRequest(http.MethodGet, "/api/proxy-pools", nil)
	rec = httptest.NewRecorder()
	router.ServeHTTP(rec, req)
	if rec.Code != http.StatusOK {
		t.Fatalf("GET proxy-pools: %d %s", rec.Code, rec.Body.String())
	}
	var listed struct {
		Pools []map[string]any `json:"proxyPools"`
	}
	if err := json.Unmarshal(rec.Body.Bytes(), &listed); err != nil {
		t.Fatalf("GET proxy-pools: unmarshal: %v", err)
	}
	pools := listed.Pools
	names := map[string]map[string]any{}
	for _, p := range pools {
		if name, _ := p["name"].(string); strings.HasPrefix(name, "FreeProxy-") {
			names[name] = p
		}
	}
	if len(names) != 2 {
		t.Fatalf("harvested pools = %v, want 2 FreeProxy- pools", names)
	}
	for _, want := range []struct{ name, egress, loc string }{
		{"FreeProxy-1.1.1.1_8080-[US]", "203.0.113.1", "US"},
		{"FreeProxy-2.2.2.2_8080-[ID]", "203.0.113.2", "ID"},
	} {
		p, ok := names[want.name]
		if !ok {
			t.Errorf("missing pool %q", want.name)
			continue
		}
		if p["testStatus"] != "working" {
			t.Errorf("pool %q testStatus = %v, want working", want.name, p["testStatus"])
		}
		if p["isActive"] != true {
			t.Errorf("pool %q isActive = %v, want true", want.name, p["isActive"])
		}
		if p["egressIp"] != want.egress {
			t.Errorf("pool %q egressIp = %v, want %q", want.name, p["egressIp"], want.egress)
		}
		if p["loc"] != want.loc {
			t.Errorf("pool %q loc = %v, want %q", want.name, p["loc"], want.loc)
		}
	}
}

func TestHandlePostProxyHarvester_StopAndBadAction(t *testing.T) {
	body := "1.1.1.1:8080\n"
	results := map[string]proxyharvester.ProbeResult{
		"1.1.1.1:8080": {OK: true, EgressIP: "203.0.113.1"},
	}
	router, daemon, cleanup := harvesterFixture(t, body, results)
	defer cleanup()
	// Stop on an idle daemon is a no-op success.
	rec := postHarvester(t, router, `{"action":"stop"}`)
	if rec.Code != http.StatusOK {
		t.Fatalf("POST stop: %d %s", rec.Code, rec.Body.String())
	}
	var stopped map[string]any
	_ = json.Unmarshal(rec.Body.Bytes(), &stopped)
	if stopped["running"] != false || stopped["success"] != true {
		t.Errorf("POST stop = %v, want running=false success=true", stopped)
	}
	// An unknown action is a 400.
	rec = postHarvester(t, router, `{"action":"explode"}`)
	if rec.Code != http.StatusBadRequest {
		t.Errorf("POST bad action: %d, want 400", rec.Code)
	}
	// A start with an out-of-range target is clamped, not rejected.
	rec = postHarvester(t, router, `{"action":"start","target":9999}`)
	if rec.Code != http.StatusOK {
		t.Fatalf("POST start clamped: %d %s", rec.Code, rec.Body.String())
	}
	waitHarvesterAdded(t, router, 1)
	status := getHarvester(t, router)
	if status["targetCount"] != float64(500) {
		t.Errorf("targetCount = %v, want 500 (clamped)", status["targetCount"])
	}
	daemon.Stop()
}

func TestHandlePostProxyHarvester_BareStartReusesSavedConfig(t *testing.T) {
	body := "1.1.1.1:8080\n"
	results := map[string]proxyharvester.ProbeResult{
		"1.1.1.1:8080": {OK: true, EgressIP: "203.0.113.1"},
	}
	router, _, cleanup := harvesterFixture(t, body, results)
	defer cleanup()
	if rec := postHarvester(t, router, `{"action":"configure","target":7}`); rec.Code != http.StatusOK {
		t.Fatalf("POST configure: %d %s", rec.Code, rec.Body.String())
	}
	if rec := postHarvester(t, router, `{"action":"start"}`); rec.Code != http.StatusOK {
		t.Fatalf("POST bare start: %d %s", rec.Code, rec.Body.String())
	}
	status := waitHarvesterAdded(t, router, 1)
	if status["targetCount"] != float64(7) {
		t.Errorf("targetCount = %v, want 7 (saved config reused)", status["targetCount"])
	}
}
