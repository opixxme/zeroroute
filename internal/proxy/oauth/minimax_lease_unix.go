// 9RouterX — source port and modifications by https://github.com/yanstd888/ — https://t.me/aiclub_id
// ZRouterX — fork of 9RouterX by yanstd888 (https://github.com/yanstd888/9routerx), maintained by zaiyin (https://github.com/zaiyin/zrouterx)
//go:build !windows

package oauth

import (
	"context"
	"net"
	"path/filepath"
	"time"
)

// resolveLeaseEndpoint maps a data dir to its unix socket + capability file:
// <dataDir>/run/mcode-auth-lease-v1.sock and .../mcode-auth-lease-v1.cap.
func resolveLeaseEndpoint(dataDir string) (leaseEndpoint, error) {
	if !filepath.IsAbs(dataDir) {
		return leaseEndpoint{}, leaseError("INVALID_REQUEST", "dataDir must be an absolute path")
	}
	run := filepath.Join(filepath.Clean(dataDir), "run")
	return leaseEndpoint{
		address:        filepath.Join(run, leaseSocketFile),
		capabilityFile: filepath.Join(run, leaseCapabilityFile),
	}, nil
}

// exchangeLeaseFrame writes one frame to the broker socket and reads the
// single response frame. A missing socket or a silent broker fails fast with
// BROKER_UNAVAILABLE — it never hangs.
func exchangeLeaseFrame(ctx context.Context, ep leaseEndpoint, frame []byte, timeout time.Duration) ([]byte, error) {
	dialer := net.Dialer{Timeout: timeout}
	conn, err := dialer.DialContext(ctx, "unix", ep.address)
	if err != nil {
		return nil, leaseErrorWrap("BROKER_UNAVAILABLE", err,
			"cannot reach auth broker at %s: is the MiniMax Code desktop app running?", ep.address)
	}
	defer conn.Close()
	if deadline, ok := ctx.Deadline(); ok {
		_ = conn.SetDeadline(deadline)
	} else {
		_ = conn.SetDeadline(time.Now().Add(timeout))
	}
	if _, err := conn.Write(frame); err != nil {
		return nil, leaseErrorWrap("BROKER_UNAVAILABLE", err, "cannot write to auth broker at %s", ep.address)
	}
	return decodeLeaseFrame(conn)
}
