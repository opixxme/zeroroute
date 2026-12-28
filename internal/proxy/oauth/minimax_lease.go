// 9RouterX — source port and modifications by https://github.com/yanstd888/ — https://t.me/aiclub_id
// ZRouterX — fork of 9RouterX by yanstd888 (https://github.com/yanstd888/9routerx), maintained by zaiyin (https://github.com/zaiyin/zrouterx)
package oauth

import (
	"context"
	"encoding/binary"
	"encoding/json"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"regexp"
	"strings"
	"sync"
	"time"

	"golang.org/x/sync/singleflight"
	"zrouterx/proxy/internal/envcompat"
)

// MiniMax Code lease auth — port of the MIBP fork's auth-lease client
// (mhiqrambg/9router-mibp-version, open-sse/services/minimaxCodeLease.js,
// itself adapted from MiniMax-AI/minimax-code packages/oauth-lease-protocol).
//
// A lease connection rides the MiniMax Code desktop app's sign-in instead of
// holding its own refresh token: the desktop broker owns refresh, the router
// only borrows a short-lived access token over a local named pipe (Windows)
// or unix domain socket, framed as 4-byte big-endian length + JSON. MiniMax
// refresh tokens are single-use, so borrowing — rather than owning — means
// the router and the desktop app can share an account without invalidating
// each other. The router never reads or writes credential files; it only
// reads the broker-published capability file and talks to the pipe.

// Lease protocol constants (MIBP parity).
const (
	// LeaseProtocolVersion is the only protocol version the broker speaks.
	LeaseProtocolVersion = 1
	// LeaseMaxFrameBytes caps one frame (MIBP: 64 KiB).
	LeaseMaxFrameBytes = 64 * 1024
	// LeaseMaxMinValidity is the longest lease we ask for (5 minutes).
	LeaseMaxMinValidity = 5 * time.Minute
	// LeaseStatusTimeout bounds a status probe; LeaseTimeout bounds a lease.
	LeaseStatusTimeout = 5 * time.Second
	LeaseTimeout       = 10 * time.Second
	// LeaseRefreshMargin: a cached token is re-minted while it still has
	// less than this much life left.
	LeaseRefreshMargin = 60 * time.Second
)

const (
	leaseSocketFile     = "mcode-auth-lease-v1.sock"
	leaseCapabilityFile = "mcode-auth-lease-v1.cap"
	leaseWindowsPipeFmt = `\\.\pipe\mcode-auth-lease-%s`
)

// LeaseError is a typed broker failure. Callers match it with errors.As and
// fail the request loudly: a lease connection has no stored token to fall
// back to, so forwarding unauthenticated would only produce a confusing
// upstream 401.
type LeaseError struct {
	Code string
	Msg  string
	Err  error
}

func (e *LeaseError) Error() string {
	if e.Msg != "" {
		return e.Msg
	}
	if e.Err != nil {
		return e.Err.Error()
	}
	return "minimax lease failed"
}

func (e *LeaseError) Unwrap() error { return e.Err }

func leaseError(code, format string, args ...any) *LeaseError {
	return &LeaseError{Code: code, Msg: fmt.Sprintf(format, args...)}
}

func leaseErrorWrap(code string, err error, format string, args ...any) *LeaseError {
	return &LeaseError{Code: code, Msg: fmt.Sprintf(format, args...), Err: err}
}

// LeaseAuthType is the authType a lease connection carries.
const LeaseAuthType = "mcode-lease"

// IsLeaseConnection reports whether a connection rides the desktop broker.
func IsLeaseConnection(authType string) bool { return authType == LeaseAuthType }

// ResolveMcodeDataDir resolves the desktop app's data dir for a connection:
// per-connection override → ZROUTERX_MINIMAX_DESKTOP_DATA_DIR →
// MINIMAX_DESKTOP_DATA_DIR (MIBP spelling) → ~/.minimax.
func ResolveMcodeDataDir(override string) string {
	if strings.TrimSpace(override) != "" {
		return filepath.Clean(strings.TrimSpace(override))
	}
	if v := strings.TrimSpace(envcompat.Getenv("ZEROROUTE_MINIMAX_DESKTOP_DATA_DIR")); v != "" {
		return filepath.Clean(v)
	}
	if v := strings.TrimSpace(os.Getenv("MINIMAX_DESKTOP_DATA_DIR")); v != "" {
		return filepath.Clean(v)
	}
	home, err := os.UserHomeDir()
	if err != nil || home == "" {
		return filepath.Join("~", ".minimax")
	}
	return filepath.Join(home, ".minimax")
}

// leaseEndpoint is where one desktop install publishes its broker.
type leaseEndpoint struct {
	address        string // unix socket path, or Windows pipe name
	capabilityFile string
}

// resolveLeaseEndpoint and exchangeLeaseFrame are platform-specific
// (minimax_lease_unix.go / minimax_lease_windows.go).

var capabilityRe = regexp.MustCompile(`^[A-Za-z0-9_-]{43}$`)

// readCapability reads the broker-published capability token. A missing or
// malformed file means the desktop app is not installed, not logged in, or
// not running — BROKER_UNAVAILABLE, never a hang.
func readCapability(capabilityFile string) (string, error) {
	raw, err := os.ReadFile(capabilityFile)
	if err != nil {
		return "", leaseErrorWrap("BROKER_UNAVAILABLE", err,
			"cannot read capability file %s: is the MiniMax Code desktop app installed and logged in on this machine?", capabilityFile)
	}
	cap := strings.TrimSpace(string(raw))
	if !capabilityRe.MatchString(cap) {
		return "", leaseError("BROKER_UNAVAILABLE", "capability file %s has unexpected content", capabilityFile)
	}
	return cap, nil
}

// encodeLeaseFrame prefixes a JSON payload with its 4-byte big-endian length.
func encodeLeaseFrame(value any) ([]byte, error) {
	payload, err := json.Marshal(value)
	if err != nil {
		return nil, leaseErrorWrap("INVALID_REQUEST", err, "marshal lease request")
	}
	if len(payload) == 0 || len(payload) > LeaseMaxFrameBytes {
		return nil, leaseError("INVALID_REQUEST", "frame payload out of bounds (%d bytes)", len(payload))
	}
	frame := make([]byte, 4+len(payload))
	binary.BigEndian.PutUint32(frame, uint32(len(payload)))
	copy(frame[4:], payload)
	return frame, nil
}

// decodeLeaseFrame reads one length-prefixed JSON frame from r.
func decodeLeaseFrame(r io.Reader) ([]byte, error) {
	var prefix [4]byte
	if _, err := io.ReadFull(r, prefix[:]); err != nil {
		return nil, leaseErrorWrap("BROKER_UNAVAILABLE", err, "broker closed the connection early")
	}
	n := binary.BigEndian.Uint32(prefix[:])
	if n == 0 || n > LeaseMaxFrameBytes {
		return nil, leaseError("PROTOCOL_MISMATCH", "broker sent an invalid frame length %d", n)
	}
	payload := make([]byte, n)
	if _, err := io.ReadFull(r, payload); err != nil {
		return nil, leaseErrorWrap("BROKER_UNAVAILABLE", err, "broker closed the connection mid-frame")
	}
	return payload, nil
}

type leaseRequest struct {
	Version       int    `json:"version"`
	RequestID     string `json:"requestId"`
	Capability    string `json:"capability"`
	Method        string `json:"method"`
	MinValidityMs int64  `json:"minValidityMs,omitempty"`
}

type leaseResponse struct {
	OK     bool `json:"ok"`
	Result struct {
		AccessToken string `json:"accessToken"`
		ExpiresAtMs int64  `json:"expiresAtMs"`
		Generation  int64  `json:"generation"`
		Status      string `json:"status"`
	} `json:"result"`
	Error *struct {
		Code string `json:"code"`
	} `json:"error"`
}

func leaseRequestID(prefix string) string {
	return fmt.Sprintf("zrx-%s-%d", prefix, time.Now().UnixNano())
}

// leaseCall sends one request and returns the decoded result. It validates
// the broker's ok flag the same way MIBP's assertOk does.
func leaseCall(ctx context.Context, dataDir, method string, minValidity time.Duration, timeout time.Duration) (*leaseResponse, error) {
	ep, err := resolveLeaseEndpoint(dataDir)
	if err != nil {
		return nil, err
	}
	capability, err := readCapability(ep.capabilityFile)
	if err != nil {
		return nil, err
	}
	minValidityMs := int64(minValidity / time.Millisecond)
	if minValidityMs < 0 {
		minValidityMs = 0
	}
	if max := int64(LeaseMaxMinValidity / time.Millisecond); minValidityMs > max {
		minValidityMs = max
	}
	frame, err := encodeLeaseFrame(leaseRequest{
		Version:       LeaseProtocolVersion,
		RequestID:     leaseRequestID(method),
		Capability:    capability,
		Method:        method,
		MinValidityMs: minValidityMs,
	})
	if err != nil {
		return nil, err
	}
	raw, err := exchangeLeaseFrame(ctx, ep, frame, timeout)
	if err != nil {
		return nil, err
	}
	var resp leaseResponse
	if err := json.Unmarshal(raw, &resp); err != nil {
		return nil, leaseErrorWrap("PROTOCOL_MISMATCH", err, "broker sent a non-JSON frame")
	}
	if !resp.OK {
		code := "INTERNAL_ERROR"
		if resp.Error != nil {
			switch resp.Error.Code {
			case "AUTH_REQUIRED", "BROKER_UNAVAILABLE", "CAPABILITY_REJECTED",
				"PROTOCOL_MISMATCH", "INVALID_REQUEST", "INTERNAL_ERROR":
				code = resp.Error.Code
			}
		}
		return nil, leaseError(code, "desktop authentication %s", strings.ToLower(strings.ReplaceAll(code, "_", " ")))
	}
	return &resp, nil
}

// LeaseStatus is what a broker status probe reports.
type LeaseStatus struct {
	Status      string
	Generation  int64
	ExpiresAtMs int64
}

// RequestLeaseStatus asks the broker whether it has a signed-in session.
// It is read-only: it never mints a token.
func RequestLeaseStatus(ctx context.Context, dataDir string) (*LeaseStatus, error) {
	resp, err := leaseCall(ctx, dataDir, "status", 0, LeaseStatusTimeout)
	if err != nil {
		return nil, err
	}
	return &LeaseStatus{
		Status:      resp.Result.Status,
		Generation:  resp.Result.Generation,
		ExpiresAtMs: resp.Result.ExpiresAtMs,
	}, nil
}

// LeaseToken is one borrowed access token.
type LeaseToken struct {
	AccessToken string
	ExpiresAtMs int64
	Generation  int64
}

// RequestLease mints one lease from the broker.
func RequestLease(ctx context.Context, dataDir string, minValidity time.Duration) (*LeaseToken, error) {
	resp, err := leaseCall(ctx, dataDir, "lease", minValidity, LeaseTimeout)
	if err != nil {
		return nil, err
	}
	if resp.Result.AccessToken == "" {
		return nil, leaseError("INTERNAL_ERROR", "broker returned an empty access token")
	}
	return &LeaseToken{
		AccessToken: resp.Result.AccessToken,
		ExpiresAtMs: resp.Result.ExpiresAtMs,
		Generation:  resp.Result.Generation,
	}, nil
}

// ─── Lease token cache ──────────────────────────────────────────────────────
// The broker owns refresh: we ask for a token valid for at least
// LeaseMaxMinValidity, keep it while it stays fresh, and drop it on upstream
// 401. One manager per data dir, so connections sharing one desktop install
// share one lease; concurrent minting collapses into one flight.

// leaseManager caches one leased token per desktop install.
type leaseManager struct {
	mu     sync.Mutex
	cached *LeaseToken
	group  singleflight.Group
}

var (
	leaseManagersMu sync.Mutex
	leaseManagers   = map[string]*leaseManager{}
)

func getLeaseManager(dataDir string) *leaseManager {
	leaseManagersMu.Lock()
	defer leaseManagersMu.Unlock()
	m, ok := leaseManagers[dataDir]
	if !ok {
		m = &leaseManager{}
		leaseManagers[dataDir] = m
	}
	return m
}

// GetLeaseToken returns a fresh-enough leased token for a desktop install,
// minting one when the cache is empty or within the refresh margin.
func GetLeaseToken(ctx context.Context, dataDir string) (*LeaseToken, error) {
	m := getLeaseManager(dataDir)
	m.mu.Lock()
	cached := m.cached
	m.mu.Unlock()
	if cached != nil && cached.AccessToken != "" &&
		time.Until(time.UnixMilli(cached.ExpiresAtMs)) > LeaseRefreshMargin {
		return cached, nil
	}
	v, err, _ := m.group.Do("lease", func() (any, error) {
		tok, err := RequestLease(ctx, dataDir, LeaseMaxMinValidity)
		if err != nil {
			return nil, err
		}
		m.mu.Lock()
		m.cached = tok
		m.mu.Unlock()
		return tok, nil
	})
	if err != nil {
		return nil, err
	}
	tok, ok := v.(*LeaseToken)
	if !ok || tok == nil {
		return nil, leaseError("INTERNAL_ERROR", "lease flight returned no token")
	}
	return tok, nil
}

// InvalidateLeaseToken drops the cached lease for a desktop install (e.g.
// after an upstream 401), so the next request mints a fresh one.
func InvalidateLeaseToken(dataDir string) {
	m := getLeaseManager(dataDir)
	m.mu.Lock()
	m.cached = nil
	m.mu.Unlock()
}

// ResetLeaseManagersForTest drops every cached manager (tests only).
func ResetLeaseManagersForTest() {
	leaseManagersMu.Lock()
	leaseManagers = map[string]*leaseManager{}
	leaseManagersMu.Unlock()
}
