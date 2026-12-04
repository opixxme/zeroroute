// 9RouterX — port and modifications by https://github.com/yanstd888/ — https://t.me/aiclub_id
package providers

import (
	json "encoding/json/v2"
	"os"
	"testing"
)

// TestFreeTierCatalogGuards cross-checks the dashboard's free-tier catalog
// against the server registry without importing TypeScript. The fixture is
// generated from web/src/lib/freeTierCatalog.ts; a row that points at a
// provider the gateway cannot resolve would render a live counter that never
// moves, and two rows on one pool with different poolKeys would double-count
// the headline.
func TestFreeTierCatalogGuards(t *testing.T) {
	raw, err := os.ReadFile("testdata/freetier_provider_ids.json")
	if err != nil {
		t.Fatalf("read fixture: %v", err)
	}
	var doc struct {
		Rows []struct {
			ProviderID string `json:"providerId"`
			PoolKey    string `json:"poolKey"`
		} `json:"rows"`
	}
	if err := json.Unmarshal(raw, &doc); err != nil {
		t.Fatalf("parse fixture: %v", err)
	}
	if len(doc.Rows) == 0 {
		t.Fatal("fixture has no rows")
	}
	// G-1: every providerId must resolve to a KnownProviders entry.
	for _, row := range doc.Rows {
		if _, ok := KnownProviders[row.ProviderID]; !ok {
			t.Errorf("free-tier row %q has no KnownProviders entry", row.ProviderID)
		}
	}
	// G-2: a providerId may repeat only when the rows share a poolKey.
	pools := make(map[string]string)
	for _, row := range doc.Rows {
		if prev, ok := pools[row.ProviderID]; ok && prev != row.PoolKey {
			t.Errorf("providerId %q appears in pools %q and %q", row.ProviderID, prev, row.PoolKey)
		}
		pools[row.ProviderID] = row.PoolKey
	}
}
