//go:build windows

// 9RouterX — source port and modifications by https://github.com/yanstd888/ — https://t.me/aiclub_id
// ZRouterX — fork of 9RouterX by yanstd888 (https://github.com/yanstd888/9routerx), maintained by zaiyin (https://github.com/zaiyin/zrouterx)
package clientconfig

// fsyncDir is a no-op on Windows: opening a directory for sync fails with
// ERROR_ACCESS_DENIED there, and Windows already commits the rename through
// NtSetInformationFile. Reporting that failure would be noise on every write.
func fsyncDir(r rootFS, dir string) {}
