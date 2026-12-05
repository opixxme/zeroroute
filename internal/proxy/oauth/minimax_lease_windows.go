// 9RouterX — source port and modifications by https://github.com/yanstd888/ — https://t.me/aiclub_id
// ZRouterX — fork of 9RouterX by yanstd888 (https://github.com/yanstd888/9routerx), maintained by zaiyin (https://github.com/zaiyin/zrouterx)
//go:build windows

package oauth

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"time"

	"golang.org/x/sys/windows"
)

// resolveLeaseEndpoint maps a data dir to its named pipe + capability file.
// The broker names its pipe after the lowercased, normalized data dir —
// forward-slash joins hash to a different pipe, so the path is normalized
// exactly like the official client does (MIBP parity).
func resolveLeaseEndpoint(dataDir string) (leaseEndpoint, error) {
	if !filepath.IsAbs(dataDir) {
		return leaseEndpoint{}, leaseError("INVALID_REQUEST", "dataDir must be an absolute path on Windows")
	}
	canonical := strings.TrimRight(filepath.Clean(dataDir), `\/`)
	digest := sha256.Sum256([]byte(strings.ToLower(canonical)))
	pipe := fmt.Sprintf(leaseWindowsPipeFmt, hex.EncodeToString(digest[:])[:16])
	return leaseEndpoint{
		address:        pipe,
		capabilityFile: filepath.Join(canonical, "run", leaseCapabilityFile),
	}, nil
}

// exchangeLeaseFrame writes one frame to the broker pipe and reads the single
// response frame. x/sys/windows has no net.Conn for named pipes, so the pipe
// is opened with CreateFile and the exchange runs in a goroutine: the timeout
// (or context cancellation) abandons it, and closing the file unblocks the
// pending read. A missing pipe or a silent broker fails fast with
// BROKER_UNAVAILABLE — it never hangs.
func exchangeLeaseFrame(ctx context.Context, ep leaseEndpoint, frame []byte, timeout time.Duration) ([]byte, error) {
	name, err := windows.UTF16PtrFromString(ep.address)
	if err != nil {
		return nil, leaseErrorWrap("INVALID_REQUEST", err, "invalid pipe name %s", ep.address)
	}
	handle, err := windows.CreateFile(name,
		windows.GENERIC_READ|windows.GENERIC_WRITE, 0, nil, windows.OPEN_EXISTING, 0, 0)
	if err != nil {
		return nil, leaseErrorWrap("BROKER_UNAVAILABLE", err,
			"cannot reach auth broker at %s: is the MiniMax Code desktop app running?", ep.address)
	}
	f := os.NewFile(uintptr(handle), ep.address)
	defer f.Close()

	type result struct {
		raw []byte
		err error
	}
	ch := make(chan result, 1)
	go func() {
		if _, werr := f.Write(frame); werr != nil {
			ch <- result{err: leaseErrorWrap("BROKER_UNAVAILABLE", werr, "cannot write to auth broker at %s", ep.address)}
			return
		}
		raw, rerr := decodeLeaseFrame(f)
		ch <- result{raw: raw, err: rerr}
	}()

	timer := time.NewTimer(timeout)
	defer timer.Stop()
	select {
	case r := <-ch:
		return r.raw, r.err
	case <-timer.C:
		return nil, leaseError("BROKER_UNAVAILABLE", "broker did not respond within %s", timeout)
	case <-ctx.Done():
		return nil, leaseErrorWrap("BROKER_UNAVAILABLE", ctx.Err(), "lease exchange cancelled")
	}
}
