package handlers

import (
	"net/http"
	"testing"

	"zrouterx/proxy/internal/db"
)

func TestRequestDetails_AccountLabelsWithoutInventory(t *testing.T) {
	database, cleanup := setupTestDB(t)
	defer cleanup()
	repo := db.NewRepo(database)
	if err := repo.CreateProviderConnection("conn-1", "openai", "apikey", "Current account", "synthetic-secret"); err != nil {
		t.Fatal(err)
	}
	cases := []struct{ id, body, want string }{
		{"historical", `{"connectionId":"conn-1","tokens":{}}`, "Current account"},
		{"recorded", `{"connectionId":"conn-1","account":"Recorded account","tokens":{}}`, "Recorded account"},
		{"old-without-json-id", `{"tokens":{}}`, "Current account"},
		{"recorded-name", `{"connectionId":"conn-1","connName":"Original name","tokens":{}}`, "Original name"},
		{"uuid-account-recorded-name", `{"connectionId":"conn-1","account":"conn-1","connName":"Original name","tokens":{}}`, "Original name"},
	}
	for _, tc := range cases {
		seedDetailRow(t, repo, tc.id, tc.body)
	}
	payload := detailsList(t, repo, "?limit=20")
	for _, raw := range payload["details"].([]any) {
		item := raw.(map[string]any)
		for _, tc := range cases {
			if item["id"] != tc.id {
				continue
			}
			if item["account"] != tc.want {
				t.Errorf("list %s account=%v want=%s", tc.id, item["account"], tc.want)
			}
			status, detail := detailByID(t, repo, tc.id)
			if status != http.StatusOK {
				t.Fatalf("detail status=%d", status)
			}
			label := detail["account"]
			if label == nil || label == "" {
				label = detail["connName"]
			}
			if label != tc.want {
				t.Errorf("detail %s label=%v want=%s", tc.id, label, tc.want)
			}
		}
	}
	if err := repo.DeleteProviderConnection("conn-1"); err != nil {
		t.Fatal(err)
	}
	payload = detailsList(t, repo, "?limit=20")
	for _, raw := range payload["details"].([]any) {
		item := raw.(map[string]any)
		if (item["id"] == "historical" || item["id"] == "old-without-json-id") && item["account"] != "conn-1" {
			t.Errorf("deleted account fallback=%v", item["account"])
		}
		if item["id"] == "recorded-name" && item["account"] != "Original name" {
			t.Errorf("recorded name lost after deletion: %v", item["account"])
		}
	}
}
