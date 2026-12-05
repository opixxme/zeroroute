// 9RouterX — source port and modifications by https://github.com/yanstd888/ — https://t.me/aiclub_id
// ZRouterX — fork of 9RouterX by yanstd888 (https://github.com/yanstd888/9routerx), maintained by zaiyin (https://github.com/zaiyin/zrouterx)
package dashboard

import (
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"zrouterx/proxy/internal/proxyfitness"
)

func TestHandleProxyPoolFitnessEndpoints(t *testing.T) {
	proxyfitness.Reset()
	h := NewDashboardHandler(nil)

	get := func() *httptest.ResponseRecorder {
		req := httptest.NewRequest(http.MethodGet, "/api/proxy-pools/fitness", nil)
		rec := httptest.NewRecorder()
		h.HandleGetProxyPoolFitness(rec, req)
		return rec
	}
	post := func(handler func(http.ResponseWriter, *http.Request), path, body string) *httptest.ResponseRecorder {
		req := httptest.NewRequest(http.MethodPost, path, strings.NewReader(body))
		rec := httptest.NewRecorder()
		handler(rec, req)
		return rec
	}

	if rec := get(); rec.Code != http.StatusOK {
		t.Fatalf("GET fitness status = %d, want 200", rec.Code)
	} else if body := rec.Body.String(); !strings.Contains(body, `"enabled":true`) {
		t.Errorf("GET fitness body = %s, want enabled:true by default", body)
	}

	proxyfitness.MarkUnfit("pool-1", "gemini-web::auto", "test mark")
	if rec := get(); !strings.Contains(rec.Body.String(), "pool-1") {
		t.Errorf("GET fitness body = %s, want the recorded mark", rec.Body.String())
	}

	if rec := post(h.HandleClearProxyPoolFitness, "/api/proxy-pools/fitness/clear", `{"poolId":"pool-1"}`); rec.Code != http.StatusOK {
		t.Fatalf("POST clear status = %d, want 200", rec.Code)
	}
	if rec := get(); strings.Contains(rec.Body.String(), "pool-1") {
		t.Errorf("GET fitness body = %s, want the mark cleared", rec.Body.String())
	}

	if rec := post(h.HandleSetProxyPoolFitnessConfig, "/api/proxy-pools/fitness/config", `{"enabled":false}`); rec.Code != http.StatusOK {
		t.Fatalf("POST config status = %d, want 200", rec.Code)
	}
	if rec := get(); !strings.Contains(rec.Body.String(), `"enabled":false`) {
		t.Errorf("GET fitness body = %s, want enabled:false after disable", rec.Body.String())
	}
	if rec := post(h.HandleSetProxyPoolFitnessConfig, "/api/proxy-pools/fitness/config", `{}`); rec.Code != http.StatusBadRequest {
		t.Errorf("POST config without enabled = %d, want 400", rec.Code)
	}
	proxyfitness.SetEnabled(true)
}
