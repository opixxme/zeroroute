package db

import (
	"context"
	"errors"
	"fmt"
	"path/filepath"
	"strings"
	"testing"

	"zrouterx/proxy/internal/vault"
)

func inventoryTestRepo(t *testing.T) *Repo {
	t.Helper()
	database, cleanup := setupTestDBAt(t, filepath.Join(t.TempDir(), "inventory.sqlite"))
	t.Cleanup(cleanup)
	if err := EnsureCoreSchema(database); err != nil {
		t.Fatal(err)
	}
	return NewRepo(database)
}

func seedInventory(t *testing.T, repo *Repo, id, provider, auth string, priority, active int, data string) {
	t.Helper()
	_, err := repo.RawDB().Exec(`INSERT INTO providerConnections (id,provider,authType,name,email,priority,isActive,data,createdAt,updatedAt) VALUES (?,?,?,?,?,?,?,?,'2026-01-01','2026-01-01')`, id, provider, auth, "Name "+id, id+"@example.test", priority, active, data)
	if err != nil {
		t.Fatal(err)
	}
}

func TestConnectionSummaryHealthUnionAndSealedCredentials(t *testing.T) {
	repo := inventoryTestRepo(t)
	seedInventory(t, repo, "passed", "custom", "apikey", 1, 1, `{"apiKey":"plain-secret","testStatus":"passed","lastError":"old error"}`)
	seedInventory(t, repo, "failed", "custom", "apikey", 2, 1, `{"testStatus":"failed","lastError":{"message":"first failure"}}`)
	seedInventory(t, repo, "disabled", "custom", "apikey", 3, 0, `{}`)
	seedInventory(t, repo, "keyless", "custom", "api_key", 4, 1, `{}`)
	seedInventory(t, repo, "oauth", "custom", "oauth", 5, 1, `{"testStatus":"error","lastError":{"error":"oauth failure"}}`)
	seedInventory(t, repo, "cookie", "custom", "cookie", 6, 0, `{"testStatus":"passed"}`)
	seedInventory(t, repo, "malformed", "custom", "apikey", 7, 0, `not-json`)
	v, err := vault.New([]byte("01234567890123456789012345678901"))
	if err != nil {
		t.Fatal(err)
	}
	repo.SetVault(v)
	priority := 8
	if err := repo.CreateProviderConnectionFull("sealed", "custom", "apikey", "sealed", &priority, `{"apiKey":"sealed-secret","testStatus":"active"}`); err != nil {
		t.Fatal(err)
	}
	if raw := rawConnectionData(t, repo, "sealed"); strings.Contains(raw, "sealed-secret") {
		t.Fatal("credential was not sealed")
	}
	summary, err := repo.GetConnectionSummary(t.Context())
	if err != nil {
		t.Fatal(err)
	}
	if summary.Health != (ConnectionHealth{Total: 8, Alive: 3, Dead: 2, NoKey: 4}) {
		t.Fatalf("health = %+v", summary.Health)
	}
	var union ConnectionHealth
	for _, g := range summary.Groups {
		union.Total += g.Total
		union.Alive += g.Connected
		union.Dead += g.ErrorCount
		union.NoKey += g.NoKeyCount
		if g.AuthType == "apikey" {
			if g.Total != 5 || g.NoKeyCount != 3 || g.ActiveCount != 3 || g.AllDisabled {
				t.Errorf("apikey group = %+v", g)
			}
			if g.LatestError == nil || *g.LatestError != "first failure" || g.ErrorOrder == nil {
				t.Errorf("error metadata = %+v", g)
			}
		}
		if g.AuthType == "cookie" && !g.AllDisabled {
			t.Errorf("disabled cookie = %+v", g)
		}
	}
	if union != summary.Health {
		t.Fatalf("group union = %+v, health = %+v", union, summary.Health)
	}
	page, err := repo.GetConnectionPage(t.Context(), ConnectionPageOptions{Provider: "custom", Search: "sealed", PageSize: 1})
	if err != nil {
		t.Fatal(err)
	}
	if len(page.Connections) != 1 || !strings.Contains(page.Connections[0].Data, "sealed-secret") {
		t.Fatal("page must hydrate only its selected credential")
	}
}

func TestConnectionPageBoundariesSearchAndPriorityPositions(t *testing.T) {
	repo := inventoryTestRepo(t)
	for i := range 131 {
		seedInventory(t, repo, fmt.Sprintf("account-%03d", i), "not-usage-supported", "apikey", i, 1, `{}`)
	}
	seedInventory(t, repo, "other", "other", "oauth", 0, 1, `{}`)
	tests := []struct {
		name, search                                        string
		page, size, wantPage, wantSize, wantTotal, wantRows int
		first                                               string
	}{
		{"first", "", 1, 50, 1, 50, 131, 50, "account-000"},
		{"second", "", 2, 50, 2, 50, 131, 50, "account-050"},
		{"last clamp", "", 999, 50, 3, 50, 131, 31, "account-100"},
		{"invalid defaults", "", -1, 0, 1, 50, 131, 50, "account-000"},
		{"bounded maximum", "", 1, 999999, 1, 500, 131, 131, "account-000"},
		{"search beyond first page", "ACCOUNT-120", 8, 50, 1, 50, 1, 1, "account-120"},
		{"email search", "account-125@example.test", 1, 50, 1, 50, 1, 1, "account-125"},
		{"literal wildcard", "%", 99, 50, 1, 50, 0, 0, ""},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			got, err := repo.GetConnectionPage(t.Context(), ConnectionPageOptions{Provider: "not-usage-supported", Search: tt.search, Page: tt.page, PageSize: tt.size, Sort: "priority"})
			if err != nil {
				t.Fatal(err)
			}
			if p := got.Pagination; p.Page != tt.wantPage || p.PageSize != tt.wantSize || p.Total != tt.wantTotal {
				t.Errorf("pagination = %+v", p)
			}
			if len(got.Connections) != tt.wantRows {
				t.Fatalf("rows = %d", len(got.Connections))
			}
			if tt.first != "" && got.Connections[0].ID != tt.first {
				t.Errorf("first = %s", got.Connections[0].ID)
			}
			if tt.search == "ACCOUNT-120" && got.PriorityPositions["account-120"] != 120 {
				t.Errorf("position = %v", got.PriorityPositions)
			}
		})
	}
	filtered, err := repo.GetProviderConnectionsContext(t.Context(), "other")
	if err != nil || len(filtered) != 1 || filtered[0].ID != "other" {
		t.Fatalf("provider inventory = %v, %v", filtered, err)
	}
}

func TestConnectionPageGlobalStatusAndStableTies(t *testing.T) {
	repo := inventoryTestRepo(t)
	seedInventory(t, repo, "quota", "custom", "apikey", 1, 1, `{"testStatus":"passed","errorCode":429}`)
	seedInventory(t, repo, "locked", "custom", "apikey", 2, 1, `{"testStatus":"passed","modelLock_m":"2999-01-01T00:00:00Z"}`)
	seedInventory(t, repo, "nested-lock", "custom", "apikey", 3, 1, `{"providerSpecificData":{"modelLock_m":"2999-01-01T00:00:00Z"}}`)
	seedInventory(t, repo, "dead", "custom", "apikey", 4, 1, `{"testStatus":"failed","lastError":{"message":"rejected"}}`)
	seedInventory(t, repo, "neutral", "custom", "apikey", 5, 0, `{}`)
	seedInventory(t, repo, "alive-old", "custom", "apikey", 6, 1, `{"testStatus":"passed","modelLock_m":"2000-01-01T00:00:00Z"}`)
	seedInventory(t, repo, "alive-new", "custom", "apikey", 6, 1, `{}`)
	if _, err := repo.RawDB().Exec(`UPDATE providerConnections SET updatedAt='2026-02-01' WHERE id='alive-new'`); err != nil {
		t.Fatal(err)
	}
	for _, tt := range []struct {
		sort string
		want []string
	}{
		{"active-first", []string{"alive-new", "alive-old", "neutral", "dead", "quota", "locked", "nested-lock"}},
		{"inactive-first", []string{"quota", "locked", "nested-lock", "dead", "neutral", "alive-new", "alive-old"}},
	} {
		t.Run(tt.sort, func(t *testing.T) {
			// One-row pages prove ranking is global rather than page-local.
			for i, want := range tt.want {
				got, err := repo.GetConnectionPage(t.Context(), ConnectionPageOptions{Provider: "custom", Page: i + 1, PageSize: 1, Sort: tt.sort})
				if err != nil {
					t.Fatal(err)
				}
				if len(got.Connections) != 1 || got.Connections[0].ID != want {
					t.Fatalf("page %d = %+v, want %s", i+1, got.Connections, want)
				}
			}
		})
	}
}

func TestConnectionInventoryCancellation(t *testing.T) {
	repo := inventoryTestRepo(t)
	ctx, cancel := context.WithCancel(t.Context())
	cancel()
	if _, err := repo.GetConnectionSummary(ctx); !errors.Is(err, context.Canceled) {
		t.Errorf("summary error = %v", err)
	}
	if _, err := repo.GetConnectionPage(ctx, ConnectionPageOptions{}); !errors.Is(err, context.Canceled) {
		t.Errorf("page error = %v", err)
	}
	if _, err := repo.GetProviderConnectionsContext(ctx, "custom"); !errors.Is(err, context.Canceled) {
		t.Errorf("inventory error = %v", err)
	}
}

func TestConnectionPagePriorityQueryPlan(t *testing.T) {
	repo := inventoryTestRepo(t)
	rows, err := repo.RawDB().Query(`EXPLAIN QUERY PLAN SELECT `+providerConnectionColumns+", "+sealedColumns+` FROM providerConnections WHERE provider = ? ORDER BY COALESCE(priority,999999), updatedAt DESC, id LIMIT ? OFFSET ?`, "custom", 50, 50)
	if err != nil {
		t.Fatal(err)
	}
	defer rows.Close()
	var plan strings.Builder
	for rows.Next() {
		var id, parent, unused int
		var detail string
		if err := rows.Scan(&id, &parent, &unused, &detail); err != nil {
			t.Fatal(err)
		}
		plan.WriteString(detail)
		plan.WriteByte('\n')
	}
	if err := rows.Err(); err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(plan.String(), "SEARCH providerConnections USING INDEX idx_pc_provider_page") || strings.Contains(plan.String(), "TEMP B-TREE") || strings.Contains(plan.String(), "SCAN providerConnections") {
		t.Fatalf("unbounded page query plan:\n%s", plan.String())
	}
}
