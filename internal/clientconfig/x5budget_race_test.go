//go:build race

// 9RouterX — this file is part of a port maintained by https://github.com/yanstd888/ — https://t.me/aiclub_id
// ZRouterX — fork of 9RouterX by yanstd888 (https://github.com/yanstd888/9routerx), maintained by zaiyin (https://github.com/zaiyin/zrouterx)
package clientconfig

import "time"

// x5Budget under the race detector. See x5budget_norace_test.go.
const x5Budget = 30 * time.Second
