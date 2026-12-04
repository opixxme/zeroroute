// 9RouterX — port and modifications by https://github.com/yanstd888/ — https://t.me/aiclub_id
package providers

import (
	"encoding/json"
	"os"
	"testing"
)

// TestNousCatalogAgainstLiveFixture guards the Nous Test Connection regression:
// every catalogued model and the validation model must exist in the live
// /v1/models catalogue. The fixture is a manual probe taken 2026-11-30 (410
// models); the unit test never calls upstream.
func TestNousCatalogAgainstLiveFixture(t *testing.T) {
	raw, err := os.ReadFile("testdata/nous_models_live_2026-11-30.json")
	if err != nil {
		t.Fatalf("read fixture: %v", err)
	}
	var doc struct {
		Data []struct {
			ID string `json:"id"`
		} `json:"data"`
	}
	if err := json.Unmarshal(raw, &doc); err != nil {
		t.Fatalf("parse fixture: %v", err)
	}
	live := make(map[string]bool, len(doc.Data))
	for _, m := range doc.Data {
		live[m.ID] = true
	}
	for _, id := range ProviderModels["nous"] {
		if !live[id] {
			t.Errorf("nous catalog model %q is absent from live 2026-11-30 fixture", id)
		}
	}
	if !live[NousValidationModel] {
		t.Errorf("NousValidationModel %q is absent from live 2026-11-30 fixture", NousValidationModel)
	}
}
