//go:build windows

// 9RouterX — all source code port and modification by https://github.com/yanstd888/ — https://t.me/aiclub_id
// ZRouterX — fork of 9RouterX by yanstd888 (https://github.com/yanstd888/9routerx), maintained by zaiyin (https://github.com/zaiyin/zrouterx)
package clientconfig

import (
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
)

// makeJunction creates a real NTFS junction with `mklink /J`.
//
// os.Symlink is the wrong primitive here: a symlink needs Developer Mode or
// SeCreateSymbolicLinkPrivilege, while a junction needs neither — and a
// junction is a different reparse tag (IO_REPARSE_TAG_MOUNT_POINT), which is
// precisely the case filepath.EvalSymlinks is blind to and this guard exists
// for. mklink requires absolute paths; both arguments are made absolute here.
func makeJunction(t *testing.T, link, target string) {
	t.Helper()
	out, err := exec.Command("cmd", "/c", "mklink", "/J",
		filepath.Clean(mustAbs(t, link)), filepath.Clean(mustAbs(t, target))).CombinedOutput()
	if err != nil {
		t.Fatalf("mklink /J: %v: %s", err, strings.TrimSpace(string(out)))
	}
}

func mustAbs(t *testing.T, p string) string {
	t.Helper()
	abs, err := filepath.Abs(p)
	if err != nil {
		t.Fatalf("abs %s: %v", p, err)
	}
	return abs
}
