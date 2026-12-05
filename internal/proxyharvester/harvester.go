// 9RouterX — this file is part of a port maintained by https://github.com/yanstd888/ — https://t.me/aiclub_id
// ZRouterX — fork of 9RouterX by yanstd888 (https://github.com/yanstd888/9routerx), maintained by zaiyin (https://github.com/zaiyin/zrouterx)
package proxyharvester

// Daemon: the background harvester worker. One cycle fetches the feeds,
// TCP-prechecks the candidates, probes the survivors through the
// Cloudflare trace endpoint, and imports the live ones as ordinary proxy
// pools. The worker pool stops early once the target is met or the
// operator stops the daemon; Stop cancels the cycle context, so no
// goroutine runs forever and no probe outlives the stop.
//
// The daemon never auto-starts: it is off at boot and only runs while an
// operator holds it on. Configuration (target / max scan / loop / custom
// feeds) is persisted by the dashboard handler in the settings store; the
// daemon itself keeps only runtime state.

import (
	"context"
	"fmt"
	"strings"
	"sync"
	"sync/atomic"
	"time"
)

// ConcurrencyLimit is the worker pool size (reference: 50).
const ConcurrencyLimit = 50

// MaxHistory keeps the last 10 cycles (reference: history sliced to 10).
const MaxHistory = 10

// MaxLiveProxiesPerCycle caps the live-proxy detail kept per cycle record.
const MaxLiveProxiesPerCycle = 10

// Config is one harvester run's parameters. Zero values mean the defaults
// (target 5, max scan 1000, run once, no custom feeds).
type Config struct {
	Target        int      `json:"targetCount"`
	MaxCandidates int      `json:"maxCandidates"`
	LoopMinutes   int      `json:"loopIntervalMinutes"`
	CustomFeeds   []string `json:"customFeeds"`
}

// DefaultConfig is the reference's startup state: target 5, scan up to
// 1000, run once.
func DefaultConfig() Config {
	return Config{Target: 5, MaxCandidates: 1000, LoopMinutes: 0, CustomFeeds: nil}
}

// Normalized clamps the numeric fields to the reference's bounds and
// cleans the custom feeds to http/https URLs only.
func (c Config) Normalized() Config {
	if c.Target == 0 && c.MaxCandidates == 0 && c.LoopMinutes == 0 && len(c.CustomFeeds) == 0 {
		return DefaultConfig()
	}
	return Config{
		Target:        ClampTarget(c.Target),
		MaxCandidates: ClampMaxCandidates(c.MaxCandidates),
		LoopMinutes:   max(c.LoopMinutes, 0),
		CustomFeeds:   CleanCustomFeeds(c.CustomFeeds),
	}
}

// LiveProxy is one imported proxy in a cycle record.
type LiveProxy struct {
	HostPort  string `json:"hostPort"`
	LatencyMs int64  `json:"latencyMs"`
	EgressIP  string `json:"egressIp,omitempty"`
	Loc       string `json:"loc,omitempty"`
}

// CycleRecord is one finished cycle for the history list.
type CycleRecord struct {
	At      string      `json:"at"`
	Added   int         `json:"added"`
	Tested  int         `json:"tested"`
	Proxies []LiveProxy `json:"proxies"`
}

// Status is the operator-facing snapshot for the dashboard.
type Status struct {
	Running             bool          `json:"running"`
	TargetCount         int           `json:"targetCount"`
	MaxCandidates       int           `json:"maxCandidates"`
	CustomFeeds         []string      `json:"customFeeds"`
	BuiltInFeedsCount   int           `json:"builtInFeedsCount"`
	LoopIntervalMinutes int           `json:"loopIntervalMinutes"`
	LastRunAt           string        `json:"lastRunAt,omitempty"`
	LastAdded           int           `json:"lastAdded"`
	LastTested          int           `json:"lastTested"`
	LastMessage         string        `json:"lastMessage"`
	History             []CycleRecord `json:"history"`
}

// Daemon owns one harvester worker: its config, its run state, and the
// serialisation of cycles. Use Default for the process-wide daemon;
// NewDaemon exists so tests can run in isolation with fakes.
type Daemon struct {
	fetcher Fetcher
	dialer  Dialer
	prober  Prober
	shuffle func([]string)

	mu      sync.Mutex
	cfg     Config
	store   PoolStore
	running bool
	inCycle bool
	cancel  context.CancelFunc
	// tickOverride replaces the minute-based loop interval (tests only).
	tickOverride time.Duration
	lastRunAt    time.Time
	lastAdded    int
	lastTested   int
	lastMessage  string
	history      []CycleRecord
}

// Default is the process-wide daemon, with the production network seams.
var Default = NewDaemon(nil, nil, nil)

// NewDaemon returns a daemon reaching the network through the given
// seams. A nil fetcher/dialer/prober means the production one.
func NewDaemon(fetcher Fetcher, dialer Dialer, prober Prober) *Daemon {
	if fetcher == nil {
		fetcher = HTTPFetcher{}
	}
	if dialer == nil {
		dialer = TCPDialer{}
	}
	if prober == nil {
		prober = TraceProber{}
	}
	return &Daemon{
		fetcher:     fetcher,
		dialer:      dialer,
		prober:      prober,
		cfg:         DefaultConfig(),
		lastMessage: "Idle",
	}
}

// SetDefault swaps the process-wide daemon (tests only).
func SetDefault(d *Daemon) {
	if d == nil {
		d = NewDaemon(nil, nil, nil)
	}
	Default = d
}

// Status snapshots the daemon for the dashboard. The history slice is
// copied so a caller cannot mutate the daemon's record.
func (d *Daemon) Status() Status {
	d.mu.Lock()
	defer d.mu.Unlock()
	history := make([]CycleRecord, len(d.history))
	copy(history, d.history)
	feeds := make([]string, len(d.cfg.CustomFeeds))
	copy(feeds, d.cfg.CustomFeeds)
	lastRunAt := ""
	if !d.lastRunAt.IsZero() {
		lastRunAt = d.lastRunAt.Format(time.RFC3339)
	}
	return Status{
		Running:             d.running,
		TargetCount:         d.cfg.Target,
		MaxCandidates:       d.cfg.MaxCandidates,
		CustomFeeds:         feeds,
		BuiltInFeedsCount:   len(DefaultFeeds),
		LoopIntervalMinutes: d.cfg.LoopMinutes,
		LastRunAt:           lastRunAt,
		LastAdded:           d.lastAdded,
		LastTested:          d.lastTested,
		LastMessage:         d.lastMessage,
		History:             history,
	}
}

// UpdateConfig replaces the running config (start/stop state untouched).
// A loop interval change takes effect on the next tick: the loop reads
// the interval from the config at each tick.
func (d *Daemon) UpdateConfig(cfg Config) {
	d.mu.Lock()
	d.cfg = cfg.Normalized()
	d.mu.Unlock()
}

// Start arms the daemon with cfg and store, and triggers one cycle in
// the background without blocking the caller. When LoopMinutes > 0 the
// cycle repeats on a ticker until Stop. Starting an already-running
// daemon only replaces its config (and store); it does not launch a
// second cycle. A nil store is an error: a cycle with nowhere to import
// into would probe the internet for nothing.
func (d *Daemon) Start(cfg Config, store PoolStore) error {
	if store == nil {
		return fmt.Errorf("proxyharvester: no pool store")
	}
	cfg = cfg.Normalized()
	d.mu.Lock()
	alreadyRunning := d.running
	d.cfg = cfg
	d.store = store
	if alreadyRunning {
		d.mu.Unlock()
		return nil
	}
	ctx, cancel := context.WithCancel(context.Background())
	d.cancel = cancel
	d.running = true
	d.lastMessage = "Harvester started."
	d.mu.Unlock()

	go d.runCycle(ctx, cfg)
	if cfg.LoopMinutes > 0 {
		go d.loop(ctx)
	}
	return nil
}

// Stop halts the daemon: the ticker stops, the cycle context is
// cancelled, and a cycle in flight winds down at its next check. It does
// not wait for the cycle — a probe mid-flight ends on its own timeout —
// but Status reports stopped immediately, and runCycle's guard clears
// the in-cycle flag when the workers drain.
func (d *Daemon) Stop() {
	d.mu.Lock()
	d.running = false
	d.cfg.LoopMinutes = 0
	if d.cancel != nil {
		d.cancel()
		d.cancel = nil
	}
	d.lastMessage = "Harvester stopped by operator."
	d.mu.Unlock()
}

// loop ticks the cycle while the daemon runs. The interval is read fresh
// each tick so a config change applies without a restart. When the loop
// is off (interval 0) it polls on a short timer instead of exiting, so a
// later configure that arms the loop takes effect; it still exits within
// one poll once the daemon stops, so no goroutine outlives the daemon by
// more than a couple of seconds.
func (d *Daemon) loop(ctx context.Context) {
	for {
		interval := d.loopInterval()
		if interval <= 0 {
			select {
			case <-ctx.Done():
				return
			case <-time.After(2 * time.Second):
			}
			d.mu.Lock()
			running := d.running
			d.mu.Unlock()
			if !running {
				return
			}
			continue
		}
		timer := time.NewTimer(interval)
		select {
		case <-ctx.Done():
			timer.Stop()
			return
		case <-timer.C:
		}
		d.mu.Lock()
		running, cfg := d.running, d.cfg
		d.mu.Unlock()
		if !running {
			return
		}
		d.runCycle(ctx, cfg)
	}
}

func (d *Daemon) loopInterval() time.Duration {
	d.mu.Lock()
	defer d.mu.Unlock()
	if d.tickOverride > 0 {
		return d.tickOverride
	}
	if d.cfg.LoopMinutes <= 0 {
		return 0
	}
	return time.Duration(d.cfg.LoopMinutes) * time.Minute
}

// runCycle is one harvest pass. A second invocation while one is in
// flight is a no-op (the reference's _inCycle guard). When the loop
// interval is 0 the daemon stops itself at the end of the cycle, so a
// one-shot run leaves no worker behind.
func (d *Daemon) runCycle(ctx context.Context, cfg Config) {
	d.mu.Lock()
	if d.inCycle {
		d.mu.Unlock()
		return
	}
	d.inCycle = true
	d.lastRunAt = time.Now()
	d.lastMessage = "Fetching fresh proxy candidate feeds..."
	d.mu.Unlock()

	defer func() {
		d.mu.Lock()
		d.inCycle = false
		if d.cfg.LoopMinutes == 0 {
			d.running = false
		}
		d.mu.Unlock()
	}()

	d.executeCycle(ctx, cfg)
}

func (d *Daemon) executeCycle(ctx context.Context, cfg Config) {
	d.mu.Lock()
	store := d.store
	d.mu.Unlock()
	if store == nil {
		d.setMessage("Cycle failed: no pool store.")
		return
	}
	existing, err := store.ListPools(ctx)
	if err != nil {
		d.setMessage("Cycle failed: cannot list proxy pools: " + err.Error())
		return
	}
	existingURLs, existingEgress := dedupeSets(existing)

	candidates := FetchCandidates(ctx, d.fetcher, cfg, d.shuffle)
	unadded := make([]string, 0, len(candidates))
	for _, candidate := range candidates {
		if !existingURLs[candidate] {
			unadded = append(unadded, candidate)
		}
	}
	d.setMessage(fmt.Sprintf("Scanning %d candidate proxies (found %d total)...", len(unadded), len(candidates)))

	added, _ := d.scanCandidates(ctx, cfg, store, unadded, existingEgress)

	d.mu.Lock()
	d.lastAdded = added
	d.lastTested = len(unadded)
	d.lastMessage = fmt.Sprintf("Finished: Added %d live proxies (tested %d).", added, len(unadded))
	d.mu.Unlock()
}

// dedupeSets builds the two dedupe sets from the stored pools: normalized
// URLs (scheme stripped, lowercased) and egress IPs (lowercased). The
// egress set keeps quota buckets distinct: two pools leaving from the
// same address share one bucket, so the second is not imported.
func dedupeSets(existing []ExistingPool) (urls map[string]bool, egress map[string]bool) {
	urls = make(map[string]bool)
	egress = make(map[string]bool)
	for _, pool := range existing {
		for _, raw := range pool.URLs {
			if normalized := normalizePoolURL(raw); normalized != "" {
				urls[normalized] = true
			}
		}
		if ip := strings.ToLower(strings.TrimSpace(pool.EgressIP)); ip != "" {
			egress[ip] = true
		}
	}
	return urls, egress
}

// normalizePoolURL strips the scheme and lowercases a stored pool URL so
// http://1.2.3.4:8080 and https://1.2.3.4:8080 dedupe against the same
// candidate.
func normalizePoolURL(raw string) string {
	trimmed := strings.ToLower(strings.TrimSpace(raw))
	trimmed = strings.TrimPrefix(trimmed, "http://")
	trimmed = strings.TrimPrefix(trimmed, "https://")
	if !strings.Contains(trimmed, ":") {
		return ""
	}
	return trimmed
}

// scanCandidates probes the candidates with a bounded worker pool and
// imports the live ones. It stops early when the target is met or the
// cycle context is cancelled, and returns (added, scanned).
func (d *Daemon) scanCandidates(ctx context.Context, cfg Config, store PoolStore, candidates []string, existingEgress map[string]bool) (added int, scanned int64) {
	var addedCount atomic.Int64
	var scannedCount atomic.Int64
	var liveMu sync.Mutex
	live := make([]LiveProxy, 0, cfg.Target)

	jobs := make(chan string)
	var wg sync.WaitGroup
	for i := 0; i < ConcurrencyLimit; i++ {
		wg.Add(1)
		go func() {
			defer wg.Done()
			for hostPort := range jobs {
				if d.shouldStop(ctx, &addedCount, cfg.Target) {
					continue
				}
				if !d.dialer.Alive(ctx, hostPort) {
					scannedCount.Add(1)
					d.maybeProgress(scannedCount.Load(), len(candidates), addedCount.Load(), cfg.Target)
					continue
				}
				scannedCount.Add(1)
				result, err := d.prober.Probe(ctx, hostPort)
				if err != nil || !result.OK {
					d.maybeProgress(scannedCount.Load(), len(candidates), addedCount.Load(), cfg.Target)
					continue
				}
				if imported, proxy := d.tryImport(ctx, store, hostPort, result, existingEgress, &addedCount, cfg.Target); imported {
					liveMu.Lock()
					if len(live) < MaxLiveProxiesPerCycle {
						live = append(live, proxy)
					}
					liveMu.Unlock()
				}
				d.maybeProgress(scannedCount.Load(), len(candidates), addedCount.Load(), cfg.Target)
			}
		}()
	}
	for _, candidate := range candidates {
		if d.shouldStop(ctx, &addedCount, cfg.Target) {
			break
		}
		select {
		case <-ctx.Done():
			goto drained
		case jobs <- candidate:
		}
	}
drained:
	close(jobs)
	wg.Wait()

	added = int(addedCount.Load())
	d.mu.Lock()
	d.history = append([]CycleRecord{{
		At:      time.Now().Format(time.RFC3339),
		Added:   added,
		Tested:  len(candidates),
		Proxies: live,
	}}, d.history...)
	if len(d.history) > MaxHistory {
		d.history = d.history[:MaxHistory]
	}
	d.mu.Unlock()
	return added, scannedCount.Load()
}

// shouldStop reports whether the scan must end: context cancelled or
// target already met.
func (d *Daemon) shouldStop(ctx context.Context, added *atomic.Int64, target int) bool {
	if ctx.Err() != nil {
		return true
	}
	return added.Load() >= int64(target)
}

// maybeProgress refreshes the status message every 15 scanned candidates,
// so a long cycle still tells the operator it is moving.
func (d *Daemon) maybeProgress(scanned int64, total int, added int64, target int) {
	if scanned%15 != 0 {
		return
	}
	d.setMessage(fmt.Sprintf("Scanning: %d/%d tested (%d/%d live proxies imported)...", scanned, total, added, target))
}

func (d *Daemon) setMessage(msg string) {
	d.mu.Lock()
	d.lastMessage = msg
	d.mu.Unlock()
}

// tryImport imports one live candidate, unless its egress IP is already
// in the pool or the target was met while its probe was in flight. The
// egress reservation AND the target-slot reservation happen under one
// mutex before the insert, so two workers racing an instant probe cannot
// both slip under the cap. A failed insert releases both reservations.
func (d *Daemon) tryImport(ctx context.Context, store PoolStore, hostPort string, result ProbeResult, existingEgress map[string]bool, added *atomic.Int64, target int) (bool, LiveProxy) {
	egressIP := strings.ToLower(strings.TrimSpace(result.EgressIP))
	d.mu.Lock()
	if added.Load() >= int64(target) {
		d.mu.Unlock()
		return false, LiveProxy{}
	}
	if egressIP != "" && existingEgress[egressIP] {
		d.mu.Unlock()
		return false, LiveProxy{}
	}
	if egressIP != "" {
		existingEgress[egressIP] = true
	}
	added.Add(1)
	d.mu.Unlock()

	loc := strings.TrimSpace(result.Loc)
	locSuffix := ""
	if loc != "" {
		locSuffix = "-[" + loc + "]"
	}
	name := "FreeProxy-" + strings.Replace(hostPort, ":", "_", 1) + locSuffix
	if _, err := store.InsertPool(ctx, NewPool{
		Name:      name,
		ProxyURL:  "http://" + hostPort,
		EgressIP:  egressIP,
		Loc:       loc,
		LatencyMs: result.LatencyMs,
	}); err != nil {
		added.Add(-1)
		d.mu.Lock()
		if egressIP != "" {
			delete(existingEgress, egressIP)
		}
		d.mu.Unlock()
		return false, LiveProxy{}
	}
	return true, LiveProxy{HostPort: hostPort, LatencyMs: result.LatencyMs, EgressIP: egressIP, Loc: loc}
}
