// 9RouterX — this file is part of a port maintained by https://github.com/yanstd888/ — https://t.me/aiclub_id
// ZRouterX — fork of 9RouterX by yanstd888 (https://github.com/yanstd888/9routerx), maintained by zaiyin (https://github.com/zaiyin/zrouterx)
package proxyharvester

// Proxy harvester daemon — port of the serenhope fork's
// src/app/api/harvester/route.js. It pulls public proxy lists, keeps only
// the entries that answer a real probe, and imports the survivors as
// ordinary proxy pools. It never arms an egress by itself: a harvested
// pool is an entry like any manual import, and no lane is pointed at it
// without the operator doing so.

import (
	"context"
	"math/rand/v2"
	"net/url"
	"regexp"
	"strings"
	"sync"
	"time"
)

// DefaultFeeds is the reference's built-in list: 24 public proxy lists,
// all raw.githubusercontent.com. The operator can add their own feeds;
// these are the fallback when none are configured.
var DefaultFeeds = []string{
	"https://raw.githubusercontent.com/monosans/proxy-list/main/proxies/http.txt",
	"https://raw.githubusercontent.com/sunny9577/proxy-scraper/master/generated/http_proxies.txt",
	"https://raw.githubusercontent.com/vakhov/fresh-proxy-list/master/http.txt",
	"https://raw.githubusercontent.com/litportnet/free-proxy-list/live/proxies/http.txt",
	"https://raw.githubusercontent.com/databay-labs/free-proxy-list/master/http.txt",
	"https://raw.githubusercontent.com/komutan234/Proxy-List-Free/main/proxies/http.txt",
	"https://raw.githubusercontent.com/tuanminpay/live-proxy/master/http.txt",
	"https://raw.githubusercontent.com/Moleway/Free-Proxy-List/main/http.txt",
	"https://raw.githubusercontent.com/VPSLabCloud/VPSLab-Free-Proxy-List/main/http_all.txt",
	"https://raw.githubusercontent.com/proxylist-to/proxy-list/main/http.txt",
	"https://raw.githubusercontent.com/stormsia/proxy-list/main/http.txt",
	"https://raw.githubusercontent.com/elliottophellia/yakumo/master/results/http/global/http_checked.txt",
	"https://raw.githubusercontent.com/TheSpeedX/PROXY-List/master/http.txt",
	"https://raw.githubusercontent.com/TheSpeedX/SOCKS-List/master/http.txt",
	"https://raw.githubusercontent.com/jetkai/proxy-list/main/online-proxies/txt/proxies-http.txt",
	"https://raw.githubusercontent.com/clarketm/proxy-list/master/proxy-list-raw.txt",
	"https://raw.githubusercontent.com/proxmint/free-proxy-list/main/proxies/http.txt",
	"https://raw.githubusercontent.com/Zaeem20/FREE_PROXIES_LIST/master/http.txt",
	"https://raw.githubusercontent.com/prxchk/proxy-list/main/http.txt",
	"https://raw.githubusercontent.com/MuRongPIG/Proxy-Master/main/http.txt",
	"https://raw.githubusercontent.com/zevtyardt/proxy-list/main/http.txt",
	"https://raw.githubusercontent.com/ErcinDedeoglu/proxies/main/proxies/http.txt",
	"https://raw.githubusercontent.com/roosterkid/openproxylist/main/HTTPS_RAW.txt",
	"https://raw.githubusercontent.com/ShiftyTR/Proxy-List/master/http.txt",
}

// FeedFetchTimeout bounds one feed fetch; a slow list must not hold the
// cycle hostage. The reference fetches with a 4s abort signal.
const FeedFetchTimeout = 4 * time.Second

// candidatePattern is the reference's line shape: bare IPv4 + port, after
// any scheme prefix is stripped. Hostnames are deliberately not accepted:
// a feed line that is not an address is not a dialable candidate.
var candidatePattern = regexp.MustCompile(`^\d{1,3}\.\d{1,3}\.\d{1,3}\.\d{1,3}:\d{2,5}$`)

// ParseCandidates extracts bare ip:port candidates from one feed body.
// Empty lines, comments, scheme prefixes (http/https/socks4/socks5) and
// anything that is not an IPv4 address + port are dropped. Duplicates
// inside one body collapse: the set, not the list, is what the caller
// shuffles and caps.
func ParseCandidates(body string) []string {
	seen := make(map[string]struct{})
	out := make([]string, 0, 128)
	for _, line := range strings.Split(body, "\n") {
		clean := strings.TrimSpace(line)
		if clean == "" || strings.HasPrefix(clean, "#") {
			continue
		}
		clean = stripSchemePrefix(clean)
		if !candidatePattern.MatchString(clean) {
			continue
		}
		if _, dup := seen[clean]; dup {
			continue
		}
		seen[clean] = struct{}{}
		out = append(out, clean)
	}
	return out
}

// stripSchemePrefix drops a leading http://, https://, socks4:// or
// socks5:// (case-insensitive) from a feed line, mirroring the reference's
// replace. A line without a scheme passes through untouched.
func stripSchemePrefix(line string) string {
	lower := strings.ToLower(line)
	for _, prefix := range []string{"http://", "https://", "socks4://", "socks5://"} {
		if strings.HasPrefix(lower, prefix) {
			return strings.TrimSpace(line[len(prefix):])
		}
	}
	return line
}

// CleanCustomFeeds keeps only http/https feed URLs from the operator's
// list, trimmed and deduplicated. Anything else (ftp, file, bare words)
// is dropped at the boundary, never fetched.
func CleanCustomFeeds(feeds []string) []string {
	seen := make(map[string]struct{})
	out := make([]string, 0, len(feeds))
	for _, raw := range feeds {
		feed := strings.TrimSpace(raw)
		if feed == "" {
			continue
		}
		parsed, err := url.Parse(feed)
		if err != nil || (parsed.Scheme != "http" && parsed.Scheme != "https") || parsed.Host == "" {
			continue
		}
		if _, dup := seen[feed]; dup {
			continue
		}
		seen[feed] = struct{}{}
		out = append(out, feed)
	}
	return out
}

// ClampTarget bounds the live-proxy goal to the reference's 1..500.
func ClampTarget(target int) int {
	if target < 1 {
		return 1
	}
	if target > 500 {
		return 500
	}
	return target
}

// ClampMaxCandidates bounds the scan window to the reference's 50..50000.
func ClampMaxCandidates(maxScan int) int {
	if maxScan < 50 {
		return 50
	}
	if maxScan > 50000 {
		return 50000
	}
	return maxScan
}

// FetchCandidates pulls every feed in parallel (built-in plus the
// operator's custom feeds), parses the bodies, shuffles the candidates and
// caps the window at max(maxScan, target*15) — the reference's limit, so a
// scan that needs many tries to fill its target is not starved by the cap.
//
// The shuffle happens BEFORE the cap: taking the window in feed order
// would scan the first feed's entries over and over, and when that feed is
// stale the cycle finds nothing (the reference's 0/500 bug). A failing
// feed contributes nothing and never aborts the others.
func FetchCandidates(ctx context.Context, fetcher Fetcher, cfg Config, shuffle func([]string)) []string {
	maxScan := ClampMaxCandidates(cfg.MaxCandidates)
	limit := max(maxScan, ClampTarget(cfg.Target)*15)

	feeds := make([]string, 0, len(DefaultFeeds)+len(cfg.CustomFeeds))
	feeds = append(feeds, DefaultFeeds...)
	feeds = append(feeds, CleanCustomFeeds(cfg.CustomFeeds)...)

	var mu sync.Mutex
	seen := make(map[string]struct{})
	var wg sync.WaitGroup
	for _, feedURL := range feeds {
		wg.Add(1)
		go func(feedURL string) {
			defer wg.Done()
			body, err := fetcher.Fetch(ctx, feedURL)
			if err != nil || body == "" {
				return
			}
			mu.Lock()
			for _, candidate := range ParseCandidates(body) {
				seen[candidate] = struct{}{}
			}
			mu.Unlock()
		}(feedURL)
	}
	wg.Wait()

	candidates := make([]string, 0, len(seen))
	for candidate := range seen {
		candidates = append(candidates, candidate)
	}
	if shuffle == nil {
		shuffle = func(s []string) { rand.Shuffle(len(s), func(i, j int) { s[i], s[j] = s[j], s[i] }) }
	}
	shuffle(candidates)
	if len(candidates) > limit {
		candidates = candidates[:limit]
	}
	return candidates
}
