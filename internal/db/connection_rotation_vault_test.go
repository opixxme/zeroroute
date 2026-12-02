package db

import (
	"strings"
	"testing"
)

// A saved replacement must survive the same hydrated reads used by requests.
func TestUpdateProviderConnectionRotatesSealedAPIKey(t *testing.T) {
	repo, _ := migrationEnv(t)
	const id = "rotation-vault-regression"
	const oldKey = "fixture-old-api-key"
	const newKey = "fixture-new-api-key"
	if err := repo.CreateProviderConnection(id, "openai", "apikey", "Account", oldKey); err != nil {
		t.Fatal(err)
	}
	if err := repo.UpdateProviderConnection(id, "Renamed", nil, true,
		`{"apiKey":"`+newKey+`","providerSpecificData":{"baseUrl":"https://example.invalid/v1"}}`); err != nil {
		t.Fatal(err)
	}
	conn, err := repo.GetProviderConnectionByID(id)
	if err != nil || conn == nil {
		t.Fatalf("read connection: %v", err)
	}
	fields, ok := decodeObject(conn.Data)
	if !ok || fields["apiKey"] != newKey {
		t.Error("saved replacement API key was not returned by the request reader")
	}
	if raw := rawConnectionData(t, repo, id); strings.Contains(raw, newKey) || strings.Contains(raw, oldKey) {
		t.Error("update left an API key unencrypted in data")
	}
}
