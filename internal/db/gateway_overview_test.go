package db

import (
	"context"
	"strings"
	"testing"
)

func TestGetGatewayOverviewUsesIndexesAndCountsActiveErrors(t *testing.T) {
	database, cleanup := setupTestDB(t)
	defer cleanup()
	if err := EnsureCoreSchema(database); err != nil {
		t.Fatalf("EnsureCoreSchema: %v", err)
	}

	connections := []struct {
		id, provider, data string
		active             int
	}{
		{"active-error", "openai", `{"lastError":"upstream failed"}`, 1},
		{"active-healthy", "openai", `{}`, 1},
		{"inactive-error", "gemini", `{"lastError":"upstream failed"}`, 0},
		{"active-invalid-json", "anthropic", `not-json`, 1},
	}
	for _, connection := range connections {
		_, err := database.Exec(`INSERT INTO providerConnections
			(id, provider, authType, isActive, data, createdAt, updatedAt)
			VALUES (?, ?, 'apikey', ?, ?, '2026-01-01', '2026-01-01')`,
			connection.id, connection.provider, connection.active, connection.data)
		if err != nil {
			t.Fatalf("insert provider connection %q: %v", connection.id, err)
		}
	}
	if _, err := database.Exec(`INSERT INTO combos (id, name, models, createdAt, updatedAt)
		VALUES ('combo-1', 'combo', '[]', '2026-01-01', '2026-01-01')`); err != nil {
		t.Fatalf("insert combo: %v", err)
	}
	if _, err := database.Exec(`INSERT INTO apiKeys (id, key, createdAt)
		VALUES ('key-1', 'secret-test-key', '2026-01-01')`); err != nil {
		t.Fatalf("insert API key: %v", err)
	}

	got, err := NewRepo(database).GetGatewayOverview(context.Background())
	if err != nil {
		t.Fatalf("GetGatewayOverview: %v", err)
	}
	want := (GatewayOverview{TotalConnections: 4, ActiveConnections: 3, FailingConnections: 1, ActiveProviders: 2, ComboCount: 1, APIKeyCount: 1})
	if got != want {
		t.Fatalf("GetGatewayOverview() = %+v, want %+v", got, want)
	}

	plan := explainQueryPlan(t, database, gatewayOverviewQuery)
	usesErrorIndex := false
	for _, detail := range plan {
		t.Logf("plan: %s", detail)
		if strings.Contains(detail, "idx_pc_active_error") {
			usesErrorIndex = true
		}
		if strings.Contains(detail, "SCAN providerConnections") && !strings.Contains(detail, "USING") {
			t.Errorf("full providerConnections table scan: %q", detail)
		}
	}
	if !usesErrorIndex {
		t.Errorf("query plan %v does not use idx_pc_active_error", plan)
	}
}
