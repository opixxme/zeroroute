package dashboard

import (
	json "encoding/json/v2"
	"net/http"
	"testing"
)

func TestHandleCreateConnection_ReLoginProxyPool(t *testing.T) {
	tests := []struct {
		name       string
		body       string
		wantPool   string
		wantNested string
	}{
		{"name overwrite preserves pool", `{"provider":"codebuddy-intl","name":"Work","apiKey":"fresh","allowOverwrite":true}`, "pool-old", "pool-old"},
		{"duplicate replacement preserves pool", `{"provider":"codebuddy-intl","authType":"oauth","name":"Renamed","apiKey":"fresh","data":{"email":"user@example.test"},"replace":true}`, "pool-old", "pool-old"},
		{"explicit null clears pool", `{"provider":"codebuddy-intl","name":"Work","apiKey":"fresh","allowOverwrite":true,"proxyPoolId":null}`, "", ""},
		{"explicit empty clears pool", `{"provider":"codebuddy-intl","name":"Work","apiKey":"fresh","allowOverwrite":true,"proxyPoolId":""}`, "", ""},
		{"explicit pool replaces binding", `{"provider":"codebuddy-intl","name":"Work","apiKey":"fresh","allowOverwrite":true,"proxyPoolId":"pool-new"}`, "pool-new", ""},
		{"data binding takes precedence", `{"provider":"codebuddy-intl","name":"Work","apiKey":"fresh","allowOverwrite":true,"data":{"proxyPoolId":"pool-data"}}`, "pool-data", ""},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			repo, cleanup := setupTestDB(t)
			t.Cleanup(cleanup)
			seed := `{"apiKey":"old","email":"user@example.test","proxyPoolId":"pool-old","providerSpecificData":{"proxyPoolId":"pool-old","oldOnly":"discard"}}`
			if err := repo.CreateProviderConnectionFull("relogin", "codebuddy-intl", "apikey", "Work", nil, seed); err != nil {
				t.Fatal(err)
			}
			rec := postConnection(t, setupTestRouter(repo), tt.body)
			if rec.Code != http.StatusOK {
				t.Fatalf("relogin = %d: %s", rec.Code, rec.Body)
			}
			var response struct {
				ID string `json:"id"`
			}
			if err := json.Unmarshal(rec.Body.Bytes(), &response); err != nil {
				t.Fatal(err)
			}
			if response.ID != "relogin" {
				t.Fatalf("replaced id = %q, want relogin", response.ID)
			}
			stored, err := repo.GetProviderConnectionByID("relogin")
			if err != nil || stored == nil {
				t.Fatalf("read stored connection: %v", err)
			}
			var data struct {
				APIKey      string `json:"apiKey"`
				ProxyPoolID string `json:"proxyPoolId"`
				PSD         struct {
					ProxyPoolID string `json:"proxyPoolId"`
					OldOnly     string `json:"oldOnly"`
				} `json:"providerSpecificData"`
			}
			if err := json.Unmarshal([]byte(stored.Data), &data); err != nil {
				t.Fatal(err)
			}
			if data.APIKey != "fresh" || data.ProxyPoolID != tt.wantPool || data.PSD.ProxyPoolID != tt.wantNested || data.PSD.OldOnly != "" {
				t.Errorf("stored payload = %s; want fresh key and pools %q/%q, without old-only data", stored.Data, tt.wantPool, tt.wantNested)
			}
		})
	}
}
