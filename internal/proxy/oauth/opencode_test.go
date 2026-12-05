// 9RouterX — this file is part of a port maintained by https://github.com/yanstd888/ — https://t.me/aiclub_id
// ZRouterX — fork of 9RouterX by yanstd888 (https://github.com/yanstd888/9routerx), maintained by zaiyin (https://github.com/zaiyin/zrouterx)
package oauth

import (
	"context"
	"net/http"
	"net/http/httptest"
	"net/url"
	"strings"
	"testing"
)

func TestRefreshOpencodeRegistered(t *testing.T) {
	if Get("opencode-server") == nil {
		t.Fatal("expected opencode-server refresher to be registered")
	}
}

func TestRefreshOpencode(t *testing.T) {
	var capturedForm url.Values
	ts := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Method != http.MethodPost {
			t.Errorf("expected POST, got %s", r.Method)
		}
		if err := r.ParseForm(); err != nil {
			t.Errorf("parse form: %v", err)
		}
		capturedForm = r.PostForm
		w.Header().Set("Content-Type", "application/json")
		_, _ = w.Write([]byte(`{"access_token":"new-access","refresh_token":"new-refresh","expires_in":3600,"token_type":"Bearer"}`))
	}))
	defer ts.Close()

	res, err := refreshOpencode(context.Background(), &Params{
		Client: ts.Client(), Provider: "opencode-server", RefreshToken: "old-refresh",
	}, ts.URL)
	if err != nil {
		t.Fatalf("refresh: %v", err)
	}
	if res.AccessToken != "new-access" || res.RefreshToken != "new-refresh" || res.ExpiresIn != 3600 {
		t.Fatalf("result = %+v", res)
	}
	if capturedForm.Get("grant_type") != "refresh_token" || capturedForm.Get("refresh_token") != "old-refresh" {
		t.Fatalf("form = %v, want grant_type=refresh_token + old refresh token", capturedForm)
	}
	if capturedForm.Get("client_id") != "opencode-cli" {
		t.Fatalf("client_id = %q, want opencode-cli", capturedForm.Get("client_id"))
	}
}

func TestRefreshOpencodeKeepsOldRefreshToken(t *testing.T) {
	ts := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		_, _ = w.Write([]byte(`{"access_token":"new-access","expires_in":3600}`))
	}))
	defer ts.Close()

	res, err := refreshOpencode(context.Background(), &Params{
		Client: ts.Client(), Provider: "opencode-server", RefreshToken: "old-refresh",
	}, ts.URL)
	if err != nil {
		t.Fatalf("refresh: %v", err)
	}
	if res.RefreshToken != "old-refresh" {
		t.Fatalf("refresh token = %q, want the original when the server does not rotate", res.RefreshToken)
	}
}

func TestRefreshOpencodeErrors(t *testing.T) {
	t.Run("no refresh token", func(t *testing.T) {
		if _, err := refreshOpencode(context.Background(), &Params{Provider: "opencode-server"}, "http://127.0.0.1:1"); err == nil {
			t.Fatal("expected an error with no refresh token")
		}
	})
	t.Run("rejected token", func(t *testing.T) {
		ts := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			w.WriteHeader(http.StatusBadRequest)
			_, _ = w.Write([]byte(`{"error":"invalid_grant"}`))
		}))
		defer ts.Close()
		res, err := refreshOpencode(context.Background(), &Params{
			Client: ts.Client(), Provider: "opencode-server", RefreshToken: "dead",
		}, ts.URL)
		if err == nil || res != nil {
			t.Fatalf("result = %+v, err = %v, want rejection", res, err)
		}
		if !strings.Contains(err.Error(), "re-login") {
			t.Fatalf("error = %v, want a re-login hint", err)
		}
	})
}
