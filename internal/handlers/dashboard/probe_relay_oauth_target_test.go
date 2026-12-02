package dashboard

import (
	"net/http"
	"net/http/httptest"
	"testing"
)

func TestProbeRelayClientResolvesOAuthTarget(t *testing.T) {
	var targets, paths []string
	relay := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		targets = append(targets, r.Header.Get("x-relay-target"))
		paths = append(paths, r.Header.Get("x-relay-path"))
		w.WriteHeader(200)
	}))
	defer relay.Close()
	client := newProbeRelayClient(relay.URL, "")
	if client == nil {
		t.Fatal("OAuth connection without custom base URL silently bypasses relay")
	}
	for _, u := range []string{"https://auth.example/oauth2/token", "https://api.example/v1/models?limit=1"} {
		req, _ := http.NewRequest("GET", u, nil)
		resp, err := client.Do(req)
		if err != nil {
			t.Fatal(err)
		}
		resp.Body.Close()
	}
	if len(targets) != 2 || targets[0] != "https://auth.example" || targets[1] != "https://api.example" || paths[0] != "/oauth2/token" || paths[1] != "/v1/models?limit=1" {
		t.Fatalf("wrong relay targets %v %v", targets, paths)
	}
}
