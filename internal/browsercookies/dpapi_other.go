//go:build !windows

// 9RouterX — this file is part of a port maintained by https://github.com/yanstd888/ — https://t.me/aiclub_id
// ZRouterX — fork of 9RouterX by yanstd888 (https://github.com/yanstd888/9routerx), maintained by zaiyin (https://github.com/zaiyin/zrouterx)
package browsercookies

import "fmt"

// dpapiUnprotect opens a DPAPI blob.
//
// DPAPI is Windows' own protection for secrets, and it only opens under
// Windows. On the other platforms a browser's key is in the platform's secret
// store instead, and this is never reached.
func dpapiUnprotect(_ []byte) ([]byte, error) {
	return nil, fmt.Errorf("DPAPI is only available on Windows")
}
