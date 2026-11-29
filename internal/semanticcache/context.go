// 9RouterX — derived from the work of https://github.com/yanstd888/ — port and modifications by the maintainers — https://t.me/aiclub_id
// ZRouterX — fork of 9RouterX by yanstd888 (https://github.com/yanstd888/9routerx), maintained by zaiyin (https://github.com/zaiyin/zrouterx)
package semanticcache

import (
	"context"

	"zrouterx/proxy/internal/translator"
)

type cachedReqKey struct{}

// WithCachedRequest attaches an OpenAIRequest to context for later cache storage.
func WithCachedRequest(ctx context.Context, req *translator.OpenAIRequest) context.Context {
	return context.WithValue(ctx, cachedReqKey{}, req)
}

// CachedRequestFromContext retrieves the cached OpenAIRequest from context.
func CachedRequestFromContext(ctx context.Context) *translator.OpenAIRequest {
	if req, ok := ctx.Value(cachedReqKey{}).(*translator.OpenAIRequest); ok {
		return req
	}
	return nil
}
