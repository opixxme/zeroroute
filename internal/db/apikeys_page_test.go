package db

import (
	"context"
	"errors"
	"reflect"
	"strings"
	"testing"

	"zrouterx/proxy/internal/handlerutil"
)

func seedAPIKeyPage(t *testing.T) *Repo {
	t.Helper()
	r := openEphemeralSchemaDB(t)
	for i, row := range []struct {
		id, secret, name string
		active, requests int
	}{
		{"a", "sk-page-alpha-0000000000000001", "Alpha", 1, 9},
		{"b", "sk-page-beta-00000000000000002", "beta", 0, 2},
		{"c", "sk-page-gamma-0000000000000003", "Éclair", 1, 0},
		{"d", "sk-page-delta-0000000000000004", "", 0, 0},
	} {
		if err := r.CreateApiKey(row.id, row.secret, row.name, ""); err != nil {
			t.Fatal(err)
		}
		if _, err := r.db.Exec(`UPDATE apiKeys SET isActive = ?, usedCount = ?, createdAt = ? WHERE id = ?`,
			row.active, row.requests, "2026-01-0"+string(rune('1'+i))+"T00:00:00Z", row.id); err != nil {
			t.Fatal(err)
		}
	}
	alpha := "sk-page-alpha-0000000000000001"
	if _, err := r.db.Exec(`INSERT INTO usageHistory(timestamp, apiKey, promptTokens, completionTokens) VALUES ('2026-01-01T00:00:00Z', ?, 900, 100)`, alpha); err != nil {
		t.Fatal(err)
	}
	if _, err := r.ResetApiKeyQuota(t.Context(), "a"); err != nil {
		t.Fatal(err)
	}
	// The same row matches clientKey and apiKey: an additive join must not
	// count it twice. A distinct masked apiKey row supplies the third spelling.
	if _, err := r.db.Exec(`INSERT INTO usageHistory(timestamp, clientKey, apiKey, promptTokens, completionTokens) VALUES ('2026-01-02T00:00:00Z', ?, ?, 4, 3), ('2026-01-02T00:00:00Z', '', ?, 2, 1), ('2026-01-02T00:00:00Z', '', ?, 100, 0)`,
		handlerutil.MaskAPIKey(alpha), alpha, handlerutil.MaskAPIKey(alpha), "sk-page-beta-00000000000000002"); err != nil {
		t.Fatal(err)
	}
	if _, err := r.db.Exec(`INSERT INTO usageLedgerCarryover(keyId, tokens, updatedAt) VALUES ('a', 20, ''), ('b', 3, '')`); err != nil {
		t.Fatal(err)
	}
	gammaMask := handlerutil.MaskAPIKey("sk-page-gamma-0000000000000003")
	if err := r.HashApiKeyRow("c", "test-verifier", "test-lookup", gammaMask); err != nil {
		t.Fatal(err)
	}
	if _, err := r.db.Exec(`INSERT INTO usageHistory(timestamp, clientKey, promptTokens, completionTokens) VALUES ('2026-01-02T00:00:00Z', ?, 3, 2)`, handlerutil.MaskAPIKey(gammaMask)); err != nil {
		t.Fatal(err)
	}
	if _, err := r.db.Exec(`UPDATE apiKeys SET keyDisplay = 'masked%_beta' WHERE id = 'b'`); err != nil {
		t.Fatal(err)
	}
	return r
}

func TestGetApiKeyPageFiltersSortsAndInventoryMetrics(t *testing.T) {
	r := seedAPIKeyPage(t)
	metrics := APIKeyInventoryMetrics{Total: 4, Active: 2, Requests: 11, Tokens: 138, Unused: 2}
	for _, test := range []struct {
		name string
		opts APIKeyPageOptions
		ids  []string
	}{
		{"newest", APIKeyPageOptions{}, []string{"d", "c", "b", "a"}},
		{"active", APIKeyPageOptions{Active: APIKeyPillForward}, []string{"c", "a"}},
		{"paused", APIKeyPageOptions{Active: APIKeyPillReverse}, []string{"d", "b"}},
		{"requests descending", APIKeyPageOptions{Requests: APIKeyPillForward}, []string{"a", "b", "d", "c"}},
		{"requests ascending owns tokens", APIKeyPageOptions{Requests: APIKeyPillReverse, Tokens: APIKeyPillForward}, []string{"c", "b", "a"}},
		{"spent tokens", APIKeyPageOptions{Tokens: APIKeyPillForward}, []string{"b", "a", "c"}},
		{"unspent tokens", APIKeyPageOptions{Tokens: APIKeyPillReverse}, []string{"d"}},
		{"unused", APIKeyPageOptions{Unused: APIKeyPillForward}, []string{"d", "c"}},
		{"used", APIKeyPageOptions{Unused: APIKeyPillReverse}, []string{"b", "a"}},
		{"request select", APIKeyPageOptions{Sort: APIKeySortRequests}, []string{"a", "b", "d", "c"}},
		{"name select with fallback", APIKeyPageOptions{Sort: APIKeySortName}, []string{"a", "b", "d", "c"}},
		{"unicode name search", APIKeyPageOptions{Search: "  ÉCLAIR  "}, []string{"c"}},
		{"display search is literal", APIKeyPageOptions{Search: "%_"}, []string{"b"}},
		{"legacy display fallback search", APIKeyPageOptions{Search: "0004"}, []string{"d"}},
		{"combined filters", APIKeyPageOptions{Active: APIKeyPillForward, Tokens: APIKeyPillForward, Unused: APIKeyPillReverse}, []string{"a"}},
		{"no matches", APIKeyPageOptions{Search: "absent"}, []string{}},
	} {
		t.Run(test.name, func(t *testing.T) {
			page, err := r.GetApiKeyPage(t.Context(), test.opts)
			if err != nil {
				t.Fatal(err)
			}
			ids := make([]string, 0, len(page.Keys))
			for _, key := range page.Keys {
				ids = append(ids, key.ID)
			}
			if !reflect.DeepEqual(ids, test.ids) {
				t.Errorf("ids = %v, want %v", ids, test.ids)
			}
			if page.Pagination.Total != len(test.ids) {
				t.Errorf("filtered total = %d, want %d", page.Pagination.Total, len(test.ids))
			}
			if page.TokenUsage != nil {
				wantUsage := map[string]int{"a": 30, "b": 103, "c": 5, "d": 0}
				for _, key := range page.Keys {
					if got := page.TokenUsage[key.ID]; got != wantUsage[key.ID] {
						t.Errorf("page spend for %s = %d, want %d", key.ID, got, wantUsage[key.ID])
					}
				}
			}
			if page.Metrics != metrics {
				t.Errorf("inventory metrics = %+v, want %+v", page.Metrics, metrics)
			}
		})
	}
}

func TestGetApiKeyPageBoundsBeforeGovernanceScan(t *testing.T) {
	r := seedAPIKeyPage(t)
	// An invalid governance value outside the selected page would fail a
	// whole-inventory model scan. SQL must limit before that scan happens.
	if _, err := r.db.Exec(`UPDATE apiKeys SET requestLimit = 'not-an-integer' WHERE id = 'a'`); err != nil {
		t.Fatal(err)
	}
	page, err := r.GetApiKeyPage(t.Context(), APIKeyPageOptions{Page: 1, PageSize: 2})
	if err != nil {
		t.Fatal(err)
	}
	if len(page.Keys) != 2 || page.Keys[0].ID != "d" || page.Keys[1].ID != "c" {
		t.Fatalf("unexpected first page: %+v", page.Keys)
	}
	if page.Pagination != (ConnectionPagination{Page: 1, PageSize: 2, Total: 4, TotalPages: 2}) {
		t.Errorf("pagination = %+v", page.Pagination)
	}
	if _, err := r.db.Exec(`UPDATE apiKeys SET requestLimit = 0 WHERE id = 'a'`); err != nil {
		t.Fatal(err)
	}
	page, err = r.GetApiKeyPage(t.Context(), APIKeyPageOptions{Page: 999, PageSize: 2})
	if err != nil {
		t.Fatal(err)
	}
	if page.Pagination.Page != 2 || len(page.Keys) != 2 || page.Keys[0].ID != "b" || page.Keys[1].ID != "a" {
		t.Errorf("clamped last page = %+v, keys = %+v", page.Pagination, page.Keys)
	}
	page, err = r.GetApiKeyPage(t.Context(), APIKeyPageOptions{PageSize: 9999})
	if err != nil || page.Pagination.PageSize != 500 {
		t.Errorf("bounded size = %d, error = %v", page.Pagination.PageSize, err)
	}
}

func TestGetApiKeyPageLegacySchemaAndCancellation(t *testing.T) {
	r := openLegacyQuotaDB(t)
	if _, err := r.db.Exec(`INSERT INTO apiKeys(id, key, name, isActive, createdAt) VALUES ('legacy', 'sk-legacy-page-key-000000001', 'legacy', 1, '')`); err != nil {
		t.Fatal(err)
	}
	if _, err := r.db.Exec(`INSERT INTO usageHistory(apiKey, promptTokens, completionTokens) VALUES ('sk-legacy-page-key-000000001', 10, 5)`); err != nil {
		t.Fatal(err)
	}
	page, err := r.GetApiKeyPage(t.Context(), APIKeyPageOptions{Tokens: APIKeyPillForward})
	if err != nil || len(page.Keys) != 1 || page.Metrics.Tokens != 15 {
		t.Fatalf("legacy page = %+v, error = %v", page, err)
	}
	ctx, cancel := context.WithCancel(t.Context())
	cancel()
	if _, err := r.GetApiKeyPage(ctx, APIKeyPageOptions{}); !errors.Is(err, context.Canceled) {
		t.Errorf("cancelled page error = %v", err)
	}
}

func TestGetApiKeyPageLedgerQueryPlan(t *testing.T) {
	r := openEphemeralSchemaDB(t)
	rows, err := r.db.Query(`EXPLAIN QUERY PLAN ` + apiKeyInventoryQuery("COALESCE(quotaResetId, 0)", true) + `SELECT SUM(usedTokens) FROM inventory`)
	if err != nil {
		t.Fatal(err)
	}
	defer rows.Close()
	var plans []string
	for rows.Next() {
		var id, parent, unused int
		var detail string
		if err := rows.Scan(&id, &parent, &unused, &detail); err != nil {
			t.Fatal(err)
		}
		plans = append(plans, detail)
	}
	if err := rows.Err(); err != nil {
		t.Fatal(err)
	}
	plan := strings.Join(plans, "\n")
	if strings.Contains(plan, "SCAN u") || !strings.Contains(plan, "idx_uh_apikey_tok") || !strings.Contains(plan, "idx_uh_clientkey_tok") {
		t.Errorf("inventory spend must use both covering ledger indexes, not scan usageHistory:\n%s", plan)
	}
}
