// 9RouterX — this file is part of a port maintained by https://github.com/yanstd888/ — https://t.me/aiclub_id
// ZRouterX — fork of 9RouterX by yanstd888 (https://github.com/yanstd888/9routerx), maintained by zaiyin (https://github.com/zaiyin/zrouterx)
package proxyharvester

import (
	"context"
	"errors"
	"fmt"
	"io"
	"net"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync"
	"testing"
	"time"
)

func TestParseCandidates(t *testing.T) {
	tests := []struct {
		name string
		body string
		want []string
	}{
		{
			name: "bare ip:port lines",
			body: "1.2.3.4:8080\n5.6.7.8:3128\n",
			want: []string{"1.2.3.4:8080", "5.6.7.8:3128"},
		},
		{
			name: "scheme prefixes are stripped",
			body: "http://1.2.3.4:8080\nhttps://5.6.7.8:3128\nsocks5://9.9.9.9:1080\nSOCKS4://10.0.0.1:1080\n",
			want: []string{"1.2.3.4:8080", "5.6.7.8:3128", "9.9.9.9:1080", "10.0.0.1:1080"},
		},
		{
			name: "bad lines are dropped",
			body: "# comment\n\nnot-an-ip\n1.2.3.4\n1.2.3.4:999999\nhost.example.com:8080\n1.2.3.4:80:extra\n1.2.3.4:8080\n",
			want: []string{"1.2.3.4:8080"},
		},
		{
			name: "duplicates collapse",
			body: "1.2.3.4:8080\n1.2.3.4:8080\n",
			want: []string{"1.2.3.4:8080"},
		},
		{
			name: "whitespace is trimmed",
			body: "  1.2.3.4:8080  \n\t5.6.7.8:3128\t\n",
			want: []string{"1.2.3.4:8080", "5.6.7.8:3128"},
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			got := ParseCandidates(tt.body)
			if len(got) != len(tt.want) {
				t.Fatalf("ParseCandidates() = %v, want %v", got, tt.want)
			}
			for i := range tt.want {
				if got[i] != tt.want[i] {
					t.Errorf("ParseCandidates()[%d] = %q, want %q", i, got[i], tt.want[i])
				}
			}
		})
	}
}

func TestCleanCustomFeeds(t *testing.T) {
	got := CleanCustomFeeds([]string{
		"https://example.com/list.txt",
		"http://example.com/other.txt",
		"https://example.com/list.txt",
		"ftp://example.com/list.txt",
		"file:///etc/passwd",
		"just-words",
		"https://",
		"  https://example.com/spaced.txt  ",
	})
	want := []string{
		"https://example.com/list.txt",
		"http://example.com/other.txt",
		"https://example.com/spaced.txt",
	}
	if len(got) != len(want) {
		t.Fatalf("CleanCustomFeeds() = %v, want %v", got, want)
	}
	for i := range want {
		if got[i] != want[i] {
			t.Errorf("CleanCustomFeeds()[%d] = %q, want %q", i, got[i], want[i])
		}
	}
}

func TestConfigClamps(t *testing.T) {
	if got := ClampTarget(0); got != 1 {
		t.Errorf("ClampTarget(0) = %d, want 1", got)
	}
	if got := ClampTarget(501); got != 500 {
		t.Errorf("ClampTarget(501) = %d, want 500", got)
	}
	if got := ClampMaxCandidates(49); got != 50 {
		t.Errorf("ClampMaxCandidates(49) = %d, want 50", got)
	}
	if got := ClampMaxCandidates(50001); got != 50000 {
		t.Errorf("ClampMaxCandidates(50001) = %d, want 50000", got)
	}
	if got := (Config{}).Normalized(); got.Target != 5 || got.MaxCandidates != 1000 || got.LoopMinutes != 0 {
		t.Errorf("zero Config.Normalized() = %+v, want defaults", got)
	}
	if got := (Config{Target: 9999, MaxCandidates: 1, LoopMinutes: -3}).Normalized(); got.Target != 500 || got.MaxCandidates != 50 || got.LoopMinutes != 0 {
		t.Errorf("Config.Normalized() = %+v, want clamped", got)
	}
}

// mapFetcher is a Fetcher over canned bodies, counting calls per URL.
type mapFetcher struct {
	mu     sync.Mutex
	bodies map[string]string
	errs   map[string]error
	calls  int
}

func (f *mapFetcher) Fetch(_ context.Context, feedURL string) (string, error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.calls++
	if err, ok := f.errs[feedURL]; ok {
		return "", err
	}
	return f.bodies[feedURL], nil
}

func (f *mapFetcher) callCount() int {
	f.mu.Lock()
	defer f.mu.Unlock()
	return f.calls
}

func TestFetchCandidates_ShuffleBeforeCap(t *testing.T) {
	// One feed with 60 candidates, maxScan 50, target 1: the window is
	// max(50, 15) = 50. The shuffle is a descending sort, so if the
	// shuffle runs BEFORE the cap (as it must), the window is exactly
	// the 50 largest candidates in descending order. If the cap ran
	// first, the window would be an arbitrary 50-subset in map order.
	var lines []string
	for i := 1; i <= 60; i++ {
		lines = append(lines, fmt.Sprintf("10.0.0.%02d:8080", i))
	}
	feed := &mapFetcher{bodies: map[string]string{}}
	body := strings.Join(lines, "\n")
	for _, u := range DefaultFeeds {
		feed.bodies[u] = body
	}
	sortDesc := func(s []string) {
		for i := 0; i < len(s); i++ {
			for j := i + 1; j < len(s); j++ {
				if s[j] > s[i] {
					s[i], s[j] = s[j], s[i]
				}
			}
		}
	}
	got := FetchCandidates(context.Background(), feed, Config{Target: 1, MaxCandidates: 50}, sortDesc)
	if len(got) != 50 {
		t.Fatalf("FetchCandidates() len = %d, want 50", len(got))
	}
	if got[0] != "10.0.0.60:8080" || got[49] != "10.0.0.11:8080" {
		t.Fatalf("FetchCandidates() = [%q ... %q], want [10.0.0.60:8080 ... 10.0.0.11:8080]", got[0], got[49])
	}
}

func TestFetchCandidates_FailingFeedDoesNotAbortOthers(t *testing.T) {
	feed := &mapFetcher{
		bodies: map[string]string{DefaultFeeds[0]: "1.2.3.4:8080\n"},
		errs:   map[string]error{DefaultFeeds[1]: errors.New("boom")},
	}
	got := FetchCandidates(context.Background(), feed, Config{Target: 5, MaxCandidates: 1000}, nil)
	if len(got) != 1 || got[0] != "1.2.3.4:8080" {
		t.Fatalf("FetchCandidates() = %v, want [1.2.3.4:8080]", got)
	}
}

func TestParseTrace(t *testing.T) {
	ip, loc := ParseTrace("fl=1f\nip=203.0.113.7\nts=1\nloc=ID\n")
	if ip != "203.0.113.7" || loc != "ID" {
		t.Errorf("ParseTrace() = (%q, %q), want (203.0.113.7, ID)", ip, loc)
	}
	ip, loc = ParseTrace("no equals here\nip=\n")
	if ip != "" || loc != "" {
		t.Errorf("ParseTrace() empty = (%q, %q), want (\"\", \"\")", ip, loc)
	}
}

func TestTCPDialerAlive(t *testing.T) {
	listener, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatalf("listen: %v", err)
	}
	defer listener.Close()
	go func() {
		for {
			conn, err := listener.Accept()
			if err != nil {
				return
			}
			_ = conn.Close()
		}
	}()
	dialer := TCPDialer{Timeout: time.Second}
	if !dialer.Alive(context.Background(), listener.Addr().String()) {
		t.Error("Alive(listening port) = false, want true")
	}

	dead := deadTCPPort(t)
	start := time.Now()
	if dialer.Alive(context.Background(), "127.0.0.1:"+dead) {
		t.Error("Alive(dead port) = true, want false")
	}
	if elapsed := time.Since(start); elapsed > 5*time.Second {
		t.Errorf("Alive(dead port) took %v, want < 5s", elapsed)
	}

	// An already-expired context settles as dead immediately: the
	// precheck must respect cancellation, not dial past it. (A
	// SYN-dropping address cannot be tested deterministically here —
	// this sandbox's network answers SYNs to unroutable TEST-NET
	// addresses — so the 800ms dialer timeout itself is covered by the
	// stdlib Dialer{Timeout} it sets, plus the dead-port timing below.)
	expiredCtx, cancel := context.WithTimeout(context.Background(), time.Nanosecond)
	defer cancel()
	time.Sleep(time.Millisecond)
	if dialer.Alive(expiredCtx, listener.Addr().String()) {
		t.Error("Alive(expired context) = true, want false")
	}
	if dialer.Alive(context.Background(), "not a hostport") {
		t.Error("Alive(garbage) = true, want false")
	}
}

func deadTCPPort(t *testing.T) string {
	t.Helper()
	listener, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatalf("allocate dead port: %v", err)
	}
	port := listener.Addr().(*net.TCPAddr).Port
	_ = listener.Close()
	return fmt.Sprint(port)
}

func TestTraceProber(t *testing.T) {
	// A fake HTTP proxy: whatever absolute-form URL arrives, answer with
	// a canned trace body. The probe target is plain http here so the
	// transport issues a plain proxied GET instead of CONNECT.
	proxy := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		_, _ = io.WriteString(w, "fl=1f\nip=203.0.113.7\nloc=ID\n")
	}))
	defer proxy.Close()

	prober := TraceProber{TraceURL: proxy.URL + "/cdn-cgi/trace", Timeout: 2 * time.Second}
	proxyHost := strings.TrimPrefix(proxy.URL, "http://")
	result, err := prober.Probe(context.Background(), proxyHost)
	if err != nil {
		t.Fatalf("Probe() error = %v", err)
	}
	if !result.OK || result.EgressIP != "203.0.113.7" || result.Loc != "ID" {
		t.Errorf("Probe() = %+v, want ok with ip 203.0.113.7 loc ID", result)
	}

	// A trace body without ip= is not a usable probe.
	empty := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		_, _ = io.WriteString(w, "fl=1f\nloc=ID\n")
	}))
	defer empty.Close()
	emptyProber := TraceProber{TraceURL: empty.URL + "/cdn-cgi/trace", Timeout: 2 * time.Second}
	if _, err := emptyProber.Probe(context.Background(), strings.TrimPrefix(empty.URL, "http://")); err == nil {
		t.Error("Probe() without ip= succeeded, want error")
	}

	// A dead proxy errors instead of hanging.
	if _, err := prober.Probe(context.Background(), "127.0.0.1:"+deadTCPPort(t)); err == nil {
		t.Error("Probe(dead proxy) succeeded, want error")
	}
}

// fakeDialer answers liveness from a set.
type fakeDialer struct {
	alive map[string]bool
	block chan struct{} // when non-nil, Alive waits here until closed or ctx done
}

func (f *fakeDialer) Alive(ctx context.Context, hostPort string) bool {
	if f.block != nil {
		select {
		case <-ctx.Done():
			return false
		case <-f.block:
		}
	}
	return f.alive[hostPort]
}

// fakeProber answers probe verdicts from a set.
type fakeProber struct {
	mu      sync.Mutex
	results map[string]ProbeResult
	calls   int
}

func (f *fakeProber) Probe(_ context.Context, hostPort string) (ProbeResult, error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.calls++
	if res, ok := f.results[hostPort]; ok {
		return res, nil
	}
	return ProbeResult{}, errors.New("dead")
}

func (f *fakeProber) callCount() int {
	f.mu.Lock()
	defer f.mu.Unlock()
	return f.calls
}

// fakeStore records inserts in memory.
type fakeStore struct {
	mu       sync.Mutex
	existing []ExistingPool
	inserted []NewPool
}

func (s *fakeStore) ListPools(_ context.Context) ([]ExistingPool, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	out := make([]ExistingPool, len(s.existing))
	copy(out, s.existing)
	return out, nil
}

func (s *fakeStore) InsertPool(_ context.Context, pool NewPool) (string, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.inserted = append(s.inserted, pool)
	return fmt.Sprintf("pool-%d", len(s.inserted)), nil
}

func (s *fakeStore) insertedNames() []string {
	s.mu.Lock()
	defer s.mu.Unlock()
	names := make([]string, len(s.inserted))
	for i, p := range s.inserted {
		names[i] = p.Name
	}
	return names
}

// cycleDaemon builds a daemon whose feeds all return body, whose
// candidates are all TCP-alive, and whose probe verdicts come from
// results. The shuffle is identity, so assertions can rely on order.
func cycleDaemon(t *testing.T, body string, results map[string]ProbeResult, store *fakeStore) (*Daemon, *mapFetcher) {
	t.Helper()
	feed := &mapFetcher{bodies: map[string]string{}}
	for _, u := range DefaultFeeds {
		feed.bodies[u] = body
	}
	alive := map[string]bool{}
	for _, c := range ParseCandidates(body) {
		alive[c] = true
	}
	d := NewDaemon(feed, &fakeDialer{alive: alive}, &fakeProber{results: results})
	d.shuffle = func(s []string) {} // identity: keep feed order
	return d, feed
}

func waitForCycle(t *testing.T, d *Daemon, timeout time.Duration) Status {
	t.Helper()
	deadline := time.Now().Add(timeout)
	for time.Now().Before(deadline) {
		st := d.Status()
		if len(st.History) > 0 {
			return st
		}
		time.Sleep(10 * time.Millisecond)
	}
	t.Fatal("cycle did not finish within timeout")
	return Status{}
}

func TestDaemonCycle_DedupeURLAndEgressIP(t *testing.T) {
	body := "1.1.1.1:8080\n2.2.2.2:8080\n3.3.3.3:8080\n4.4.4.4:8080\n"
	results := map[string]ProbeResult{
		"1.1.1.1:8080": {OK: true, EgressIP: "203.0.113.1", Loc: "US"},
		"2.2.2.2:8080": {OK: true, EgressIP: "203.0.113.2", Loc: "ID"},
		"3.3.3.3:8080": {OK: true, EgressIP: "203.0.113.2", Loc: "ID"}, // same egress as .2.2.2 — drop
		"4.4.4.4:8080": {OK: true, EgressIP: "203.0.113.4", Loc: "JP"},
	}
	store := &fakeStore{existing: []ExistingPool{
		{URLs: []string{"http://1.1.1.1:8080"}, EgressIP: "198.51.100.9"}, // URL dup — skip
	}}
	d, _ := cycleDaemon(t, body, results, store)
	if err := d.Start(Config{Target: 10, MaxCandidates: 1000}, store); err != nil {
		t.Fatalf("Start() error = %v", err)
	}
	st := waitForCycle(t, d, 5*time.Second)
	if st.LastAdded != 2 {
		t.Errorf("LastAdded = %d, want 2 (URL dup + egress dup dropped)", st.LastAdded)
	}
	names := store.insertedNames()
	if len(names) != 2 {
		t.Fatalf("inserted = %v, want 2 pools", names)
	}
	// Exactly one of the two egress-sharing candidates is imported —
	// which one wins the worker race is unspecified — plus 4.4.4.4.
	has4444 := false
	hasShared := false
	for _, name := range names {
		switch {
		case strings.Contains(name, "4.4.4.4_8080"):
			has4444 = true
		case strings.Contains(name, "2.2.2.2_8080"), strings.Contains(name, "3.3.3.3_8080"):
			hasShared = true
		default:
			t.Errorf("unexpected inserted pool %q", name)
		}
	}
	if !has4444 || !hasShared {
		t.Errorf("inserted = %v, want 4.4.4.4 plus one of 2.2.2.2/3.3.3.3", names)
	}
	if st.Running {
		t.Error("one-shot daemon still running after cycle")
	}
	if len(st.History) != 1 || st.History[0].Added != 2 || st.History[0].Tested != 3 {
		t.Errorf("history = %+v, want one cycle added=2 tested=3", st.History)
	}
}

func TestDaemonCycle_TargetCap(t *testing.T) {
	var lines []string
	results := map[string]ProbeResult{}
	for i := 1; i <= 5; i++ {
		hostPort := fmt.Sprintf("10.0.0.%d:8080", i)
		lines = append(lines, hostPort)
		results[hostPort] = ProbeResult{OK: true, EgressIP: fmt.Sprintf("203.0.113.%d", i)}
	}
	store := &fakeStore{}
	d, _ := cycleDaemon(t, strings.Join(lines, "\n"), results, store)
	if err := d.Start(Config{Target: 2, MaxCandidates: 1000}, store); err != nil {
		t.Fatalf("Start() error = %v", err)
	}
	st := waitForCycle(t, d, 5*time.Second)
	if st.LastAdded != 2 {
		t.Errorf("LastAdded = %d, want 2 (target cap)", st.LastAdded)
	}
	if len(store.insertedNames()) != 2 {
		t.Errorf("inserted = %d, want 2", len(store.insertedNames()))
	}
}

func TestDaemonCycle_StopMidCycle(t *testing.T) {
	// One candidate whose TCP precheck blocks until the test releases it
	// (or the context is cancelled). Stop must cancel the cycle: the
	// blocked precheck returns false on ctx done, the cycle finishes
	// with nothing added, and the daemon reports stopped.
	body := "1.1.1.1:8080\n"
	feed := &mapFetcher{bodies: map[string]string{}}
	for _, u := range DefaultFeeds {
		feed.bodies[u] = body
	}
	block := make(chan struct{})
	d := NewDaemon(feed, &fakeDialer{alive: map[string]bool{"1.1.1.1:8080": true}, block: block}, &fakeProber{results: map[string]ProbeResult{}})
	d.shuffle = func(s []string) {}
	store := &fakeStore{}
	if err := d.Start(Config{Target: 5, MaxCandidates: 1000}, store); err != nil {
		t.Fatalf("Start() error = %v", err)
	}
	// Give the cycle time to reach the blocked precheck.
	time.Sleep(200 * time.Millisecond)
	d.Stop()
	if st := d.Status(); st.Running {
		t.Error("Status().Running = true after Stop, want false")
	}
	st := waitForCycle(t, d, 5*time.Second)
	if st.LastAdded != 0 {
		t.Errorf("LastAdded = %d after stop, want 0", st.LastAdded)
	}
	if len(store.insertedNames()) != 0 {
		t.Errorf("inserted = %v after stop, want none", store.insertedNames())
	}
}

func TestDaemonCycle_LoopDoesNotRunWhenIntervalZero(t *testing.T) {
	body := "1.1.1.1:8080\n"
	results := map[string]ProbeResult{
		"1.1.1.1:8080": {OK: true, EgressIP: "203.0.113.1"},
	}
	store := &fakeStore{}
	d, feed := cycleDaemon(t, body, results, store)
	if err := d.Start(Config{Target: 5, MaxCandidates: 1000, LoopMinutes: 0}, store); err != nil {
		t.Fatalf("Start() error = %v", err)
	}
	waitForCycle(t, d, 5*time.Second)
	callsAfterFirst := feed.callCount()
	time.Sleep(300 * time.Millisecond)
	if got := feed.callCount(); got != callsAfterFirst {
		t.Errorf("feed fetched %d times after one-shot cycle, want %d (no loop)", got, callsAfterFirst)
	}
	if st := d.Status(); st.Running {
		t.Error("one-shot daemon still running, want stopped")
	}
}

func TestDaemonCycle_LoopRepeatsWhenIntervalSet(t *testing.T) {
	body := "1.1.1.1:8080\n"
	results := map[string]ProbeResult{
		"1.1.1.1:8080": {OK: true, EgressIP: "203.0.113.1"},
	}
	store := &fakeStore{}
	d, feed := cycleDaemon(t, body, results, store)
	d.tickOverride = 100 * time.Millisecond
	if err := d.Start(Config{Target: 5, MaxCandidates: 1000, LoopMinutes: 60}, store); err != nil {
		t.Fatalf("Start() error = %v", err)
	}
	defer d.Stop()
	deadline := time.Now().Add(5 * time.Second)
	for time.Now().Before(deadline) {
		if feed.callCount() >= 2*len(DefaultFeeds) {
			break
		}
		time.Sleep(10 * time.Millisecond)
	}
	if got := feed.callCount(); got < 2*len(DefaultFeeds) {
		t.Errorf("feed fetched %d times, want at least 2 cycles (%d)", got, 2*len(DefaultFeeds))
	}
}

func TestDaemonStart_TwiceOnlyRunsOneCycle(t *testing.T) {
	body := "1.1.1.1:8080\n"
	results := map[string]ProbeResult{
		"1.1.1.1:8080": {OK: true, EgressIP: "203.0.113.1"},
	}
	store := &fakeStore{}
	d, feed := cycleDaemon(t, body, results, store)
	if err := d.Start(Config{Target: 5, MaxCandidates: 1000}, store); err != nil {
		t.Fatalf("first Start() error = %v", err)
	}
	// Second start while running only replaces the config.
	if err := d.Start(Config{Target: 3, MaxCandidates: 1000}, store); err != nil {
		t.Fatalf("second Start() error = %v", err)
	}
	waitForCycle(t, d, 5*time.Second)
	time.Sleep(200 * time.Millisecond)
	if got := feed.callCount(); got != len(DefaultFeeds) {
		t.Errorf("feed fetched %d times, want exactly one cycle (%d)", got, len(DefaultFeeds))
	}
}

func TestDaemonStart_NilStoreErrors(t *testing.T) {
	d := NewDaemon(&mapFetcher{}, &fakeDialer{}, &fakeProber{})
	if err := d.Start(Config{Target: 5}, nil); err == nil {
		t.Error("Start(nil store) succeeded, want error")
	}
}

func TestDaemonStatusDefaults(t *testing.T) {
	d := NewDaemon(&mapFetcher{}, &fakeDialer{}, &fakeProber{})
	st := d.Status()
	if st.Running || st.TargetCount != 5 || st.MaxCandidates != 1000 || st.LoopIntervalMinutes != 0 {
		t.Errorf("default Status() = %+v, want stopped with target 5 / max 1000 / loop 0", st)
	}
	if st.BuiltInFeedsCount != len(DefaultFeeds) || st.LastMessage != "Idle" {
		t.Errorf("default Status() feeds=%d message=%q", st.BuiltInFeedsCount, st.LastMessage)
	}
	if len(st.History) != 0 {
		t.Errorf("default Status() history = %v, want empty", st.History)
	}
}
