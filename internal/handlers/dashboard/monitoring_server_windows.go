//go:build windows

// 9RouterX — source port and modifications by https://github.com/yanstd888/ — https://t.me/aiclub_id
// ZRouterX — fork of 9RouterX by yanstd888 (https://github.com/yanstd888/9routerx), maintained by zaiyin (https://github.com/zaiyin/zrouterx)
package dashboard

// diskStats is a no-op on Windows: syscall.Statfs does not exist there, and
// the Monitoring page shows zeros ("disk unknown") instead of failing the
// cross-build for one card.
func diskStats(path string) (total, free uint64) {
	return 0, 0
}
