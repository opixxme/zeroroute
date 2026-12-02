//go:build integration

package integration

import (
	"net/http"
	"testing"
	"time"

	"zrouterx/proxy/internal/auth"
	_ "zrouterx/proxy/internal/testnet"
)

// Exercise the actual dashboard routes and executor path, not a test-only route
// table. All data and credentials are fixtures in the harness's temporary DB.
func TestDashboardProbeAuthentication(t *testing.T) {
	for _, endpoint := range []struct {
		name string
		path string
		body any
	}{
		{"account", "/api/providers/dashboard-probe-account/test", nil},
		{"model", "/api/models/test", map[string]string{"model": "dashboard-probe/fixture-model"}},
	} {
		for _, caller := range []struct {
			name    string
			login   bool
			session bool
			engine  bool
			status  int
		}{
			{"open_dashboard", false, false, false, http.StatusOK},
			{"open_dashboard_with_engine_key", false, false, true, http.StatusForbidden},
			{"login_required", true, false, false, http.StatusUnauthorized},
			{"dashboard_session", true, true, false, http.StatusOK},
		} {
			t.Run(endpoint.name+"/"+caller.name, func(t *testing.T) {
				env := newEnv(t)
				if err := env.Repo.UpdateSettingsRaw(map[string]any{"requireLogin": caller.login}); err != nil {
					t.Fatalf("set temporary login policy: %v", err)
				}
				up := env.NewUpstream(t, func(w http.ResponseWriter, r *http.Request) {
					switch r.URL.Path {
					case "/v1/models":
						JSONResponder(http.StatusOK, `{"data":[{"id":"fixture-model"}]}`)(w, r)
					case "/v1/chat/completions":
						chatCompletionResponder()(w, r)
					default:
						http.Error(w, "unexpected stub route", http.StatusNotFound)
					}
				})
				const provider = "openai-compatible-chat-dashboard-probe"
				nodeData := `{"prefix":"dashboard-probe","apiType":"chat","baseUrl":"` + up.URL + `/v1"}`
				if _, err := env.Repo.CreateProviderNode(provider, "openai-compatible", "Offline probe", nodeData); err != nil {
					t.Fatalf("create fixture node: %v", err)
				}
				env.AddConnection(t, "dashboard-probe-account", provider, "Offline probe", up, "sk-offline-provider-fixture")
				data := `{"apiKey":"sk-offline-provider-fixture","baseUrl":"` + up.URL + `/v1","providerSpecificData":` + nodeData + `}`
				if err := env.Repo.UpdateConnectionData("dashboard-probe-account", data); err != nil {
					t.Fatalf("configure fixture API root: %v", err)
				}
				opts := []RequestOpt{WithoutAPIKey()}
				if caller.engine {
					opts = append(opts, WithAPIKey(env.APIKey))
				}
				if caller.session {
					token, err := auth.Sign("integration-suite-jwt-secret", time.Now())
					if err != nil {
						t.Fatalf("sign fixture session: %v", err)
					}
					opts = append(opts, func(r *http.Request) {
						r.AddCookie(&http.Cookie{Name: auth.CookieName, Value: token})
					})
				}
				res := env.Post(t, endpoint.path, endpoint.body, opts...)
				if res.Status != caller.status {
					t.Fatalf("HTTP status = %d, want %d: %s", res.Status, caller.status, truncate(res.Body))
				}
				if caller.status != http.StatusOK {
					if up.Count() != 0 {
						t.Fatal("unauthorized probe reached upstream")
					}
					return
				}
				var verdict struct {
					Valid bool   `json:"valid"`
					OK    bool   `json:"ok"`
					Error string `json:"error"`
				}
				res.Decode(t, &verdict)
				if (endpoint.name == "account" && !verdict.Valid) || (endpoint.name == "model" && !verdict.OK) {
					t.Fatalf("probe failed against local stub: %s", verdict.Error)
				}
				if up.Count() != 1 {
					t.Fatalf("stub requests = %d, want 1", up.Count())
				}
				last := up.Last(t)
				wantPath := "/v1/models"
				wantMethod := http.MethodGet
				if endpoint.name == "model" {
					wantPath = "/v1/chat/completions"
					wantMethod = http.MethodPost
					if got := last.Model(t); got != "fixture-model" {
						t.Errorf("executor model = %q, want fixture-model", got)
					}
				}
				if last.Path != wantPath || last.Method != wantMethod {
					t.Errorf("stub request = %s %s, want %s %s", last.Method, last.Path, wantMethod, wantPath)
				}
				if got := last.Header.Get("Authorization"); got != "Bearer sk-offline-provider-fixture" {
					t.Error("stub did not receive the fixture provider credential")
				}
			})
		}
	}
}
