// 9RouterX — derived from the work of https://github.com/yanstd888/ — port and modifications by the maintainers — https://t.me/aiclub_id
// ZRouterX — fork of 9RouterX by yanstd888 (https://github.com/yanstd888/9routerx), maintained by zaiyin (https://github.com/zaiyin/zrouterx)
package proxy

import (
	"net/http"
	"net/url"
	"testing"
)

func TestProxyURLForTransport(t *testing.T) {
	proxyTarget, _ := url.Parse("http://127.0.0.1:8888")
	fixed := &http.Transport{Proxy: http.ProxyURL(proxyTarget)}
	plain := &http.Transport{}

	tests := []struct {
		name string
		rt   http.RoundTripper
		want string
	}{
		{name: "nil transport dials direct", rt: nil, want: ""},
		{name: "plain transport dials direct", rt: plain, want: ""},
		{name: "fixed proxy transport", rt: fixed, want: "http://127.0.0.1:8888"},
		{
			name: "fallback transport unwraps to base proxy",
			rt:   NewFallbackTransport(fixed),
			want: "http://127.0.0.1:8888",
		},
		{
			name: "fallback transport over plain base dials direct",
			rt:   NewFallbackTransport(plain),
			want: "",
		},
		{
			name: "strict-pool wrapper unwraps to pool proxy",
			rt:   forbidDirectReplayTransport{base: fixed},
			want: "http://127.0.0.1:8888",
		},
		{
			name: "unknown wrapper dials direct",
			rt:   roundTripperFunc(func(*http.Request) (*http.Response, error) { return nil, nil }),
			want: "",
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			if got := ProxyURLForTransport(tt.rt); got != tt.want {
				t.Errorf("ProxyURLForTransport() = %q, want %q", got, tt.want)
			}
		})
	}
}

type roundTripperFunc func(*http.Request) (*http.Response, error)

func (f roundTripperFunc) RoundTrip(req *http.Request) (*http.Response, error) {
	return f(req)
}
