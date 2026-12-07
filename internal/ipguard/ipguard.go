// 9RouterX — source port and modifications by https://github.com/yanstd888/ — https://t.me/aiclub_id
// ZRouterX — fork of 9RouterX by yanstd888 (https://github.com/yanstd888/9routerx), maintained by zaiyin (https://github.com/zaiyin/zrouterx)
//
// Package ipguard is the Admin spam/abuse panel's enforcement side (9Router
// Pro Priority 5 port): an operator-managed IP blocklist plus a bounded
// in-memory ranking of the heaviest callers.
//
// The blocklist is durable (the ipBlacklist table); the ranking is not — it
// counts requests since the process started, like Pro's in-memory windows,
// and the Admin page says so. A blocked IP is refused with 403 on every
// public LLM endpoint before any provider call; the dashboard login is never
// gated by it, so an operator who blocks their own LAN address can always
// get back in and unblock it.
package ipguard

import (
	"fmt"
	"net/http"
	"net/netip"
	"sort"
	"strings"
	"sync"
	"time"

	"zrouterx/proxy/internal/auth"
	"zrouterx/proxy/internal/db"
	"zrouterx/proxy/internal/handlerutil"
)

// maxTrackedIPs bounds the ranking map: one-off probes from thousands of
// unique IPs must not grow it forever. The least-recently-seen IP is evicted
// when the cap is hit.
const maxTrackedIPs = 512

// maxKeysPerIP bounds the masked-key set kept per IP in the ranking.
const maxKeysPerIP = 8

// IPRanking is one row of the spam/abuse ranking: a caller IP, its volume
// since the process started, and the masked keys it presented. Country is
// deliberately absent: the gateway ships no GeoIP database, and a guessed
// country would be a fabrication.
type IPRanking struct {
	IP          string    `json:"ip"`
	Requests    int64     `json:"requests"`
	Errors      int64     `json:"errors"`
	RateLimited int64     `json:"rateLimited"`
	LastSeen    time.Time `json:"lastSeen"`
	Keys        []string  `json:"keys"`
	Blocked     bool      `json:"blocked"`
}

type ipStats struct {
	requests    int64
	errors      int64
	rateLimited int64
	lastSeen    time.Time
	keys        map[string]struct{}
}

// Store holds the durable blocklist (loaded from the database) and the
// in-memory caller ranking. Every method is safe for concurrent use.
type Store struct {
	repo *db.Repo

	mu      sync.RWMutex
	blocked map[string]db.BlockedIP
	stats   map[string]*ipStats
}

// NewStore loads the durable blocklist. A database without the table yet, or
// a read failure, starts with an empty in-memory list: the blocklist is
// advisory state, and the next Block call persists its row (creating the
// table on boot covers the normal path).
func NewStore(repo *db.Repo) *Store {
	s := &Store{repo: repo, blocked: map[string]db.BlockedIP{}, stats: map[string]*ipStats{}}
	if repo != nil {
		if rows, err := repo.ListBlockedIPs(); err == nil {
			for _, b := range rows {
				s.blocked[b.IP] = b
			}
		}
	}
	return s
}

// Reload re-reads the durable blocklist, replacing the in-memory copy.
func (s *Store) Reload() error {
	if s.repo == nil {
		return nil
	}
	rows, err := s.repo.ListBlockedIPs()
	if err != nil {
		return err
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	next := make(map[string]db.BlockedIP, len(rows))
	for _, b := range rows {
		next[b.IP] = b
	}
	s.blocked = next
	return nil
}

// IsBlocked reports whether the IP is currently blocked. "unknown" (an
// unresolvable client address) is never blocked: it would refuse traffic
// whose origin the gateway cannot even name.
func (s *Store) IsBlocked(ip string) bool {
	if ip == "" || ip == "unknown" {
		return false
	}
	s.mu.RLock()
	defer s.mu.RUnlock()
	_, ok := s.blocked[ip]
	return ok
}

// ListBlocked returns every blocked IP, newest first.
func (s *Store) ListBlocked() []db.BlockedIP {
	s.mu.RLock()
	defer s.mu.RUnlock()
	out := make([]db.BlockedIP, 0, len(s.blocked))
	for _, b := range s.blocked {
		out = append(out, b)
	}
	sort.Slice(out, func(i, j int) bool { return out[i].CreatedAt > out[j].CreatedAt })
	return out
}

// errInvalidIP reports an address the blocklist refuses.
func errInvalidIP(ip string) error {
	return fmt.Errorf("ipguard: %q is not a blockable IP address (single public or LAN address only, never loopback)", ip)
}

var (
	defaultMu    sync.RWMutex
	defaultStore *Store
)

// Default returns the process-wide guard the server router installed, or
// nil when no server has been built in this process (unit tests that mount a
// handler table directly). Callers must handle nil: the guard is advisory,
// and a missing guard reads as "no blocks, no ranking", never as a panic.
func Default() *Store {
	defaultMu.RLock()
	defer defaultMu.RUnlock()
	return defaultStore
}

// SetDefault installs the process-wide guard. The server router calls it
// once at boot; tests replace it with a store over a temporary database.
func SetDefault(s *Store) {
	defaultMu.Lock()
	defer defaultMu.Unlock()
	defaultStore = s
}

// ValidateBlockIP rejects addresses that must never be blocked: loopback
// (the gateway's own health checks and the operator's local tests) and
// unspecified/unknown addresses (blocking them would refuse traffic whose
// origin is not an IP at all). CIDR ranges are rejected too — the blocklist
// holds single addresses only.
func ValidateBlockIP(ip string) error {
	addr, err := netip.ParseAddr(strings.TrimSpace(ip))
	if err != nil {
		return errInvalidIP(ip)
	}
	if addr.IsLoopback() || addr.IsUnspecified() {
		return errInvalidIP(ip)
	}
	return nil
}

// Block adds one IP to the blocklist, persisting it first so a restart keeps
// the block. An already-blocked IP refreshes its reason instead of erroring.
func (s *Store) Block(ip, reason, by string) error {
	if err := ValidateBlockIP(ip); err != nil {
		return err
	}
	ip = strings.TrimSpace(ip)
	if s.repo != nil {
		if err := s.repo.UpsertBlockedIP(ip, reason, by); err != nil {
			return err
		}
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	s.blocked[ip] = db.BlockedIP{IP: ip, Reason: reason, CreatedAt: time.Now().UTC().Format(time.RFC3339), CreatedBy: by}
	return nil
}

// Unblock removes one IP from the blocklist. It reports whether the IP was
// blocked; removing an IP that is not blocked is a no-op.
func (s *Store) Unblock(ip string) (bool, error) {
	ip = strings.TrimSpace(ip)
	if s.repo != nil {
		if err := s.repo.DeleteBlockedIP(ip); err != nil {
			return false, err
		}
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	_, ok := s.blocked[ip]
	delete(s.blocked, ip)
	return ok, nil
}

// Record counts one finished engine request against its client IP. Status
// 429 counts as rate-limited; any other 4xx/5xx counts as an error. The
// masked key is recorded (at most maxKeysPerIP per IP) so the ranking can
// show which key an abusive IP was presenting.
func (s *Store) Record(ip, maskedKey string, status int) {
	if ip == "" || ip == "unknown" {
		return
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	st, ok := s.stats[ip]
	if !ok {
		if len(s.stats) >= maxTrackedIPs {
			s.evictOldestLocked()
		}
		st = &ipStats{keys: map[string]struct{}{}}
		s.stats[ip] = st
	}
	st.requests++
	switch {
	case status == http.StatusTooManyRequests:
		st.rateLimited++
	case status >= 400:
		st.errors++
	}
	st.lastSeen = time.Now()
	if maskedKey != "" && len(st.keys) < maxKeysPerIP {
		st.keys[maskedKey] = struct{}{}
	}
}

// Ranking returns the heaviest callers first, at most limit rows. A limit
// of 0 or less means all tracked IPs.
func (s *Store) Ranking(limit int) []IPRanking {
	s.mu.RLock()
	defer s.mu.RUnlock()
	out := make([]IPRanking, 0, len(s.stats))
	for ip, st := range s.stats {
		keys := make([]string, 0, len(st.keys))
		for k := range st.keys {
			keys = append(keys, k)
		}
		sort.Strings(keys)
		_, blocked := s.blocked[ip]
		out = append(out, IPRanking{
			IP:          ip,
			Requests:    st.requests,
			Errors:      st.errors,
			RateLimited: st.rateLimited,
			LastSeen:    st.lastSeen,
			Keys:        keys,
			Blocked:     blocked,
		})
	}
	sort.Slice(out, func(i, j int) bool {
		if out[i].Requests != out[j].Requests {
			return out[i].Requests > out[j].Requests
		}
		return out[i].Errors > out[j].Errors
	})
	if limit > 0 && len(out) > limit {
		out = out[:limit]
	}
	return out
}

// evictOldestLocked drops the least-recently-seen IP. Caller must hold mu.
func (s *Store) evictOldestLocked() {
	var oldestIP string
	var oldest time.Time
	first := true
	for ip, st := range s.stats {
		if first || st.lastSeen.Before(oldest) {
			oldestIP, oldest, first = ip, st.lastSeen, false
		}
	}
	if oldestIP != "" {
		delete(s.stats, oldestIP)
	}
}

// Middleware refuses blocked IPs with 403 before the request reaches any
// provider call, and records every finished request into the ranking. It is
// mounted first in the engine group so it also sees the 401s of bad keys and
// the 429s of the rate limiter — the traffic a spam ranking exists to show.
// A nil store disables the guard entirely (the middleware passes through).
func Middleware(store *Store) func(http.Handler) http.Handler {
	return func(next http.Handler) http.Handler {
		return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			ip := auth.LoginClientIP(r)
			if store != nil && store.IsBlocked(ip) {
				handlerutil.WriteJSONErrorCode(w, http.StatusForbidden, "ip_blocked",
					"This IP address is blocked by the gateway operator.")
				return
			}
			rec := &statusRecorder{ResponseWriter: w, status: http.StatusOK}
			next.ServeHTTP(rec, r)
			if store != nil {
				store.Record(ip, maskBearerKey(r), rec.status)
			}
		})
	}
}

// statusRecorder captures the status code without touching the body. Flush
// is forwarded so SSE streams keep working through the wrapper.
type statusRecorder struct {
	http.ResponseWriter
	status int
}

func (s *statusRecorder) WriteHeader(code int) {
	s.status = code
	s.ResponseWriter.WriteHeader(code)
}

func (s *statusRecorder) Flush() {
	if f, ok := s.ResponseWriter.(http.Flusher); ok {
		f.Flush()
	}
}

// maskBearerKey masks the engine API key of the request, if it carries one.
// Anything that is not a Bearer token reads as "no key" rather than leaking
// a header value into the ranking.
func maskBearerKey(r *http.Request) string {
	raw := strings.TrimSpace(r.Header.Get("Authorization"))
	if raw == "" {
		return ""
	}
	parts := strings.SplitN(raw, " ", 2)
	if len(parts) != 2 || !strings.EqualFold(parts[0], "Bearer") {
		return ""
	}
	return handlerutil.MaskAPIKey(strings.TrimSpace(parts[1]))
}
