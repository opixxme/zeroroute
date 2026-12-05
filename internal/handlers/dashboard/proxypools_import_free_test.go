// 9RouterX — this file is part of a port maintained by https://github.com/yanstd888/ — https://t.me/aiclub_id
// ZRouterX — fork of 9RouterX by yanstd888 (https://github.com/yanstd888/9routerx), maintained by zaiyin (https://github.com/zaiyin/zrouterx)
package dashboard

import (
	"context"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	json "encoding/json/v2"

	"github.com/go-chi/chi/v5"
)

func postImportFree(t *testing.T, router chi.Router, poolID, body string) *httptest.ResponseRecorder {
	t.Helper()
	req := httptest.NewRequest(http.MethodPost, "/api/proxy-pools/"+poolID+"/import-free", strings.NewReader(body))
	rec := httptest.NewRecorder()
	router.ServeHTTP(rec, req)
	return rec
}

func decodeImportFree(t *testing.T, rec *httptest.ResponseRecorder) map[string]any {
	t.Helper()
	var out map[string]any
	if err := json.Unmarshal(rec.Body.Bytes(), &out); err != nil {
		t.Fatalf("decode import-free response: %v (body %s)", err, rec.Body.String())
	}
	return out
}

// TestFreeProxyImportURL pins the list URLs: FreeProxyDB's subscribe feed
// with the protocol + count, VPSLab's per-protocol raw .txt file.
func TestFreeProxyImportURL(t *testing.T) {
	origFree, origVPS := freeProxyDBSubscribeBaseURL, vpsLabListBaseURL
	t.Cleanup(func() { freeProxyDBSubscribeBaseURL, vpsLabListBaseURL = origFree, origVPS })
	freeProxyDBSubscribeBaseURL = "https://freeproxydb.com/api/proxy/subscribe"
	vpsLabListBaseURL = "https://raw.githubusercontent.com/VPSLabCloud/VPSLab-Free-Proxy-List/main"

	u, err := freeProxyImportURL("freeproxydb", "socks5", 50)
	if err != nil {
		t.Fatalf("freeproxydb url: %v", err)
	}
	if !strings.Contains(u, "count=50") || !strings.Contains(u, "protocol=socks5") || !strings.Contains(u, "subscribe_format=original") {
		t.Errorf("freeproxydb url = %q, want count/protocol/subscribe_format params", u)
	}
	u, err = freeProxyImportURL("vpslab", "socks5", 50)
	if err != nil {
		t.Fatalf("vpslab url: %v", err)
	}
	if u != "https://raw.githubusercontent.com/VPSLabCloud/VPSLab-Free-Proxy-List/main/socks5_all.txt" {
		t.Errorf("vpslab url = %q", u)
	}
	if _, err := freeProxyImportURL("unknown", "http", 10); err == nil {
		t.Error("unknown source built a URL, want an error")
	}
}

// TestImportFreeProxiesIngestsWithoutProbe: VPSLab lines are bare ip:port,
// so the requested protocol is prefixed before normalizing; duplicates
// inside the batch collapse; with probe off the batch is stored as-is.
func TestImportFreeProxiesIngestsWithoutProbe(t *testing.T) {
	_, router, done := harvestFixture(t, true, true)
	defer done()
	poolID := createHarvestPool(t, router, "free", "http://127.0.0.1:1")

	var fetchedURL string
	origFetch := freeProxyListFetch
	t.Cleanup(func() { freeProxyListFetch = origFetch })
	freeProxyListFetch = func(ctx context.Context, rawURL string) ([]string, error) {
		fetchedURL = rawURL
		return []string{"1.2.3.4:8080", "5.6.7.8:3128", "1.2.3.4:8080"}, nil
	}

	rec := postImportFree(t, router, poolID, `{"source":"vpslab","protocol":"http","limit":100,"probe":false}`)
	if rec.Code != http.StatusOK {
		t.Fatalf("POST import-free status = %d, body = %s", rec.Code, rec.Body.String())
	}
	if !strings.HasSuffix(fetchedURL, "/http_all.txt") {
		t.Errorf("fetched url = %q, want the http_all.txt list", fetchedURL)
	}
	out := decodeImportFree(t, rec)
	if out["source"] != "vpslab" || out["fetched"] != float64(3) || out["added"] != float64(2) {
		t.Errorf("import-free response = %v, want source vpslab / fetched 3 / added 2 (duplicate collapsed)", out)
	}
	if out["poolSize"] != float64(3) {
		t.Errorf("poolSize = %v, want 3 (seed entry + 2 imported)", out["poolSize"])
	}
}

// TestImportFreeProxiesDedupesAgainstPool: an entry the pool already holds
// is not ingested twice.
func TestImportFreeProxiesDedupesAgainstPool(t *testing.T) {
	_, router, done := harvestFixture(t, true, true)
	defer done()
	poolID := createHarvestPool(t, router, "free", "http://1.2.3.4:8080")

	origFetch := freeProxyListFetch
	t.Cleanup(func() { freeProxyListFetch = origFetch })
	freeProxyListFetch = func(ctx context.Context, rawURL string) ([]string, error) {
		return []string{"http://1.2.3.4:8080", "http://9.9.9.9:8080"}, nil
	}

	rec := postImportFree(t, router, poolID, `{"source":"freeproxydb","protocol":"http","probe":false}`)
	if rec.Code != http.StatusOK {
		t.Fatalf("POST import-free status = %d, body = %s", rec.Code, rec.Body.String())
	}
	out := decodeImportFree(t, rec)
	if out["added"] != float64(1) {
		t.Errorf("added = %v, want 1 (the entry already in the pool is skipped)", out["added"])
	}
}

// TestImportFreeProxiesProbeDropsDead: with probing on (the default), a
// candidate on a dead port is dropped instead of stored.
func TestImportFreeProxiesProbeDropsDead(t *testing.T) {
	_, router, done := harvestFixture(t, true, true)
	defer done()
	poolID := createHarvestPool(t, router, "free", "http://127.0.0.1:1")
	dead1 := deadPort(t)
	dead2 := deadPort(t)

	origFetch := freeProxyListFetch
	t.Cleanup(func() { freeProxyListFetch = origFetch })
	freeProxyListFetch = func(ctx context.Context, rawURL string) ([]string, error) {
		return []string{dead1, dead2}, nil
	}

	rec := postImportFree(t, router, poolID, `{"source":"vpslab","protocol":"http"}`)
	if rec.Code != http.StatusOK {
		t.Fatalf("POST import-free status = %d, body = %s", rec.Code, rec.Body.String())
	}
	out := decodeImportFree(t, rec)
	if out["added"] != float64(2) || out["dropped"] != float64(2) || out["alive"] != float64(0) {
		t.Errorf("import-free response = %v, want added 2 / dropped 2 / alive 0", out)
	}
	if out["poolSize"] != float64(1) {
		t.Errorf("poolSize = %v, want 1 (only the seed entry survives; dead entries are not stored)", out["poolSize"])
	}
}

// TestImportFreeProxiesRejectsBadInput: unknown source, unknown protocol,
// missing pool.
func TestImportFreeProxiesRejectsBadInput(t *testing.T) {
	_, router, done := harvestFixture(t, true, true)
	defer done()
	poolID := createHarvestPool(t, router, "free", "http://127.0.0.1:1")

	for _, tc := range []struct {
		name string
		pool string
		body string
		want int
	}{
		{"unknown source", poolID, `{"source":"shady-list"}`, http.StatusBadRequest},
		{"unknown protocol", poolID, `{"source":"vpslab","protocol":"ftp"}`, http.StatusBadRequest},
		{"missing source", poolID, `{}`, http.StatusBadRequest},
		{"missing pool", "no-such-pool", `{"source":"vpslab"}`, http.StatusNotFound},
		{"invalid json", poolID, `{oops`, http.StatusBadRequest},
	} {
		t.Run(tc.name, func(t *testing.T) {
			rec := postImportFree(t, router, tc.pool, tc.body)
			if rec.Code != tc.want {
				t.Errorf("POST import-free status = %d, want %d (body %s)", rec.Code, tc.want, rec.Body.String())
			}
		})
	}
}

// A failed list fetch is a 502, not a stored empty batch.
func TestImportFreeProxiesFetchFailure(t *testing.T) {
	_, router, done := harvestFixture(t, true, true)
	defer done()
	poolID := createHarvestPool(t, router, "free", "http://127.0.0.1:1")

	origFetch := freeProxyListFetch
	t.Cleanup(func() { freeProxyListFetch = origFetch })
	freeProxyListFetch = func(ctx context.Context, rawURL string) ([]string, error) {
		return nil, context.DeadlineExceeded
	}
	rec := postImportFree(t, router, poolID, `{"source":"freeproxydb"}`)
	if rec.Code != http.StatusBadGateway {
		t.Errorf("POST import-free status = %d, want 502 (body %s)", rec.Code, rec.Body.String())
	}
}

// The limit clamps to the harvest batch bound, so one import cannot flood
// the pool with five hundred dead entries at a time — it is already the max.
func TestImportFreeProxiesLimitClamped(t *testing.T) {
	_, router, done := harvestFixture(t, true, true)
	defer done()
	poolID := createHarvestPool(t, router, "free", "http://127.0.0.1:1")

	var fetchedURL string
	origFetch := freeProxyListFetch
	t.Cleanup(func() { freeProxyListFetch = origFetch })
	freeProxyListFetch = func(ctx context.Context, rawURL string) ([]string, error) {
		fetchedURL = rawURL
		return []string{}, nil
	}
	rec := postImportFree(t, router, poolID, `{"source":"freeproxydb","limit":99999,"probe":false}`)
	if rec.Code != http.StatusOK {
		t.Fatalf("POST import-free status = %d, body = %s", rec.Code, rec.Body.String())
	}
	if !strings.Contains(fetchedURL, "count=500") {
		t.Errorf("fetched url = %q, want count clamped to 500", fetchedURL)
	}
}
