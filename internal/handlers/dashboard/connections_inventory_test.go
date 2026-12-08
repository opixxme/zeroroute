package dashboard

import (
	json "encoding/json/v2"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/go-chi/chi/v5"

	"zrouterx/proxy/internal/db"
	"zrouterx/proxy/internal/models"
	"zrouterx/proxy/internal/providers"
)

func TestConnectionInventoryEndpointsSanitizeAndFilter(t *testing.T) {
	repo, cleanup := setupTestDB(t)
	defer cleanup()
	priority := 1
	if err := repo.CreateProviderConnectionFull("match", "custom-not-usage", "apikey", "Target account", &priority, `{"apiKey":"private-secret-never-return","refreshToken":"private-refresh","testStatus":"failed","lastError":{"message":"safe failure"}}`); err != nil {
		t.Fatal(err)
	}
	if err := repo.CreateProviderConnectionFull("excluded", "other", "oauth", "Other account", &priority, `{}`); err != nil {
		t.Fatal(err)
	}
	h := NewDashboardHandler(repo)
	r := chi.NewRouter()
	RegisterRoutes(r, h)
	for _, path := range []string{
		"/api/connections/summary",
		"/api/connections/page?provider=custom-not-usage&search=target&page=999&pageSize=1&sort=active-first",
		"/api/connections?provider=custom-not-usage",
	} {
		t.Run(path, func(t *testing.T) {
			rec := httptest.NewRecorder()
			r.ServeHTTP(rec, httptest.NewRequest(http.MethodGet, path, nil))
			if rec.Code != http.StatusOK {
				t.Fatalf("status %d: %s", rec.Code, rec.Body.String())
			}
			body := rec.Body.String()
			if strings.Contains(body, "private-") || strings.Contains(body, "refreshToken") || strings.Contains(body, `"data"`) {
				t.Fatalf("secret in response: %s", body)
			}
			if strings.Contains(path, "summary") {
				var out db.ConnectionSummary
				if err := json.Unmarshal(rec.Body.Bytes(), &out); err != nil {
					t.Fatal(err)
				}
				if out.Health.Total != 2 || out.Health.Dead != 1 || len(out.Groups) != 2 {
					t.Errorf("summary = %+v", out)
				}
				return
			}
			if strings.Contains(body, "excluded") {
				t.Fatalf("provider filter leaked other account: %s", body)
			}
			if strings.Contains(path, "/page?") {
				var out struct {
					Connections []struct {
						ID       string `json:"id"`
						Key      string `json:"apiKeyMasked"`
						Position int    `json:"priorityPosition"`
					} `json:"connections"`
					Pagination db.ConnectionPagination `json:"pagination"`
				}
				if err := json.Unmarshal(rec.Body.Bytes(), &out); err != nil {
					t.Fatal(err)
				}
				if len(out.Connections) != 1 || out.Connections[0].ID != "match" || out.Connections[0].Key == "" || out.Connections[0].Position != 0 || out.Pagination.Page != 1 || out.Pagination.Total != 1 {
					t.Fatalf("page = %+v", out)
				}
			}
		})
	}
}

func TestProvidersClientSQLMatchesLegacyEligibilityCooldownAndOrdering(t *testing.T) {
	repo, cleanup := setupTestDB(t)
	defer cleanup()
	one, two := 1, 2
	rows := []struct {
		id, provider, auth, name, data string
		priority                       *int
		active                         int
	}{
		{"codex-null", "codex", "oauth", "Null priority", `{}`, nil, 1},
		{"codex-key", "codex", "apikey", "Excluded", `{}`, nil, 1},
		{"codex-oldlock", "codex", "oauth", "Expired lock still in usage filter", `{"modelLock_m":"2000-01-01T00:00:00Z"}`, nil, 1},
		{"kimi-z", "kimi", "apikey", "Zulu", `{}`, &two, 1},
		{"kimi-a", "kimi", "apikey", "Alpha", `{}`, &two, 1},
		{"kimi-off", "kimi", "api_key", "Disabled", `{}`, &one, 0},
		{"other", "not-eligible", "oauth", "Other", `{}`, nil, 1},
	}
	for _, row := range rows {
		if err := repo.CreateProviderConnectionFull(row.id, row.provider, row.auth, row.name, row.priority, row.data); err != nil {
			t.Fatal(err)
		}
		if _, err := repo.RawDB().Exec(`UPDATE providerConnections SET priority=?, isActive=?, updatedAt='2026-01-01' WHERE id=?`, row.priority, row.active, row.id); err != nil {
			t.Fatal(err)
		}
	}
	all, err := repo.GetProviderConnections("", false)
	if err != nil {
		t.Fatal(err)
	}
	for _, provider := range []string{"all", "codex", "kimi", "missing"} {
		for _, status := range []string{"all", "active", "inactive"} {
			t.Run(provider+"/"+status, func(t *testing.T) {
				eligible, providerTotal := 0, 0
				want := make([]*models.ProviderConnection, 0)
				for _, c := range all {
					if !isUsageEligibleConnection(c) {
						continue
					}
					eligible++
					if provider != "all" && provider != c.Provider {
						continue
					}
					providerTotal++
					active := providers.IsEffectivelyActive(c.IsActive, "", providers.HasActiveCooldown(c.Data))
					if (status == "active" && !active) || (status == "inactive" && active) {
						continue
					}
					want = append(want, c)
				}
				sortProviderConnections(want, "priority")
				pages := max(1, (len(want)+1)/2)
				for page := 1; page <= pages; page++ {
					got, err := repo.GetUsageConnectionPage(t.Context(), db.UsageConnectionPageOptions{Provider: provider, AccountStatus: status, Page: page, PageSize: 2, SupportedProviders: usageSupportedProviders, APIKeyProviders: usageApikeyProviders})
					if err != nil {
						t.Fatal(err)
					}
					if got.EligibleConnections != eligible || got.ProviderFilteredConnections != providerTotal || got.Pagination.Total != len(want) {
						t.Fatalf("totals = %+v", got)
					}
					start, end := (page-1)*2, min(page*2, len(want))
					if len(got.Connections) != end-start {
						t.Fatalf("rows = %d, want %d", len(got.Connections), end-start)
					}
					for i, c := range got.Connections {
						if c.ID != want[start+i].ID {
							t.Errorf("row %d = %s, want %s", start+i, c.ID, want[start+i].ID)
						}
					}
				}
			})
		}
	}
}
