// 9RouterX — ported & modified by https://github.com/yanstd888/ — https://t.me/aiclub_id
// ZRouterX — fork of 9RouterX by yanstd888 (https://github.com/yanstd888/9routerx), maintained by zaiyin (https://github.com/zaiyin/zrouterx)
package dashboard

import (
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/go-chi/chi/v5"

	"zrouterx/proxy/internal/db"
)

// setupTestRouterForZCodeBonus mounts the dashboard routes (including
// /api/providers/glm/bonus) on a chi router backed by the given repo.
func setupTestRouterForZCodeBonus(repo *db.Repo) chi.Router {
	r := chi.NewRouter()
	h := NewDashboardHandler(repo)
	RegisterRoutes(r, h)
	return r
}

// zcodeBonusFake is an httptest stand-in for https://zcode.z.ai. The test
// drives its answers through the preview/claim fields and reads back what
// the gateway sent (headers, claim body) from the captured fields.
type zcodeBonusFake struct {
	previewStatus int
	previewBody   map[string]any
	claimStatus   int
	claimBody     map[string]any

	lastPreviewAuth     string
	lastPreviewUA       string
	lastPreviewDevice   string
	lastPreviewAppVer   string
	lastPreviewPlatform string
	lastClaimAuth       string
	lastClaimDevice     string
	lastClaimPlanID     string
	lastClaimCaptcha    string
	previewHits         int
	claimHits           int
}

func newZCodeBonusFake() *zcodeBonusFake {
	return &zcodeBonusFake{
		previewStatus: http.StatusOK,
		previewBody: map[string]any{
			"code": 0,
			"data": map[string]any{
				"plans": []any{
					map[string]any{
						"plan_id": "weekend-build", "name": "ZCODE WEEKEND BUILD",
						"description": "Weekend grant", "priority": float64(10),
						"status": "available", "grant_units": float64(5000000),
						"starts_at": float64(1793548800), "ends_at": "2026-11-04T15:59:59Z",
					},
					map[string]any{
						"id": "trust-build", "title": "Trust Build",
						"grants": float64(1000),
					},
				},
			},
		},
		claimStatus: http.StatusOK,
		claimBody:   map[string]any{"code": 0, "msg": "ok", "data": map[string]any{"plan": map[string]any{"plan_id": "weekend-build"}}},
	}
}

func (f *zcodeBonusFake) handler(w http.ResponseWriter, r *http.Request) {
	w.Header().Set("Content-Type", "application/json")
	switch {
	case r.URL.Path == "/api/v1/zcode-plan/billing/preview":
		f.previewHits++
		f.lastPreviewAuth = r.Header.Get("Authorization")
		f.lastPreviewUA = r.Header.Get("User-Agent")
		f.lastPreviewDevice = r.Header.Get("X-Device-Mid")
		f.lastPreviewAppVer = r.Header.Get("X-ZCode-App-Version")
		f.lastPreviewPlatform = r.Header.Get("X-Platform")
		if r.URL.Query().Get("app_version") != "3.16.3" || r.URL.Query().Get("platform") != "linux-x64" {
			w.WriteHeader(http.StatusBadRequest)
			_ = json.NewEncoder(w).Encode(map[string]any{"code": 400, "msg": "bad query"})
			return
		}
		w.WriteHeader(f.previewStatus)
		_ = json.NewEncoder(w).Encode(f.previewBody)
	case r.URL.Path == "/api/v1/zcode-plan/billing/claim":
		f.claimHits++
		f.lastClaimAuth = r.Header.Get("Authorization")
		f.lastClaimDevice = r.Header.Get("X-Device-Mid")
		f.lastClaimCaptcha = r.Header.Get("X-Aliyun-Captcha-Verify-Param")
		var body map[string]any
		_ = json.NewDecoder(r.Body).Decode(&body)
		f.lastClaimPlanID, _ = body["plan_id"].(string)
		w.WriteHeader(f.claimStatus)
		_ = json.NewEncoder(w).Encode(f.claimBody)
	default:
		w.WriteHeader(http.StatusNotFound)
	}
}

func startZCodeBonusFake(t *testing.T, fake *zcodeBonusFake) *httptest.Server {
	t.Helper()
	srv := httptest.NewServer(http.HandlerFunc(fake.handler))
	t.Cleanup(srv.Close)
	orig := zcodeBillingOrigin
	zcodeBillingOrigin = srv.URL
	t.Cleanup(func() { zcodeBillingOrigin = orig })
	return srv
}

func createZCodeConn(t *testing.T, repo *db.Repo, id, provider, dataJSON string) {
	t.Helper()
	if err := repo.CreateProviderConnectionFull(id, provider, "oauth", "Test "+provider, nil, dataJSON); err != nil {
		t.Fatalf("failed to create connection: %v", err)
	}
}

const zcodeTestDeviceID = "11111111-2222-4333-8444-555555555555"

func zcodeConnData(token string) string {
	return fmt.Sprintf(`{"providerSpecificData":{"zcodeJwtToken":%q,"deviceId":%q}}`, token, zcodeTestDeviceID)
}

func TestParseZCodeBonusPlans(t *testing.T) {
	tests := []struct {
		name string
		data map[string]any
		want []zcodeBonusPlan
	}{
		{
			name: "plans win over previews and fields map with defaults",
			data: map[string]any{
				"plans": []any{
					map[string]any{"plan_id": "p1", "name": "Plan One", "description": "d", "priority": float64(3), "status": "claimed", "grants": float64(42), "starts_at": "2026-12-01T00:00:00Z", "ends_at": float64(1793807999)},
					map[string]any{"id": "p2", "title": "Plan Two", "grant_units": float64(7)},
				},
				"previews": []any{map[string]any{"plan_id": "ignored"}},
			},
			want: []zcodeBonusPlan{
				{PlanID: "p1", Name: "Plan One", Description: "d", Priority: 3, Status: "claimed", Grants: 42, StartsAt: "2026-12-01T00:00:00Z", EndsAt: "2026-11-04T15:59:59Z"},
				{PlanID: "p2", Name: "Plan Two", Priority: 0, Status: "available", Grants: 7},
			},
		},
		{
			name: "previews are used when plans is absent",
			data: map[string]any{
				"previews": []any{map[string]any{"plan_id": "pv1"}},
			},
			want: []zcodeBonusPlan{
				{PlanID: "pv1", Name: "pv1", Status: "available"},
			},
		},
		{
			name: "rows without an id are skipped and nil data yields no plans",
			data: map[string]any{"plans": []any{map[string]any{"name": "Nameless"}}},
			want: []zcodeBonusPlan{},
		},
		{
			name: "nil data yields no plans",
			data: nil,
			want: []zcodeBonusPlan{},
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			got := parseZCodeBonusPlans(tt.data)
			if len(got) != len(tt.want) {
				t.Fatalf("parseZCodeBonusPlans() = %d plans, want %d (%v)", len(got), len(tt.want), got)
			}
			for i, want := range tt.want {
				if got[i] != want {
					t.Errorf("plan %d = %+v, want %+v", i, got[i], want)
				}
			}
		})
	}
}

func TestZCodeBonusCode(t *testing.T) {
	if code, ok := zcodeBonusCode(float64(1003)); !ok || code != 1003 {
		t.Errorf("numeric code = %d,%v, want 1003,true", code, ok)
	}
	if code, ok := zcodeBonusCode("3007"); !ok || code != 3007 {
		t.Errorf("string code = %d,%v, want 3007,true", code, ok)
	}
	if _, ok := zcodeBonusCode(nil); ok {
		t.Errorf("nil code should not parse")
	}
	if _, ok := zcodeBonusCode("nope"); ok {
		t.Errorf("non-numeric code should not parse")
	}
}

func TestHandleGetZCodeBonus_SingleConnection(t *testing.T) {
	repo, cleanup := setupTestDB(t)
	defer cleanup()
	router := setupTestRouterForZCodeBonus(repo)
	createZCodeConn(t, repo, "zc-1", "zcode", zcodeConnData("jwt-1"))
	fake := newZCodeBonusFake()
	startZCodeBonusFake(t, fake)

	req := httptest.NewRequest(http.MethodGet, "/api/providers/glm/bonus?connectionId=zc-1", nil)
	w := httptest.NewRecorder()
	router.ServeHTTP(w, req)
	if w.Code != http.StatusOK {
		t.Fatalf("GET bonus status = %d, want 200 (body %s)", w.Code, w.Body.String())
	}
	var resp struct {
		OK                  bool `json:"ok"`
		HasConnectedAccount bool `json:"hasConnectedAccount"`
		Available           []struct {
			ConnectionID string           `json:"connectionId"`
			AccountName  string           `json:"accountName"`
			Plans        []zcodeBonusPlan `json:"plans"`
		} `json:"available"`
	}
	if err := json.Unmarshal(w.Body.Bytes(), &resp); err != nil {
		t.Fatalf("decode response: %v", err)
	}
	if !resp.OK || !resp.HasConnectedAccount || len(resp.Available) != 1 {
		t.Fatalf("response = %+v, want one available entry", resp)
	}
	entry := resp.Available[0]
	if entry.ConnectionID != "zc-1" || entry.AccountName != "Test zcode" {
		t.Errorf("entry = %+v, want connectionId zc-1 / accountName 'Test zcode'", entry)
	}
	if len(entry.Plans) != 2 {
		t.Fatalf("plans = %d, want 2", len(entry.Plans))
	}
	first := entry.Plans[0]
	if first.PlanID != "weekend-build" || first.Name != "ZCODE WEEKEND BUILD" || first.Grants != 5000000 || first.StartsAt != "2026-11-01T16:00:00Z" || first.EndsAt != "2026-11-04T15:59:59Z" {
		t.Errorf("first plan = %+v, want mapped weekend-build with epoch bounds normalised", first)
	}
	second := entry.Plans[1]
	if second.PlanID != "trust-build" || second.Name != "Trust Build" || second.Grants != 1000 || second.Status != "available" {
		t.Errorf("second plan = %+v, want id/title/grants fallback mapping", second)
	}
	// The ZCode client identity, not the gateway default, rides the request.
	if fake.lastPreviewAuth != "Bearer jwt-1" {
		t.Errorf("Authorization = %q, want Bearer jwt-1", fake.lastPreviewAuth)
	}
	if fake.lastPreviewUA != "ZCode/3.16.3" || fake.lastPreviewAppVer != "3.16.3" || fake.lastPreviewPlatform != "linux-x64" {
		t.Errorf("client headers = UA %q app-ver %q platform %q", fake.lastPreviewUA, fake.lastPreviewAppVer, fake.lastPreviewPlatform)
	}
	if fake.lastPreviewDevice != zcodeTestDeviceID {
		t.Errorf("X-Device-Mid = %q, want stored deviceId %q", fake.lastPreviewDevice, zcodeTestDeviceID)
	}
}

func TestHandleGetZCodeBonus_NoCampaign404(t *testing.T) {
	repo, cleanup := setupTestDB(t)
	defer cleanup()
	router := setupTestRouterForZCodeBonus(repo)
	createZCodeConn(t, repo, "zc-1", "zcode", zcodeConnData("jwt-1"))
	fake := newZCodeBonusFake()
	fake.previewStatus = http.StatusNotFound
	fake.previewBody = map[string]any{}
	startZCodeBonusFake(t, fake)

	// Single-connection mode: 200 with an empty entry, not an error.
	req := httptest.NewRequest(http.MethodGet, "/api/providers/glm/bonus?connectionId=zc-1", nil)
	w := httptest.NewRecorder()
	router.ServeHTTP(w, req)
	if w.Code != http.StatusOK {
		t.Fatalf("single-mode 404 preview status = %d, want 200", w.Code)
	}
	var single struct {
		OK        bool `json:"ok"`
		Available []struct {
			Plans   []zcodeBonusPlan `json:"plans"`
			Message string           `json:"message"`
		} `json:"available"`
		Message string `json:"message"`
	}
	if err := json.Unmarshal(w.Body.Bytes(), &single); err != nil {
		t.Fatalf("decode: %v", err)
	}
	if len(single.Available) != 1 || len(single.Available[0].Plans) != 0 || single.Available[0].Message == "" || single.Message == "" {
		t.Errorf("single-mode no-campaign = %+v, want one empty entry with message", single)
	}

	// Aggregated mode: the connection contributes no entry.
	req = httptest.NewRequest(http.MethodGet, "/api/providers/glm/bonus", nil)
	w = httptest.NewRecorder()
	router.ServeHTTP(w, req)
	if w.Code != http.StatusOK {
		t.Fatalf("aggregated 404 preview status = %d, want 200", w.Code)
	}
	var agg struct {
		Available []any  `json:"available"`
		Message   string `json:"message"`
	}
	if err := json.Unmarshal(w.Body.Bytes(), &agg); err != nil {
		t.Fatalf("decode: %v", err)
	}
	if len(agg.Available) != 0 || agg.Message == "" {
		t.Errorf("aggregated no-campaign = %+v, want empty available with message", agg)
	}
}

func TestHandleGetZCodeBonus_NoAccountAndBadConnection(t *testing.T) {
	repo, cleanup := setupTestDB(t)
	defer cleanup()
	router := setupTestRouterForZCodeBonus(repo)
	fake := newZCodeBonusFake()
	startZCodeBonusFake(t, fake)

	req := httptest.NewRequest(http.MethodGet, "/api/providers/glm/bonus", nil)
	w := httptest.NewRecorder()
	router.ServeHTTP(w, req)
	if w.Code != http.StatusOK {
		t.Fatalf("no-account status = %d, want 200", w.Code)
	}
	var resp struct {
		OK                  bool   `json:"ok"`
		HasConnectedAccount bool   `json:"hasConnectedAccount"`
		Plans               []any  `json:"plans"`
		Message             string `json:"message"`
	}
	if err := json.Unmarshal(w.Body.Bytes(), &resp); err != nil {
		t.Fatalf("decode: %v", err)
	}
	if !resp.OK || resp.HasConnectedAccount || resp.Message == "" {
		t.Errorf("no-account response = %+v", resp)
	}
	if fake.previewHits != 0 {
		t.Errorf("previewHits = %d, want 0 without accounts", fake.previewHits)
	}

	req = httptest.NewRequest(http.MethodGet, "/api/providers/glm/bonus?connectionId=missing", nil)
	w = httptest.NewRecorder()
	router.ServeHTTP(w, req)
	if w.Code != http.StatusNotFound {
		t.Errorf("unknown connection status = %d, want 404", w.Code)
	}

	createZCodeConn(t, repo, "ds-1", "deepseek", `{"apiKey":"k"}`)
	req = httptest.NewRequest(http.MethodGet, "/api/providers/glm/bonus?connectionId=ds-1", nil)
	w = httptest.NewRecorder()
	router.ServeHTTP(w, req)
	if w.Code != http.StatusBadRequest {
		t.Errorf("non-family connection status = %d, want 400", w.Code)
	}
}

func TestHandleGetZCodeBonus_PreviewErrorCode(t *testing.T) {
	repo, cleanup := setupTestDB(t)
	defer cleanup()
	router := setupTestRouterForZCodeBonus(repo)
	createZCodeConn(t, repo, "zc-1", "zcode", zcodeConnData("jwt-1"))
	fake := newZCodeBonusFake()
	fake.previewBody = map[string]any{"code": 5001, "msg": "token expired"}
	startZCodeBonusFake(t, fake)

	req := httptest.NewRequest(http.MethodGet, "/api/providers/glm/bonus?connectionId=zc-1", nil)
	w := httptest.NewRecorder()
	router.ServeHTTP(w, req)
	if w.Code != http.StatusBadGateway {
		t.Errorf("preview error-code status = %d, want 502 (body %s)", w.Code, w.Body.String())
	}
	if !strings.Contains(w.Body.String(), "token expired") {
		t.Errorf("preview error body = %s, want upstream message", w.Body.String())
	}
}

func TestHandleGetZCodeBonus_TokenPrecedenceAndDeviceFallback(t *testing.T) {
	repo, cleanup := setupTestDB(t)
	defer cleanup()
	router := setupTestRouterForZCodeBonus(repo)
	// zcodeJwtToken beats apiKey; no stored device id → deterministic UUID.
	createZCodeConn(t, repo, "zc-1", "zcode", `{"apiKey":"plain-key","providerSpecificData":{"zcodeJwtToken":"jwt-wins"}}`)
	fake := newZCodeBonusFake()
	startZCodeBonusFake(t, fake)

	req := httptest.NewRequest(http.MethodGet, "/api/providers/glm/bonus?connectionId=zc-1", nil)
	w := httptest.NewRecorder()
	router.ServeHTTP(w, req)
	if w.Code != http.StatusOK {
		t.Fatalf("status = %d, want 200 (body %s)", w.Code, w.Body.String())
	}
	if fake.lastPreviewAuth != "Bearer jwt-wins" {
		t.Errorf("Authorization = %q, want Bearer jwt-wins", fake.lastPreviewAuth)
	}
	if fake.lastPreviewDevice != zcodeDeviceMid("") {
		t.Errorf("X-Device-Mid = %q, want deterministic fallback %q", fake.lastPreviewDevice, zcodeDeviceMid(""))
	}
	if got := fake.lastPreviewDevice; len(got) != 36 || got[8] != '-' || got[14] != '4' {
		t.Errorf("X-Device-Mid = %q, want UUID v4 shape", got)
	}
}

func claimZCodeBonus(t *testing.T, router chi.Router, body string) *httptest.ResponseRecorder {
	t.Helper()
	req := httptest.NewRequest(http.MethodPost, "/api/providers/glm/bonus", strings.NewReader(body))
	req.Header.Set("Content-Type", "application/json")
	w := httptest.NewRecorder()
	router.ServeHTTP(w, req)
	return w
}

func TestHandleClaimZCodeBonus_Outcomes(t *testing.T) {
	tests := []struct {
		name       string
		claimBody  map[string]any
		wantOK     bool
		wantCode   int
		wantVerify bool
		wantClaim  bool
	}{
		{
			name:      "success code 0",
			claimBody: map[string]any{"code": 0, "msg": "ok", "data": map[string]any{"plan": map[string]any{"plan_id": "weekend-build"}}},
			wantOK:    true, wantCode: 0,
		},
		{
			name:      "success code 200",
			claimBody: map[string]any{"code": 200, "msg": "ok"},
			wantOK:    true, wantCode: 0,
		},
		{
			name:      "already claimed 1003 stays ok",
			claimBody: map[string]any{"code": 1003, "msg": "claimed"},
			wantOK:    true, wantCode: 1003, wantClaim: true,
		},
		{
			name:      "exhausted 1005",
			claimBody: map[string]any{"code": 1005, "msg": "out of quota"},
			wantOK:    false, wantCode: 1005,
		},
		{
			name:      "captcha required 3007 carries verify links",
			claimBody: map[string]any{"code": 3007, "msg": "verify"},
			wantOK:    false, wantCode: 3007, wantVerify: true,
		},
		{
			name:      "unknown code surfaces upstream message",
			claimBody: map[string]any{"code": 4001, "msg": "plan not found"},
			wantOK:    false, wantCode: 4001,
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			repo, cleanup := setupTestDB(t)
			defer cleanup()
			router := setupTestRouterForZCodeBonus(repo)
			createZCodeConn(t, repo, "zc-1", "zcode", zcodeConnData("jwt-1"))
			fake := newZCodeBonusFake()
			fake.claimBody = tt.claimBody
			startZCodeBonusFake(t, fake)

			w := claimZCodeBonus(t, router, `{"plan_id":"weekend-build","connectionId":"zc-1"}`)
			// Parsed outcomes always answer 200: the dashboard client throws
			// on non-2xx and would drop the structured result otherwise.
			if w.Code != http.StatusOK {
				t.Fatalf("claim status = %d, want 200 (body %s)", w.Code, w.Body.String())
			}
			var res zcodeBonusClaimResult
			if err := json.Unmarshal(w.Body.Bytes(), &res); err != nil {
				t.Fatalf("decode: %v", err)
			}
			if res.OK != tt.wantOK || res.Code != tt.wantCode {
				t.Errorf("result = %+v, want ok=%v code=%d", res, tt.wantOK, tt.wantCode)
			}
			if res.AlreadyClaimed != tt.wantClaim {
				t.Errorf("alreadyClaimed = %v, want %v", res.AlreadyClaimed, tt.wantClaim)
			}
			if tt.wantVerify {
				if !res.VerifyRequired || res.VerifyURL != "https://zcode.z.ai" || res.AppDeepLink != "zcode://" {
					t.Errorf("verify fields = %+v, want verifyRequired + zcode.z.ai + zcode://", res)
				}
			} else if res.VerifyRequired {
				t.Errorf("verifyRequired = true, want false for code %d", tt.wantCode)
			}
			if !tt.wantOK && res.Error == "" {
				t.Errorf("failed outcome has no error message: %+v", res)
			}
			if fake.lastClaimPlanID != "weekend-build" {
				t.Errorf("upstream plan_id = %q, want weekend-build", fake.lastClaimPlanID)
			}
			if fake.lastClaimAuth != "Bearer jwt-1" || fake.lastClaimDevice != zcodeTestDeviceID {
				t.Errorf("claim headers auth=%q device=%q", fake.lastClaimAuth, fake.lastClaimDevice)
			}
		})
	}
}

func TestHandleClaimZCodeBonus_CaptchaParamForwarded(t *testing.T) {
	repo, cleanup := setupTestDB(t)
	defer cleanup()
	router := setupTestRouterForZCodeBonus(repo)
	createZCodeConn(t, repo, "zc-1", "zcode", zcodeConnData("jwt-1"))
	fake := newZCodeBonusFake()
	startZCodeBonusFake(t, fake)

	w := claimZCodeBonus(t, router, `{"plan_id":"weekend-build","connectionId":"zc-1","captchaVerifyParam":"captcha-token-123"}`)
	if w.Code != http.StatusOK {
		t.Fatalf("status = %d, want 200 (body %s)", w.Code, w.Body.String())
	}
	if fake.lastClaimCaptcha != "captcha-token-123" {
		t.Errorf("X-Aliyun-Captcha-Verify-Param = %q, want captcha-token-123", fake.lastClaimCaptcha)
	}
}

func TestHandleClaimZCodeBonus_RequestErrors(t *testing.T) {
	repo, cleanup := setupTestDB(t)
	defer cleanup()
	router := setupTestRouterForZCodeBonus(repo)
	createZCodeConn(t, repo, "zc-1", "zcode", zcodeConnData("jwt-1"))
	createZCodeConn(t, repo, "zc-2", "zcode", zcodeConnData("jwt-2"))
	fake := newZCodeBonusFake()
	startZCodeBonusFake(t, fake)

	// Missing plan_id.
	w := claimZCodeBonus(t, router, `{"connectionId":"zc-1"}`)
	if w.Code != http.StatusBadRequest {
		t.Errorf("missing plan status = %d, want 400", w.Code)
	}
	// Unknown connection.
	w = claimZCodeBonus(t, router, `{"plan_id":"p","connectionId":"nope"}`)
	if w.Code != http.StatusNotFound {
		t.Errorf("unknown connection status = %d, want 404", w.Code)
	}
	// No connection at all.
	repo2, cleanup2 := setupTestDB(t)
	defer cleanup2()
	router2 := setupTestRouterForZCodeBonus(repo2)
	w = claimZCodeBonus(t, router2, `{"plan_id":"p"}`)
	if w.Code != http.StatusNotFound {
		t.Errorf("no-connection status = %d, want 404", w.Code)
	}
	// No connectionId → first family connection in rotation order.
	w = claimZCodeBonus(t, router, `{"plan_id":"weekend-build"}`)
	if w.Code != http.StatusOK {
		t.Fatalf("default-connection status = %d, want 200 (body %s)", w.Code, w.Body.String())
	}
	if fake.lastClaimAuth != "Bearer jwt-1" {
		t.Errorf("default-connection auth = %q, want Bearer jwt-1 (first connection)", fake.lastClaimAuth)
	}
	// Invalid JSON.
	w = claimZCodeBonus(t, router, `{bad json`)
	if w.Code != http.StatusBadRequest {
		t.Errorf("invalid JSON status = %d, want 400", w.Code)
	}
}
