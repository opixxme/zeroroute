---
bump: patch
---

fix(providers): bound OAuth token refresh time + body size

`RefreshToken` used `http.PostForm`, which goes through `http.DefaultClient`
with no timeout, and read the response with an uncapped `io.ReadAll`. A hung
token endpoint blocked the caller (typically a chat request handler) with no
deadline, and a large body could buffer without bound before returning.

The call now uses a dedicated `http.Client{Timeout: 10s}` with a proper
`context.Background()` request, and the body is read through
`io.LimitReader(…, 4 KiB)` — matching the pattern `catalog_sync.go` and
`zed.go` already use for outbound calls.
