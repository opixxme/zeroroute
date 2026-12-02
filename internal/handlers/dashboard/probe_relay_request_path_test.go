package dashboard

import (
	"net/http"
	"net/http/httptest"
	"testing"
)

func TestProbeRelayClientUsesActualRequestPath(t *testing.T) {
	relay := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Header.Get("x-relay-path") != "/v1/models?limit=5" {
			t.Errorf("forwarded path = %q, want actual models request", r.Header.Get("x-relay-path"))
		}
		if r.Header.Get("x-relay-target") != "https://provider.example" {
			t.Error("provider origin changed")
		}
		if r.Header.Get("Authorization") != "Bearer fixture" {
			t.Error("authorization not preserved")
		}
		w.WriteHeader(http.StatusOK)
	}))
	defer relay.Close()
	client := newProbeRelayClient(relay.URL, "https://provider.example/v1")
	req, _ := http.NewRequest(http.MethodGet, "https://provider.example/v1/models?limit=5", nil)
	req.Header.Set("Authorization", "Bearer fixture")
	resp, err := client.Do(req)
	if err != nil {
		t.Fatal(err)
	}
	resp.Body.Close()
	if req.URL.Path != "/v1/models" || req.URL.RawQuery != "limit=5" {
		t.Error("original request URL was mutated")
	}
}
